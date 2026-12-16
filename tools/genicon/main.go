package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

// Generates a crisp placeholder app icon (assets/icon.png) when missing or -placeholder is set,
// and always converts assets/icon.png into a multi-resolution Windows assets/icon.ico.
func main() {
	pngPath := flag.String("png", filepath.Join("assets", "icon.png"), "Path to source/output PNG icon")
	icoPath := flag.String("ico", filepath.Join("assets", "icon.ico"), "Path to output ICO icon")
	forcePlaceholder := flag.Bool("placeholder", false, "Regenerate placeholder PNG even if it already exists")
	flag.Parse()

	if err := os.MkdirAll(filepath.Dir(*pngPath), 0o755); err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(*icoPath), 0o755); err != nil {
		fatal(err)
	}

	var srcImg image.Image
	if !*forcePlaceholder {
		if f, err := os.Open(*pngPath); err == nil {
			img, decodeErr := png.Decode(f)
			f.Close()
			if decodeErr == nil {
				srcImg = img
				fmt.Println("Using existing PNG:", *pngPath)
			}
		}
	}

	if srcImg == nil {
		fmt.Println("Generating crisp placeholder icon:", *pngPath)
		srcImg = renderPlaceholderIcon(512)
		f, err := os.Create(*pngPath)
		if err != nil {
			fatal(err)
		}
		if err := png.Encode(f, srcImg); err != nil {
			f.Close()
			fatal(err)
		}
		if err := f.Close(); err != nil {
			fatal(err)
		}
	}

	if err := writeMultiSizeICO(*icoPath, srcImg, []int{16, 32, 48, 64, 128, 256}); err != nil {
		fatal(err)
	}
	fmt.Println("Wrote multi-size Windows ICO:", *icoPath)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "genicon error:", err)
	os.Exit(1)
}

// renderPlaceholderIcon draws a modern Steam-sale + Japan themed icon using 4x supersampled SDF shapes.
func renderPlaceholderIcon(size int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const samples = 4
	invSamples := 1.0 / float64(samples)
	invTotal := 1.0 / float64(samples*samples)

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var rr, gg, bb, aa float64
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					// Normalized coordinates in [-1, 1]
					u := ((float64(px)+(float64(sx)+0.5)*invSamples)/float64(size))*2.0 - 1.0
					v := ((float64(py)+(float64(sy)+0.5)*invSamples)/float64(size))*2.0 - 1.0
					c := sampleIcon(u, v)
					a := float64(c.A) / 255.0
					rr += (float64(c.R) / 255.0) * a
					gg += (float64(c.G) / 255.0) * a
					bb += (float64(c.B) / 255.0) * a
					aa += a
				}
			}
			aa *= invTotal
			if aa <= 0.001 {
				img.SetNRGBA(px, py, color.NRGBA{0, 0, 0, 0})
				continue
			}
			rr = clamp01((rr * invTotal) / aa)
			gg = clamp01((gg * invTotal) / aa)
			bb = clamp01((bb * invTotal) / aa)
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(rr * 255)),
				G: uint8(math.Round(gg * 255)),
				B: uint8(math.Round(bb * 255)),
				A: uint8(math.Round(clamp01(aa) * 255)),
			})
		}
	}
	return img
}

func sampleIcon(x, y float64) color.NRGBA {
	// 1. Rounded square background (Steam deep navy gradient)
	bgDist := sdRoundBox(x, y, 0.88, 0.88, 0.24)
	if bgDist > 0 {
		return color.NRGBA{0, 0, 0, 0}
	}

	// Gradient from top-left (#2A475E) to bottom-right (#141C26)
	t := clamp01((x + y + 1.8) / 3.6)
	col := lerpColor(color.NRGBA{46, 79, 108, 255}, color.NRGBA{20, 29, 40, 255}, t)

	// Subtle inner highlight ring near border
	if bgDist > -0.025 {
		col = blend(col, color.NRGBA{102, 192, 244, 95})
	}

	// 2. Japanese Hinomaru crimson disc behind the controller
	sunDist := math.Hypot(x+0.08, y+0.12) - 0.44
	if sunDist < 0 {
		sunT := clamp01((y + 0.56) / 0.88)
		sunCol := lerpColor(color.NRGBA{238, 72, 82, 255}, color.NRGBA{198, 36, 52, 255}, sunT)
		col = blend(col, sunCol)
	}

	// 3. Minimalist modern gamepad silhouette (centered slightly up-left)
	gx, gy := x+0.08, y+0.02
	// Soft drop shadow
	if sdGamepad(gx-0.02, gy-0.03) < 0 {
		col = blend(col, color.NRGBA{10, 14, 20, 120})
	}
	if sdGamepad(gx, gy) < 0 {
		gpT := clamp01((gy + 0.35) / 0.70)
		gpCol := lerpColor(color.NRGBA{244, 248, 252, 255}, color.NRGBA{206, 218, 232, 255}, gpT)
		col = blend(col, gpCol)

		// D-pad on left
		d1 := sdRoundBox(gx+0.25, gy-0.01, 0.085, 0.028, 0.012)
		d2 := sdRoundBox(gx+0.25, gy-0.01, 0.028, 0.085, 0.012)
		if math.Min(d1, d2) < 0 {
			col = blend(col, color.NRGBA{32, 46, 62, 255})
		}

		// 4 face buttons on right
		btnOffset := 0.072
		bx, by := gx-0.24, gy-0.01
		if math.Hypot(bx, by-btnOffset) < 0.034 ||
			math.Hypot(bx, by+btnOffset) < 0.034 ||
			math.Hypot(bx-btnOffset, by) < 0.034 ||
			math.Hypot(bx+btnOffset, by) < 0.034 {
			col = blend(col, color.NRGBA{32, 46, 62, 255})
		}
	}

	// 4. Steam-sale discount badge (bright green rounded pill/circle in bottom-right with bold "%")
	tx, ty := x-0.42, y-0.40
	// Badge shadow
	if math.Hypot(tx-0.02, ty-0.03) < 0.36 {
		col = blend(col, color.NRGBA{8, 12, 18, 150})
	}
	badgeDist := math.Hypot(tx, ty) - 0.35
	if badgeDist < 0 {
		bt := clamp01((tx + ty + 0.7) / 1.4)
		bCol := lerpColor(color.NRGBA{164, 208, 7, 255}, color.NRGBA{76, 107, 34, 255}, bt)
		col = blend(col, bCol)
		// Thin crisp rim
		if badgeDist > -0.026 {
			col = blend(col, color.NRGBA{220, 245, 130, 150})
		}

		// Bold "%" symbol inside badge
		if sdPercent(tx, ty) < 0 {
			col = blend(col, color.NRGBA{250, 255, 240, 255})
		}
	}

	return col
}

func sdGamepad(x, y float64) float64 {
	// Main horizontal body
	body := sdRoundBox(x, y+0.02, 0.42, 0.21, 0.14)
	// Left & right ergonomic grips
	leftGrip := sdCapsule(x, y, -0.34, 0.02, -0.44, 0.28, 0.14)
	rightGrip := sdCapsule(x, y, 0.34, 0.02, 0.44, 0.28, 0.14)
	return math.Min(body, math.Min(leftGrip, rightGrip))
}

func sdPercent(x, y float64) float64 {
	// Diagonal slash
	slash := sdCapsule(x, y, -0.11, 0.13, 0.11, -0.13, 0.036)
	// Top-left ring
	r1 := math.Abs(math.Hypot(x+0.11, y+0.10)-0.068) - 0.026
	// Bottom-right ring
	r2 := math.Abs(math.Hypot(x-0.11, y-0.10)-0.068) - 0.026
	return math.Min(slash, math.Min(r1, r2))
}

func sdRoundBox(x, y, bx, by, r float64) float64 {
	qx := math.Abs(x) - bx + r
	qy := math.Abs(y) - by + r
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func sdCapsule(px, py, ax, ay, bx, by, r float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	h := clamp01((pax*bax + pay*bay) / (bax*bax + bay*bay))
	return math.Hypot(pax-bax*h, pay-bay*h) - r
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerpColor(a, b color.NRGBA, t float64) color.NRGBA {
	return color.NRGBA{
		R: uint8(math.Round(float64(a.R) + (float64(b.R)-float64(a.R))*t)),
		G: uint8(math.Round(float64(a.G) + (float64(b.G)-float64(a.G))*t)),
		B: uint8(math.Round(float64(a.B) + (float64(b.B)-float64(a.B))*t)),
		A: uint8(math.Round(float64(a.A) + (float64(b.A)-float64(a.A))*t)),
	}
}

func blend(dst, src color.NRGBA) color.NRGBA {
	sa := float64(src.A) / 255.0
	da := 1.0 - sa
	return color.NRGBA{
		R: uint8(math.Round(float64(src.R)*sa + float64(dst.R)*da)),
		G: uint8(math.Round(float64(src.G)*sa + float64(dst.G)*da)),
		B: uint8(math.Round(float64(src.B)*sa + float64(dst.B)*da)),
		A: 255,
	}
}

// writeMultiSizeICO writes a standard Windows .ico file containing PNG-encoded frames at each requested size.
func writeMultiSizeICO(outPath string, src image.Image, sizes []int) error {
	frames := make([][]byte, 0, len(sizes))
	for _, sz := range sizes {
		dst := image.NewNRGBA(image.Rect(0, 0, sz, sz))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			return err
		}
		frames = append(frames, buf.Bytes())
	}

	var out bytes.Buffer
	// ICONDIR header (6 bytes)
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))            // reserved
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))            // type = 1 (ICO)
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(frames)))  // image count

	offset := uint32(6 + 16*len(frames))
	for i, sz := range sizes {
		w := uint8(sz)
		h := uint8(sz)
		if sz >= 256 {
			w, h = 0, 0 // 0 represents 256 in ICO format
		}
		_ = out.WriteByte(w)
		_ = out.WriteByte(h)
		_ = out.WriteByte(0)                                          // color palette
		_ = out.WriteByte(0)                                          // reserved
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))        // color planes
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))       // bits per pixel
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(frames[i])))
		_ = binary.Write(&out, binary.LittleEndian, offset)
		offset += uint32(len(frames[i]))
	}
	for _, fr := range frames {
		out.Write(fr)
	}
	return os.WriteFile(outPath, out.Bytes(), 0o644)
}
