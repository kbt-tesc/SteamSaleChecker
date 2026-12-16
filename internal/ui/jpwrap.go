package ui

import (
	"image/color"
	"math"
	"strings"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"

	"steam-sale-checker/internal/steam"
)

const (
	noLineStartChars = "、。，．！？：；・）」』】〉》〕］｝ー〜～っゃゅょッャュョぁぃぅぇぉァィゥェォ.,!?:;)]}%％"
	noLineEndChars   = "（「『【〈《〔［｛([「『"
)

func isNoLineStart(r rune) bool {
	return strings.ContainsRune(noLineStartChars, r)
}

func isNoLineEnd(r rune) bool {
	return strings.ContainsRune(noLineEndChars, r)
}

func isASCIIWordChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
		r == '_' || r == '-' || r == '\'' || r == '’'
}

// tokenizeJP splits a single line into atomic tokens: ASCII words stay together,
// while Japanese/CJK characters and punctuation become single-rune tokens.
func tokenizeJP(line string) []string {
	runes := []rune(line)
	tokens := make([]string, 0, len(runes))
	for i := 0; i < len(runes); {
		if isASCIIWordChar(runes[i]) {
			j := i + 1
			for j < len(runes) && isASCIIWordChar(runes[j]) {
				j++
			}
			tokens = append(tokens, string(runes[i:j]))
			i = j
			continue
		}
		tokens = append(tokens, string(runes[i]))
		i++
	}
	return tokens
}

// WrapJapaneseLines wraps mixed Japanese/English text cleanly at maxWidth using
// actual font measurements, keeping ASCII words intact and respecting Japanese kinsoku rules.
func WrapJapaneseLines(text string, maxWidth float32, textSize float32, style fyne.TextStyle) []string {
	if text == "" {
		return nil
	}
	if maxWidth < 80 {
		maxWidth = 80
	}

	rawLines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string

	for _, raw := range rawLines {
		if strings.TrimSpace(raw) == "" {
			out = append(out, "")
			continue
		}
		tokens := tokenizeJP(raw)
		var curTokens []string
		curStr := ""

		flush := func() {
			if len(curTokens) == 0 {
				return
			}
			out = append(out, strings.TrimRightFunc(curStr, unicode.IsSpace))
			curTokens = nil
			curStr = ""
		}

		for i := 0; i < len(tokens); i++ {
			tok := tokens[i]
			// Avoid starting a wrapped line with leading ASCII spaces.
			if curStr == "" && tok == " " {
				continue
			}

			candidate := curStr + tok
			w := fyne.MeasureText(candidate, textSize, style).Width
			if w <= maxWidth || curStr == "" {
				// If a single long ASCII token alone exceeds maxWidth, break it by rune.
				if curStr == "" && w > maxWidth && len([]rune(tok)) > 1 {
					broken := breakLongToken(tok, maxWidth, textSize, style)
					for bi := 0; bi < len(broken)-1; bi++ {
						out = append(out, broken[bi])
					}
					last := broken[len(broken)-1]
					curTokens = []string{last}
					curStr = last
					continue
				}
				curTokens = append(curTokens, tok)
				curStr = candidate
				continue
			}

			// Overflow: apply Japanese kinsoku rules before breaking.
			tokRunes := []rune(tok)
			if len(tokRunes) == 1 && isNoLineStart(tokRunes[0]) {
				// Pull the previous token down with this punctuation if it won't empty the line.
				if len(curTokens) > 1 {
					prev := curTokens[len(curTokens)-1]
					curTokens = curTokens[:len(curTokens)-1]
					curStr = strings.Join(curTokens, "")
					flush()
					curTokens = []string{prev, tok}
					curStr = prev + tok
					continue
				}
				// Otherwise allow slight punctuation overhang rather than starting a line with it.
				curTokens = append(curTokens, tok)
				curStr = candidate
				flush()
				continue
			}

			// Line-end prohibition: avoid ending a line with an opening bracket like 「 or （.
			if len(curTokens) > 1 {
				lastTok := curTokens[len(curTokens)-1]
				lastRunes := []rune(lastTok)
				if len(lastRunes) == 1 && isNoLineEnd(lastRunes[0]) {
					curTokens = curTokens[:len(curTokens)-1]
					curStr = strings.Join(curTokens, "")
					flush()
					if tok == " " {
						curTokens = []string{lastTok}
						curStr = lastTok
					} else {
						curTokens = []string{lastTok, tok}
						curStr = lastTok + tok
					}
					continue
				}
			}

			flush()
			if tok != " " {
				curTokens = []string{tok}
				curStr = tok
			}
		}
		flush()
	}

	return out
}

func breakLongToken(tok string, maxWidth float32, textSize float32, style fyne.TextStyle) []string {
	runes := []rune(tok)
	var parts []string
	start := 0
	for start < len(runes) {
		end := start + 1
		for end <= len(runes) {
			if fyne.MeasureText(string(runes[start:end]), textSize, style).Width > maxWidth {
				if end > start+1 {
					end--
				}
				break
			}
			end++
		}
		if end > len(runes) {
			end = len(runes)
		}
		parts = append(parts, string(runes[start:end]))
		start = end
	}
	return parts
}

// jpRichDesc renders structured Steam store description blocks (headings, paragraphs, bullets)
// with optimal Japanese line wrapping and kinsoku rules.
type jpRichDesc struct {
	widget.BaseWidget
	blocks      []steam.DescBlock
	isDarkFn    func() bool
	cachedWidth float32
	cachedDark  bool
	cachedH     float32
	lines       []jpRenderedLine
}

type jpRenderedLine struct {
	text       string
	y          float32
	x          float32
	size       float32
	bold       bool
	kind       steam.DescBlockKind
	underlineY float32
	barTopY    float32
	barBotY    float32
}

func newJPRichDesc(isDarkFn func() bool) *jpRichDesc {
	d := &jpRichDesc{
		isDarkFn:    isDarkFn,
		cachedWidth: 460,
	}
	d.ExtendBaseWidget(d)
	return d
}

func (d *jpRichDesc) SetBlocks(blocks []steam.DescBlock) {
	d.blocks = blocks
	d.cachedWidth = 0 // force recompute
	d.Refresh()
}

func (d *jpRichDesc) SetPlainText(text string) {
	if strings.TrimSpace(text) == "" {
		d.SetBlocks(nil)
		return
	}
	d.SetBlocks([]steam.DescBlock{{Kind: steam.DescBlockText, Text: text}})
}

func (d *jpRichDesc) layoutForWidth(width float32) {
	if width < 200 {
		width = 460
	}
	roundedW := float32(math.Round(float64(width)))
	dark := d.isDarkFn == nil || d.isDarkFn()
	if d.cachedWidth == roundedW && d.cachedDark == dark && d.lines != nil {
		return
	}

	d.cachedWidth = roundedW
	d.cachedDark = dark
	d.lines = d.lines[:0]

	var y float32
	const (
		bodySize     float32 = 13.5
		subHeadSize  float32 = 14.5
		headSize     float32 = 16.0
		lineGap      float32 = 6
		paraGap      float32 = 10
		headTopGap   float32 = 16
		subTopGap    float32 = 12
		bulletInd    float32 = 14
		subInd       float32 = 10
		quoteInd     float32 = 12
	)

	bodyH := fyne.MeasureText("あ", bodySize, fyne.TextStyle{}).Height
	if bodyH <= 0 {
		bodyH = 18
	}
	subH := fyne.MeasureText("あ", subHeadSize, fyne.TextStyle{Bold: true}).Height
	if subH <= 0 {
		subH = 20
	}
	headH := fyne.MeasureText("あ", headSize, fyne.TextStyle{Bold: true}).Height
	if headH <= 0 {
		headH = 22
	}

	for bi, blk := range d.blocks {
		switch blk.Kind {
		case steam.DescBlockHeading:
			if bi > 0 {
				y += headTopGap
			}
			wrapped := WrapJapaneseLines(blk.Text, roundedW, headSize, fyne.TextStyle{Bold: true})
			for i, l := range wrapped {
				ulY := float32(0)
				if i == len(wrapped)-1 {
					ulY = y + headH + 4
				}
				d.lines = append(d.lines, jpRenderedLine{
					text:       l,
					x:          0,
					y:          y,
					size:       headSize,
					bold:       true,
					kind:       steam.DescBlockHeading,
					underlineY: ulY,
				})
				y += headH + lineGap
			}
			y += 6

		case steam.DescBlockSubHeading:
			if bi > 0 {
				y += subTopGap
			}
			startY := y
			avail := roundedW - subInd
			if avail < 120 {
				avail = 120
			}
			wrapped := WrapJapaneseLines(blk.Text, avail, subHeadSize, fyne.TextStyle{Bold: true})
			for i, l := range wrapped {
				barTop, barBot := float32(0), float32(0)
				if i == len(wrapped)-1 {
					barTop = startY + 2
					barBot = y + subH - 1
				}
				d.lines = append(d.lines, jpRenderedLine{
					text:    l,
					x:       subInd,
					y:       y,
					size:    subHeadSize,
					bold:    true,
					kind:    steam.DescBlockSubHeading,
					barTopY: barTop,
					barBotY: barBot,
				})
				y += subH + lineGap
			}
			y += 4

		case steam.DescBlockQuote:
			if bi > 0 {
				y += 6
			}
			startY := y
			avail := roundedW - quoteInd
			if avail < 120 {
				avail = 120
			}
			wrapped := WrapJapaneseLines(blk.Text, avail, bodySize, fyne.TextStyle{})
			for i, l := range wrapped {
				barTop, barBot := float32(0), float32(0)
				if i == len(wrapped)-1 {
					barTop = startY + 2
					barBot = y + bodyH - 1
				}
				d.lines = append(d.lines, jpRenderedLine{
					text:    l,
					x:       quoteInd,
					y:       y,
					size:    bodySize,
					kind:    steam.DescBlockQuote,
					barTopY: barTop,
					barBotY: barBot,
				})
				y += bodyH + lineGap
			}
			y += paraGap

		case steam.DescBlockBullet:
			avail := roundedW - bulletInd
			if avail < 120 {
				avail = 120
			}
			wrapped := WrapJapaneseLines(blk.Text, avail, bodySize, fyne.TextStyle{})
			for i, l := range wrapped {
				if i == 0 {
					d.lines = append(d.lines, jpRenderedLine{
						text: "•",
						x:    2,
						y:    y,
						size: bodySize,
						bold: true,
						kind: steam.DescBlockHeading, // accent colored bullet dot
					})
				}
				d.lines = append(d.lines, jpRenderedLine{
					text: l,
					x:    bulletInd,
					y:    y,
					size: bodySize,
					kind: steam.DescBlockBullet,
				})
				y += bodyH + lineGap
			}
			y += 3

		default:
			wrapped := WrapJapaneseLines(blk.Text, roundedW, bodySize, fyne.TextStyle{})
			for _, l := range wrapped {
				if l == "" {
					y += bodyH * 0.6
					continue
				}
				d.lines = append(d.lines, jpRenderedLine{
					text: l,
					x:    0,
					y:    y,
					size: bodySize,
					kind: steam.DescBlockText,
				})
				y += bodyH + lineGap
			}
			y += paraGap
		}
	}

	d.cachedH = y
}

func (d *jpRichDesc) CreateRenderer() fyne.WidgetRenderer {
	return &jpRichDescRenderer{desc: d}
}

type jpRichDescRenderer struct {
	desc *jpRichDesc
	objs []fyne.CanvasObject
}

func (r *jpRichDescRenderer) Layout(size fyne.Size) {
	if size.Width > 0 && math.Abs(float64(size.Width-r.desc.cachedWidth)) > 2 {
		r.desc.layoutForWidth(size.Width)
		r.rebuildObjects(size.Width)
	} else {
		r.positionObjects(size.Width)
	}
}

func (r *jpRichDescRenderer) MinSize() fyne.Size {
	w := r.desc.cachedWidth
	if w <= 0 {
		w = 460
	}
	r.desc.layoutForWidth(w)
	return fyne.NewSize(200, r.desc.cachedH)
}

func (r *jpRichDescRenderer) Refresh() {
	w := r.desc.Size().Width
	if w <= 0 {
		w = r.desc.cachedWidth
	}
	if w <= 0 {
		w = 460
	}
	r.desc.layoutForWidth(w)
	r.rebuildObjects(w)
	canvas.Refresh(r.desc)
}

func (r *jpRichDescRenderer) Objects() []fyne.CanvasObject {
	return r.objs
}

func (r *jpRichDescRenderer) Destroy() {}

func (r *jpRichDescRenderer) rebuildObjects(width float32) {
	dark := r.desc.isDarkFn == nil || r.desc.isDarkFn()
	bodyCol := color.Color(color.NRGBA{R: 204, G: 215, B: 226, A: 255})
	subHeadCol := color.Color(color.NRGBA{R: 242, G: 248, B: 255, A: 255})
	headCol := color.Color(color.NRGBA{R: 102, G: 192, B: 244, A: 255})
	quoteCol := color.Color(color.NRGBA{R: 168, G: 186, B: 204, A: 255})
	ruleCol := color.Color(color.NRGBA{R: 54, G: 92, B: 126, A: 230})
	barCol := color.Color(color.NRGBA{R: 102, G: 192, B: 244, A: 220})
	if !dark {
		bodyCol = color.NRGBA{R: 42, G: 54, B: 68, A: 255}
		subHeadCol = color.NRGBA{R: 15, G: 26, B: 38, A: 255}
		headCol = color.NRGBA{R: 10, G: 112, B: 192, A: 255}
		quoteCol = color.NRGBA{R: 84, G: 100, B: 118, A: 255}
		ruleCol = color.NRGBA{R: 175, G: 202, B: 228, A: 255}
		barCol = color.NRGBA{R: 10, G: 120, B: 204, A: 210}
	}

	objs := make([]fyne.CanvasObject, 0, len(r.desc.lines)+8)
	for _, ln := range r.desc.lines {
		col := bodyCol
		switch ln.kind {
		case steam.DescBlockHeading:
			col = headCol
		case steam.DescBlockSubHeading:
			col = subHeadCol
		case steam.DescBlockQuote:
			col = quoteCol
		}
		t := canvas.NewText(ln.text, col)
		t.TextSize = ln.size
		t.TextStyle = fyne.TextStyle{Bold: ln.bold}
		t.Move(fyne.NewPos(ln.x, ln.y))
		t.Resize(t.MinSize())
		objs = append(objs, t)

		if ln.underlineY > 0 {
			line := canvas.NewLine(ruleCol)
			line.StrokeWidth = 1.2
			line.Position1 = fyne.NewPos(0, ln.underlineY)
			line.Position2 = fyne.NewPos(width, ln.underlineY)
			objs = append(objs, line)
		}
		if ln.barBotY > ln.barTopY {
			bCol := barCol
			if ln.kind == steam.DescBlockQuote {
				bCol = ruleCol
			}
			bar := canvas.NewRectangle(bCol)
			bar.CornerRadius = 1.5
			bar.Move(fyne.NewPos(1, ln.barTopY))
			bar.Resize(fyne.NewSize(3, ln.barBotY-ln.barTopY))
			objs = append(objs, bar)
		}
	}
	r.objs = objs
}

func (r *jpRichDescRenderer) positionObjects(width float32) {
	for _, o := range r.objs {
		if l, ok := o.(*canvas.Line); ok {
			l.Position2 = fyne.NewPos(width, l.Position1.Y)
		}
	}
}
