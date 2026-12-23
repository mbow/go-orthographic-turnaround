package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sort"
)

type span struct {
	minX int
	maxX int
}

func main() {
	inPath := flag.String("in", "", "Path to input 4-view image (PNG or JPEG)")
	outDir := flag.String("out", "views", "Output directory for the 4 cropped PNGs")
	tol := flag.Int("tol", 18, "Background color tolerance (0-255)")
	pad := flag.Int("pad", 48, "Padding in pixels around the largest view")
	square := flag.Bool("square", true, "Output identical square canvases (recommended for 3D tools)")
	equal := flag.Bool("equal", false, "Fallback: split into 4 exact equal vertical quarters instead of auto-detecting")
	flag.Parse()

	if *inPath == "" {
		fmt.Fprintln(os.Stderr, "Usage: go run split2views.go -in turnaround.jpg [-out views] [-pad 48] [-tol 18] [-square=true]")
		os.Exit(1)
	}

	img, err := loadImage(*inPath)
	if err != nil {
		fatalf("failed to load image: %v", err)
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatalf("failed to create output directory: %v", err)
	}

	names := []string{"1_front.png", "2_left.png", "3_back.png", "4_right.png"}
	bounds := img.Bounds()

	if *equal {
		if err := splitEqual(img, bounds, *outDir, names); err != nil {
			fatalf("equal split failed: %v", err)
		}
		fmt.Printf("Saved 4 equal-width views to %s/\n", *outDir)
		return
	}

	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, *tol)
	if len(spans) != 4 {
		fatalf("detected %d views instead of 4 (try adjusting -tol or use -equal)", len(spans))
	}

	minY, maxY := detectVerticalBounds(img, bounds, spans, bg, *tol)
	objH := maxY - minY + 1

	maxObjW := 0
	for _, s := range spans {
		if w := s.maxX - s.minX + 1; w > maxObjW {
			maxObjW = w
		}
	}

	canvasW := maxObjW + 2*(*pad)
	canvasH := objH + 2*(*pad)
	if *square {
		side := maxInt(canvasW, canvasH)
		canvasW, canvasH = side, side
	}

	// Shared vertical offset preserves exact orthographic baseline & height alignment.
	dstY := (canvasH - objH) / 2

	for i, s := range spans {
		segW := s.maxX - s.minX + 1
		dstX := (canvasW - segW) / 2

		canvas := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
		draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)

		dstRect := image.Rect(dstX, dstY, dstX+segW, dstY+objH)
		draw.Draw(canvas, dstRect, img, image.Pt(s.minX, minY), draw.Src)

		outPath := filepath.Join(*outDir, names[i])
		if err := savePNG(outPath, canvas); err != nil {
			fatalf("failed to save %s: %v", outPath, err)
		}
		fmt.Printf("Saved %-20s (%dx%d, source x=%d..%d)\n", outPath, canvasW, canvasH, s.minX, s.maxX)
	}
}

func splitEqual(img image.Image, bounds image.Rectangle, outDir string, names []string) error {
	w := bounds.Dx()
	h := bounds.Dy()
	for i := 0; i < 4; i++ {
		x0 := bounds.Min.X + (i*w)/4
		x1 := bounds.Min.X + ((i+1)*w)/4
		canvas := image.NewRGBA(image.Rect(0, 0, x1-x0, h))
		draw.Draw(canvas, canvas.Bounds(), img, image.Pt(x0, bounds.Min.Y), draw.Src)
		if err := savePNG(filepath.Join(outDir, names[i]), canvas); err != nil {
			return err
		}
	}
	return nil
}

func sampleBackground(img image.Image, b image.Rectangle) color.RGBA {
	insetX := minInt(4, b.Dx()/20)
	insetY := minInt(4, b.Dy()/20)
	pts := []image.Point{
		{b.Min.X + insetX, b.Min.Y + insetY},
		{b.Max.X - 1 - insetX, b.Min.Y + insetY},
		{b.Min.X + insetX, b.Max.Y - 1 - insetY},
		{b.Max.X - 1 - insetX, b.Max.Y - 1 - insetY},
	}

	rs, gs, bs := make([]int, 4), make([]int, 4), make([]int, 4)
	for i, p := range pts {
		r, g, bl, _ := img.At(p.X, p.Y).RGBA()
		rs[i], gs[i], bs[i] = int(r>>8), int(g>>8), int(bl>>8)
	}
	sort.Ints(rs)
	sort.Ints(gs)
	sort.Ints(bs)

	return color.RGBA{
		R: uint8((rs[1] + rs[2]) / 2),
		G: uint8((gs[1] + gs[2]) / 2),
		B: uint8((bs[1] + bs[2]) / 2),
		A: 255,
	}
}

func detectHorizontalSpans(img image.Image, b image.Rectangle, bg color.RGBA, tol int) []span {
	const minColPixels = 3
	mergeGap := maxInt(4, b.Dx()/200)
	minSpanW := maxInt(10, b.Dx()/40)

	var raw []span
	inSpan := false
	start := 0

	for x := b.Min.X; x < b.Max.X; x++ {
		fgCount := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			if colorDiff(img.At(x, y), bg) > tol {
				fgCount++
				if fgCount >= minColPixels {
					break
				}
			}
		}
		active := fgCount >= minColPixels
		if active && !inSpan {
			start = x
			inSpan = true
		} else if !active && inSpan {
			raw = append(raw, span{minX: start, maxX: x - 1})
			inSpan = false
		}
	}
	if inSpan {
		raw = append(raw, span{minX: start, maxX: b.Max.X - 1})
	}

	// Merge tiny gaps within a single object.
	var merged []span
	for _, s := range raw {
		if len(merged) > 0 && s.minX-merged[len(merged)-1].maxX <= mergeGap {
			merged[len(merged)-1].maxX = s.maxX
		} else {
			merged = append(merged, s)
		}
	}

	// Filter out isolated noise specks.
	var filtered []span
	for _, s := range merged {
		if s.maxX-s.minX+1 >= minSpanW {
			filtered = append(filtered, s)
		}
	}
	return filtered
}

func detectVerticalBounds(img image.Image, b image.Rectangle, spans []span, bg color.RGBA, tol int) (int, int) {
	minY, maxY := b.Max.Y-1, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		fgCount := 0
		for _, s := range spans {
			for x := s.minX; x <= s.maxX; x++ {
				if colorDiff(img.At(x, y), bg) > tol {
					fgCount++
					if fgCount >= 2 {
						break
					}
				}
			}
			if fgCount >= 2 {
				break
			}
		}
		if fgCount >= 2 {
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if minY > maxY {
		return b.Min.Y, b.Max.Y - 1
	}
	return minY, maxY
}

func colorDiff(c color.Color, bg color.RGBA) int {
	r, g, b, _ := c.RGBA()
	dr := absInt(int(r>>8) - int(bg.R))
	dg := absInt(int(g>>8) - int(bg.G))
	db := absInt(int(b>>8) - int(bg.B))
	return maxInt(dr, maxInt(dg, db))
}

func loadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
