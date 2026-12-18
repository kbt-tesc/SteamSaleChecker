package steam

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Eyevinn/mp4ff/mp4"
)

// errUnsupportedHLSFormat indicates the HLS playlist is not an unencrypted fMP4 stream
// (e.g., legacy MPEG-TS or encrypted) and should fall back to ffmpeg.
var errUnsupportedHLSFormat = errors.New("unsupported HLS format for built-in remuxer")

type hlsMediaPlaylist struct {
	initURL     string
	segmentURLs []string
}

type fmp4TrackData struct {
	srcTrak   *mp4.TrakBox
	timescale uint32
	isVideo   bool
	chunks    [][]mp4.FullSample
}

// downloadHLSViaPureGo fetches a Steam HLS master/media playlist and losslessly remuxes
// unencrypted fMP4 video (+ optional audio) segments into a standard progressive MP4 (+faststart)
// without requiring ffmpeg.
func downloadHLSViaPureGo(ctx context.Context, hlsURL, outPath string) error {
	cli := &http.Client{Timeout: 60 * time.Second}

	masterText, masterParsedURL, err := fetchAllowedText(ctx, cli, hlsURL)
	if err != nil {
		return err
	}

	videoPLURL, audioPLURL, err := resolveHLSVariantPlaylists(masterText, masterParsedURL)
	if err != nil {
		return err
	}

	var videoPL *hlsMediaPlaylist
	if videoPLURL == masterParsedURL.String() {
		videoPL, err = parseHLSMediaPlaylist(masterText, masterParsedURL)
	} else {
		var txt string
		var u *url.URL
		txt, u, err = fetchAllowedText(ctx, cli, videoPLURL)
		if err == nil {
			videoPL, err = parseHLSMediaPlaylist(txt, u)
		}
	}
	if err != nil {
		return err
	}

	var audioPL *hlsMediaPlaylist
	if audioPLURL != "" {
		txt, u, err := fetchAllowedText(ctx, cli, audioPLURL)
		if err != nil {
			return err
		}
		audioPL, err = parseHLSMediaPlaylist(txt, u)
		if err != nil {
			return err
		}
	}

	videoTrack, err := fetchFMP4Track(ctx, cli, videoPL, true)
	if err != nil {
		return err
	}
	tracks := []*fmp4TrackData{videoTrack}

	if audioPL != nil {
		audioTrack, err := fetchFMP4Track(ctx, cli, audioPL, false)
		if err != nil {
			return err
		}
		tracks = append(tracks, audioTrack)
	}

	return writeProgressiveMP4(outPath, tracks)
}

func fetchAllowedText(ctx context.Context, cli *http.Client, rawURL string) (string, *url.URL, error) {
	u, ok := isAllowedSteamMediaURL(rawURL)
	if !ok {
		return "", nil, fmt.Errorf("許可されていないメディアホストです: %s", rawURL)
	}
	b, err := fetchURLBytes(ctx, cli, u.String())
	if err != nil {
		return "", nil, err
	}
	return string(b), u, nil
}

func fetchURLBytes(ctx context.Context, cli *http.Client, targetURL string) ([]byte, error) {
	u, ok := isAllowedSteamMediaURL(targetURL)
	if !ok {
		return nil, fmt.Errorf("許可されていないメディアホストです")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SteamSaleChecker/0.1")

	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d (%s)", resp.StatusCode, u.Path)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64*1024*1024))
}

// resolveHLSVariantPlaylists selects the highest-bandwidth video variant and its matching audio playlist.
// If the input is already a media playlist, it returns (base.String(), "", nil).
func resolveHLSVariantPlaylists(text string, base *url.URL) (videoURL string, audioURL string, err error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	audioByGroup := make(map[string]string)
	audioDefaultByGroup := make(map[string]bool)
	firstAudioURL := ""

	type streamVariant struct {
		bandwidth  int64
		audioGroup string
		uri        string
	}
	var variants []streamVariant
	hasExtInf := false

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXTINF:") {
			hasExtInf = true
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-MEDIA:") {
			attrs := parseM3U8Attributes(strings.TrimPrefix(line, "#EXT-X-MEDIA:"))
			if strings.EqualFold(attrs["TYPE"], "AUDIO") && attrs["URI"] != "" {
				resolved := resolveRelativeURL(base, attrs["URI"])
				group := attrs["GROUP-ID"]
				isDef := strings.EqualFold(attrs["DEFAULT"], "YES") || strings.EqualFold(attrs["AUTOSELECT"], "YES")
				if firstAudioURL == "" {
					firstAudioURL = resolved
				}
				if _, exists := audioByGroup[group]; !exists || (isDef && !audioDefaultByGroup[group]) {
					audioByGroup[group] = resolved
					audioDefaultByGroup[group] = isDef
				}
			}
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			attrs := parseM3U8Attributes(strings.TrimPrefix(line, "#EXT-X-STREAM-INF:"))
			bw, _ := strconv.ParseInt(attrs["BANDWIDTH"], 10, 64)
			audioGroup := attrs["AUDIO"]
			// Find next non-empty, non-comment URI line.
			for j := i + 1; j < len(lines); j++ {
				next := strings.TrimSpace(lines[j])
				if next == "" || strings.HasPrefix(next, "#") {
					continue
				}
				variants = append(variants, streamVariant{
					bandwidth:  bw,
					audioGroup: audioGroup,
					uri:        resolveRelativeURL(base, next),
				})
				i = j
				break
			}
		}
	}

	if len(variants) == 0 {
		if hasExtInf {
			return base.String(), "", nil
		}
		return "", "", fmt.Errorf("%w: ストリーム情報が見つかりません", errUnsupportedHLSFormat)
	}

	best := variants[0]
	for _, v := range variants[1:] {
		if v.bandwidth > best.bandwidth {
			best = v
		}
	}
	aud := ""
	if best.audioGroup != "" {
		aud = audioByGroup[best.audioGroup]
	}
	if aud == "" && len(audioByGroup) > 0 && best.audioGroup != "" {
		aud = firstAudioURL
	}
	return best.uri, aud, nil
}

func parseHLSMediaPlaylist(text string, base *url.URL) (*hlsMediaPlaylist, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	pl := &hlsMediaPlaylist{}
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-KEY:") {
			attrs := parseM3U8Attributes(strings.TrimPrefix(line, "#EXT-X-KEY:"))
			if method := strings.ToUpper(attrs["METHOD"]); method != "" && method != "NONE" {
				return nil, fmt.Errorf("%w: 暗号化ストリーム (%s)", errUnsupportedHLSFormat, method)
			}
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-MAP:") {
			attrs := parseM3U8Attributes(strings.TrimPrefix(line, "#EXT-X-MAP:"))
			if uri := attrs["URI"]; uri != "" {
				pl.initURL = resolveRelativeURL(base, uri)
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		pl.segmentURLs = append(pl.segmentURLs, resolveRelativeURL(base, line))
	}

	if pl.initURL == "" {
		return nil, fmt.Errorf("%w: EXT-X-MAP (fMP4初期化セグメント) なし", errUnsupportedHLSFormat)
	}
	if len(pl.segmentURLs) == 0 {
		return nil, fmt.Errorf("%w: セグメントが空です", errUnsupportedHLSFormat)
	}
	return pl, nil
}

// parseM3U8Attributes parses KEY=VALUE or KEY="VALUE" comma-separated HLS attribute lists.
func parseM3U8Attributes(s string) map[string]string {
	out := make(map[string]string)
	n := len(s)
	i := 0
	for i < n {
		for i < n && (s[i] == ',' || s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= n {
			break
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq < 0 {
			break
		}
		key := strings.TrimSpace(s[i : i+eq])
		i += eq + 1
		if i >= n {
			break
		}
		var val string
		if s[i] == '"' {
			i++
			start := i
			for i < n && s[i] != '"' {
				i++
			}
			val = s[start:i]
			if i < n && s[i] == '"' {
				i++
			}
		} else {
			start := i
			for i < n && s[i] != ',' {
				i++
			}
			val = strings.TrimSpace(s[start:i])
		}
		if key != "" {
			out[strings.ToUpper(key)] = val
		}
	}
	return out
}

func fetchFMP4Track(ctx context.Context, cli *http.Client, pl *hlsMediaPlaylist, isVideo bool) (*fmp4TrackData, error) {
	initBytes, err := fetchURLBytes(ctx, cli, pl.initURL)
	if err != nil {
		return nil, fmt.Errorf("init セグメント取得失敗: %w", err)
	}
	initFile, err := mp4.DecodeFile(bytes.NewReader(initBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: init 解析失敗: %v", errUnsupportedHLSFormat, err)
	}
	var moov *mp4.MoovBox
	if initFile.Init != nil && initFile.Init.Moov != nil {
		moov = initFile.Init.Moov
	} else if initFile.Moov != nil {
		moov = initFile.Moov
	}
	if moov == nil || len(moov.Traks) == 0 {
		return nil, fmt.Errorf("%w: init にトラック情報がありません", errUnsupportedHLSFormat)
	}
	srcTrak := moov.Traks[0]
	if srcTrak.Mdia == nil || srcTrak.Mdia.Mdhd == nil || srcTrak.Mdia.Minf == nil || srcTrak.Mdia.Minf.Stbl == nil || srcTrak.Mdia.Minf.Stbl.Stsd == nil {
		return nil, fmt.Errorf("%w: init のメディア定義が不完全です", errUnsupportedHLSFormat)
	}
	var trex *mp4.TrexBox
	if moov.Mvex != nil {
		if t, ok := moov.Mvex.GetTrex(srcTrak.Tkhd.TrackID); ok {
			trex = t
		} else if len(moov.Mvex.Trexs) > 0 {
			trex = moov.Mvex.Trexs[0]
		}
	}

	// Download media segments concurrently (bounded to 6 workers) while preserving order.
	segCount := len(pl.segmentURLs)
	chunks := make([][]mp4.FullSample, segCount)

	segCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg       sync.WaitGroup
		firstErr error
		errOnce  sync.Once
	)
	sem := make(chan struct{}, 6)

	for idx, segURL := range pl.segmentURLs {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-segCtx.Done():
				return
			}
			defer func() { <-sem }()

			segBytes, err := fetchURLBytes(segCtx, cli, u)
			if err != nil {
				errOnce.Do(func() {
					firstErr = fmt.Errorf("セグメント #%d 取得失敗: %w", i+1, err)
					cancel()
				})
				return
			}
			parsedSeg, err := mp4.DecodeFile(bytes.NewReader(segBytes))
			if err != nil {
				errOnce.Do(func() {
					firstErr = fmt.Errorf("%w: セグメント #%d 解析失敗: %v", errUnsupportedHLSFormat, i+1, err)
					cancel()
				})
				return
			}
			var samples []mp4.FullSample
			for _, ms := range parsedSeg.Segments {
				for _, frag := range ms.Fragments {
					fs, err := frag.GetFullSamples(trex)
					if err != nil {
						errOnce.Do(func() {
							firstErr = fmt.Errorf("%w: サンプル抽出失敗 (#%d): %v", errUnsupportedHLSFormat, i+1, err)
							cancel()
						})
						return
					}
					samples = append(samples, fs...)
				}
			}
			chunks[i] = samples
		}(idx, segURL)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	// Compact empty chunks (if any) and verify we have real samples.
	nonEmpty := make([][]mp4.FullSample, 0, len(chunks))
	for _, ch := range chunks {
		if len(ch) > 0 {
			nonEmpty = append(nonEmpty, ch)
		}
	}
	if len(nonEmpty) == 0 {
		return nil, fmt.Errorf("%w: 有効なメディアサンプルが見つかりませんでした", errUnsupportedHLSFormat)
	}

	return &fmp4TrackData{
		srcTrak:   srcTrak,
		timescale: srcTrak.Mdia.Mdhd.Timescale,
		isVideo:   isVideo,
		chunks:    nonEmpty,
	}, nil
}

// writeProgressiveMP4 muxes one or more fMP4 tracks into a standard progressive MP4
// (ftyp + moov + mdat, +faststart) with interleaved A/V chunks and exact stco/co64 offsets.
func writeProgressiveMP4(outPath string, tracks []*fmp4TrackData) error {
	if len(tracks) == 0 {
		return fmt.Errorf("トラックが空です")
	}

	const movieTimescale uint32 = 1000

	// 1. Interleave chunks across tracks into mdat and record each chunk's relative offset inside mdat payload.
	mdat := &mp4.MdatBox{}
	maxChunks := 0
	for _, tr := range tracks {
		if len(tr.chunks) > maxChunks {
			maxChunks = len(tr.chunks)
		}
	}
	relChunkOffsets := make([][]uint64, len(tracks))
	for ti, tr := range tracks {
		relChunkOffsets[ti] = make([]uint64, len(tr.chunks))
	}

	var curRelOffset uint64
	for ci := 0; ci < maxChunks; ci++ {
		for ti, tr := range tracks {
			if ci >= len(tr.chunks) {
				continue
			}
			relChunkOffsets[ti][ci] = curRelOffset
			for _, s := range tr.chunks[ci] {
				mdat.AddSampleDataPart(s.Data)
				curRelOffset += uint64(len(s.Data))
			}
		}
	}

	// 2. Build ftyp and moov (with placeholder chunk offsets sized accurately for stco vs co64).
	ftyp := mp4.NewFtyp("isom", 0x200, []string{"isom", "iso2", "avc1", "mp41"})

	// Check if 64-bit co64 is needed (generous upper bound: header + moov + mdat > 4 GiB).
	useCo64 := curRelOffset > (math.MaxUint32 - 32*1024*1024)

	moov := mp4.NewMoovBox()
	mvhd := mp4.CreateMvhd()
	mvhd.Timescale = movieTimescale
	mvhd.NextTrackID = uint32(len(tracks) + 1)
	moov.AddChild(mvhd)

	type trackOffsetHolder struct {
		stco *mp4.StcoBox
		co64 *mp4.Co64Box
	}
	holders := make([]trackOffsetHolder, len(tracks))
	var maxMovieDur uint64

	for ti, tr := range tracks {
		trackID := uint32(ti + 1)
		var totalDur uint64
		var totalSamples uint32
		for _, ch := range tr.chunks {
			for _, s := range ch {
				totalDur += uint64(s.Dur)
				totalSamples++
			}
		}
		var movieDur uint64
		if tr.timescale > 0 {
			movieDur = (totalDur * uint64(movieTimescale)) / uint64(tr.timescale)
		}
		if movieDur > maxMovieDur {
			maxMovieDur = movieDur
		}

		trak := mp4.NewTrakBox()

		// tkhd
		tkhd := mp4.CreateTkhd()
		if tr.srcTrak.Tkhd != nil {
			*tkhd = *tr.srcTrak.Tkhd
		}
		tkhd.Flags = 0x000003 // track_enabled | track_in_movie
		tkhd.TrackID = trackID
		tkhd.Duration = movieDur
		if tr.isVideo {
			tkhd.Volume = 0
		} else if tkhd.Volume == 0 {
			tkhd.Volume = 0x0100 // 1.0 in 8.8 fixed point
		}
		trak.AddChild(tkhd)

		// Preserve edit list if present (e.g., AAC priming delay or B-frame initial shift).
		if tr.srcTrak.Edts != nil {
			trak.AddChild(tr.srcTrak.Edts)
		}

		// mdia
		mdia := mp4.NewMdiaBox()
		mdhd := &mp4.MdhdBox{}
		*mdhd = *tr.srcTrak.Mdia.Mdhd
		mdhd.Duration = totalDur
		if mdhd.Duration > math.MaxUint32 {
			mdhd.Version = 1
		}
		mdia.AddChild(mdhd)
		if tr.srcTrak.Mdia.Hdlr != nil {
			mdia.AddChild(tr.srcTrak.Mdia.Hdlr)
		}

		// minf
		minf := mp4.NewMinfBox()
		if tr.srcTrak.Mdia.Minf.Vmhd != nil {
			minf.AddChild(tr.srcTrak.Mdia.Minf.Vmhd)
		} else if tr.srcTrak.Mdia.Minf.Smhd != nil {
			minf.AddChild(tr.srcTrak.Mdia.Minf.Smhd)
		} else if tr.isVideo {
			minf.AddChild(mp4.CreateVmhd())
		} else {
			minf.AddChild(mp4.CreateSmhd())
		}
		if tr.srcTrak.Mdia.Minf.Dinf != nil {
			minf.AddChild(tr.srcTrak.Mdia.Minf.Dinf)
		} else {
			dinf := &mp4.DinfBox{}
			dref := mp4.CreateDref()
			dref.AddChild(mp4.CreateURLBox())
			dinf.AddChild(dref)
			minf.AddChild(dinf)
		}

		// stbl
		stbl := mp4.NewStblBox()
		stbl.AddChild(tr.srcTrak.Mdia.Minf.Stbl.Stsd)

		stts := &mp4.SttsBox{}
		var cttsCounts []uint32
		var cttsOffsets []int32
		hasNonZeroCTO := false
		hasNegCTO := false

		stsc := &mp4.StscBox{}
		stsz := &mp4.StszBox{
			SampleNumber: totalSamples,
			SampleSize:   make([]uint32, 0, totalSamples),
		}
		stss := &mp4.StssBox{}

		var sampleNr uint32
		var prevSpc uint32
		for ci, ch := range tr.chunks {
			spc := uint32(len(ch))
			if ci == 0 || spc != prevSpc {
				if err := stsc.AddEntry(uint32(ci+1), spc, 1); err != nil {
					return err
				}
				prevSpc = spc
			}
			for _, s := range ch {
				sampleNr++
				// stts run-length encode
				if n := len(stts.SampleTimeDelta); n > 0 && stts.SampleTimeDelta[n-1] == s.Dur {
					stts.SampleCount[n-1]++
				} else {
					stts.SampleCount = append(stts.SampleCount, 1)
					stts.SampleTimeDelta = append(stts.SampleTimeDelta, s.Dur)
				}
				// ctts run-length encode
				if s.CompositionTimeOffset != 0 {
					hasNonZeroCTO = true
					if s.CompositionTimeOffset < 0 {
						hasNegCTO = true
					}
				}
				if n := len(cttsOffsets); n > 0 && cttsOffsets[n-1] == s.CompositionTimeOffset {
					cttsCounts[n-1]++
				} else {
					cttsCounts = append(cttsCounts, 1)
					cttsOffsets = append(cttsOffsets, s.CompositionTimeOffset)
				}
				stsz.SampleSize = append(stsz.SampleSize, uint32(len(s.Data)))
				if tr.isVideo && s.IsSync() {
					stss.SampleNumber = append(stss.SampleNumber, sampleNr)
				}
			}
		}

		stbl.AddChild(stts)
		if hasNonZeroCTO {
			ctts := &mp4.CttsBox{}
			if hasNegCTO {
				ctts.Version = 1
			}
			if err := ctts.AddSampleCountsAndOffset(cttsCounts, cttsOffsets); err != nil {
				return err
			}
			stbl.AddChild(ctts)
		}
		stbl.AddChild(stsc)
		stbl.AddChild(stsz)
		if tr.isVideo && len(stss.SampleNumber) > 0 && len(stss.SampleNumber) < int(totalSamples) {
			stbl.AddChild(stss)
		}

		if useCo64 {
			co64 := &mp4.Co64Box{ChunkOffset: make([]uint64, len(tr.chunks))}
			holders[ti].co64 = co64
			stbl.AddChild(co64)
		} else {
			stco := &mp4.StcoBox{ChunkOffset: make([]uint32, len(tr.chunks))}
			holders[ti].stco = stco
			stbl.AddChild(stco)
		}

		minf.AddChild(stbl)
		mdia.AddChild(minf)
		trak.AddChild(mdia)
		moov.AddChild(trak)
	}

	mvhd.Duration = maxMovieDur
	if mvhd.Duration > math.MaxUint32 {
		mvhd.Version = 1
	}

	// 3. Patch exact absolute chunk offsets now that ftyp.Size() + moov.Size() + mdat.HeaderSize() are fixed.
	mdatPayloadStart := ftyp.Size() + moov.Size() + mdat.HeaderSize()
	for ti := range tracks {
		if useCo64 {
			for ci, rel := range relChunkOffsets[ti] {
				holders[ti].co64.ChunkOffset[ci] = mdatPayloadStart + rel
			}
		} else {
			for ci, rel := range relChunkOffsets[ti] {
				holders[ti].stco.ChunkOffset[ci] = uint32(mdatPayloadStart + rel)
			}
		}
	}

	// 4. Write progressive MP4 (ftyp + moov + mdat) to outPath.
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("ファイル作成失敗: %w", err)
	}
	bw := bufio.NewWriterSize(f, 256*1024)
	if err := ftyp.Encode(bw); err != nil {
		_ = f.Close()
		return err
	}
	if err := moov.Encode(bw); err != nil {
		_ = f.Close()
		return err
	}
	if err := mdat.Encode(bw); err != nil {
		_ = f.Close()
		return err
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		return fmt.Errorf("出力 MP4 ファイルが空でした")
	}
	return nil
}
