package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

const (
	minParallelPixels     = 256 * 256
	maxUnscaledHeightDiff = 1
)

type span struct {
	minX int
	maxX int
}

type viewBox struct {
	minX, maxX int
	minY, maxY int
}

func (v viewBox) width() int  { return v.maxX - v.minX + 1 }
func (v viewBox) height() int { return v.maxY - v.minY + 1 }

// bgMatcher checks whether an 8-bit RGB pixel differs from the background
// color by more than tol on any channel.
type bgMatcher struct {
	loR, hiR uint8
	loG, hiG uint8
	loB, hiB uint8
}

func newBGMatcher(bg color.RGBA, tol int) bgMatcher {
	if tol < 0 {
		// Inverted bounds: no uint8 falls in [255, 0], so every pixel is foreground.
		return bgMatcher{loR: 255, hiR: 0}
	}
	return bgMatcher{
		loR: uint8(max(0, int(bg.R)-tol)),
		hiR: uint8(min(255, int(bg.R)+tol)),
		loG: uint8(max(0, int(bg.G)-tol)),
		hiG: uint8(min(255, int(bg.G)+tol)),
		loB: uint8(max(0, int(bg.B)-tol)),
		hiB: uint8(min(255, int(bg.B)+tol)),
	}
}

func (m bgMatcher) isForeground(r, g, b uint8) bool {
	return r < m.loR || r > m.hiR ||
		g < m.loG || g > m.hiG ||
		b < m.loB || b > m.hiB
}

// rowReader provides sequential RGBA bytes for each row of an image without
// per-pixel interface boxing or duplicating the entire image in memory.
type rowReader struct {
	src  image.Image
	rgba *image.RGBA // non-nil when src is already *image.RGBA
	buf  *image.RGBA // 1-row scratch buffer for converting other image types
	minX int
	w    int
}

func newRowReader(src image.Image, b image.Rectangle) rowReader {
	w := b.Dx()
	if rgba, ok := src.(*image.RGBA); ok {
		return rowReader{src: src, rgba: rgba, minX: b.Min.X, w: w}
	}
	return rowReader{
		src:  src,
		buf:  image.NewRGBA(image.Rect(0, 0, w, 1)),
		minX: b.Min.X,
		w:    w,
	}
}

func (r *rowReader) row(y int) []byte {
	if r.rgba != nil {
		off := r.rgba.PixOffset(r.minX, y)
		return r.rgba.Pix[off : off+r.w*4]
	}
	draw.Draw(r.buf, r.buf.Rect, r.src, image.Pt(r.minX, y), draw.Src)
	return r.buf.Pix
}

func main() {
	inPath := flag.String("in", "", "Path to input 4-view image (PNG or JPEG)")
	outDir := flag.String("out", "views", "Base output directory (writes to <out>/<name>/<name>_1_front.png ...)")
	tol := flag.Int("tol", 18, "Background color tolerance (0-255, used with -equal=false)")
	pad := flag.Int("pad", 48, "Padding in pixels around the largest view (used with -equal=false)")
	square := flag.Bool("square", true, "Output identical square canvases (used with -equal=false)")
	equal := flag.Bool("equal", true, "Split into 4 exact equal vertical quarters (set -equal=false to auto-detect views)")

	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintf(out, "Usage: %s -in <image> [options]\n\nOptions:\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	if len(os.Args) == 1 || *inPath == "" {
		flag.Usage()
		os.Exit(1)
	}

	img, err := loadImage(*inPath)
	if err != nil {
		fatalf("failed to load image: %v", err)
	}

	targetDir, names := outputTarget(*outDir, *inPath)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		fatalf("failed to create output directory: %v", err)
	}

	bounds := img.Bounds()

	if *equal {
		if err := splitEqual(img, bounds, targetDir, names); err != nil {
			fatalf("equal split failed: %v", err)
		}
		fmt.Printf("Saved 4 equal-width views to %s/\n", targetDir)
		return
	}

	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, *tol)
	if len(spans) != 4 {
		fatalf("detected %d views instead of 4 (try adjusting -tol or use -equal=true)", len(spans))
	}

	boxes := detectViewBoxes(img, bounds, spans, bg, *tol)
	canvasW, canvasH, err := saveDetectedViews(img, boxes, bg, *pad, *square, targetDir, names)
	if err != nil {
		fatalf("%v", err)
	}

	for i, v := range boxes {
		outPath := filepath.Join(targetDir, names[i])
		fmt.Printf("Saved %-20s (%dx%d, source x=%d..%d, y=%d..%d)\n", outPath, canvasW, canvasH, v.minX, v.maxX, v.minY, v.maxY)
	}
}

func outputTarget(outDir, inPath string) (string, []string) {
	stem := inputStem(inPath)
	targetDir := filepath.Join(outDir, stem)
	names := []string{
		stem + "_1_front.png",
		stem + "_2_left.png",
		stem + "_3_back.png",
		stem + "_4_right.png",
	}
	return targetDir, names
}

func inputStem(inPath string) string {
	base := filepath.Base(inPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" || stem == "." || stem == string(filepath.Separator) {
		return "view"
	}
	return stem
}

func saveDetectedViews(
	img image.Image,
	boxes []viewBox,
	bg color.RGBA,
	pad int,
	square bool,
	outDir string,
	names []string,
) (int, int, error) {
	maxObjH := 0
	for _, v := range boxes {
		maxObjH = max(maxObjH, v.height())
	}

	// Uniformly scale views whose height differs from maxObjH so top and bottom
	// edges align across all four orthographic angles without distorting aspect ratio.
	targetDims := make([]image.Point, len(boxes))
	maxObjW := 0
	for i, v := range boxes {
		w, h := v.width(), v.height()
		if maxObjH-h > maxUnscaledHeightDiff && h > 0 {
			w = max(1, int(math.Round(float64(w)*float64(maxObjH)/float64(h))))
			h = maxObjH
		}
		targetDims[i] = image.Point{X: w, Y: h}
		maxObjW = max(maxObjW, w)
	}

	canvasW := maxObjW + 2*pad
	canvasH := maxObjH + 2*pad
	if square {
		side := max(canvasW, canvasH)
		canvasW, canvasH = side, side
	}

	// Shared baseline preserves exact top and floor alignment across all views.
	baseTop := (canvasH - maxObjH) / 2
	bgSrc := image.NewUniform(bg)
	errs := make([]error, len(boxes))

	var wg sync.WaitGroup
	for i, v := range boxes {
		wg.Go(func() {
			dstW, dstH := targetDims[i].X, targetDims[i].Y
			dstX := (canvasW - dstW) / 2
			dstY := baseTop + (maxObjH - dstH)

			canvas := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
			draw.Draw(canvas, canvas.Bounds(), bgSrc, image.Point{}, draw.Src)

			srcRect := image.Rect(v.minX, v.minY, v.maxX+1, v.maxY+1)
			dstRect := image.Rect(dstX, dstY, dstX+dstW, dstY+dstH)
			drawScaled(canvas, dstRect, img, srcRect)

			outPath := filepath.Join(outDir, names[i])
			if err := savePNG(outPath, canvas); err != nil {
				errs[i] = fmt.Errorf("failed to save %s: %w", outPath, err)
			}
		})
	}
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return 0, 0, err
		}
	}
	return canvasW, canvasH, nil
}

// drawScaled copies srcRect from src into dstRect on dst using bilinear
// interpolation, preserving exact 1:1 pixels when dimensions already match.
func drawScaled(dst *image.RGBA, dstRect image.Rectangle, src image.Image, srcRect image.Rectangle) {
	srcW, srcH := srcRect.Dx(), srcRect.Dy()
	dstW, dstH := dstRect.Dx(), dstRect.Dy()
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 {
		return
	}
	if srcW == dstW && srcH == dstH {
		draw.Draw(dst, dstRect, src, srcRect.Min, draw.Src)
		return
	}

	crop, ok := src.(*image.RGBA)
	if ok {
		crop = crop.SubImage(srcRect).(*image.RGBA)
	} else {
		crop = image.NewRGBA(image.Rect(0, 0, srcW, srcH))
		draw.Draw(crop, crop.Bounds(), src, srcRect.Min, draw.Src)
	}

	type sample struct {
		i0, i1 int
		t      float64
	}
	xSamples := make([]sample, dstW)
	xScale := float64(srcW) / float64(dstW)
	for dx := range dstW {
		sx := min(max((float64(dx)+0.5)*xScale-0.5, 0), float64(srcW-1))
		x0 := int(sx)
		xSamples[dx] = sample{i0: x0 * 4, i1: min(x0+1, srcW-1) * 4, t: sx - float64(x0)}
	}

	yScale := float64(srcH) / float64(dstH)
	for dy := range dstH {
		sy := min(max((float64(dy)+0.5)*yScale-0.5, 0), float64(srcH-1))
		y0 := int(sy)
		y1 := min(y0+1, srcH-1)
		fy := sy - float64(y0)
		invFy := 1 - fy

		row0 := crop.Pix[y0*crop.Stride:]
		row1 := crop.Pix[y1*crop.Stride:]
		dstRow := dst.Pix[dst.PixOffset(dstRect.Min.X, dstRect.Min.Y+dy):]

		for dx, xs := range xSamples {
			invFx := 1 - xs.t
			w00, w10 := invFx*invFy, xs.t*invFy
			w01, w11 := invFx*fy, xs.t*fy

			p00, p10 := row0[xs.i0:xs.i0+4], row0[xs.i1:xs.i1+4]
			p01, p11 := row1[xs.i0:xs.i0+4], row1[xs.i1:xs.i1+4]
			out := dstRow[dx*4 : dx*4+4]
			for c := range 4 {
				v := w00*float64(p00[c]) + w10*float64(p10[c]) +
					w01*float64(p01[c]) + w11*float64(p11[c])
				out[c] = uint8(v + 0.5)
			}
		}
	}
}

func splitEqual(img image.Image, bounds image.Rectangle, outDir string, names []string) error {
	w := bounds.Dx()
	h := bounds.Dy()
	n := len(names)
	rgba, isRGBA := img.(*image.RGBA)
	errs := make([]error, n)

	var wg sync.WaitGroup
	for i, name := range names {
		x0 := bounds.Min.X + (i*w)/n
		x1 := bounds.Min.X + ((i+1)*w)/n
		wg.Go(func() {
			var view image.Image
			if isRGBA {
				view = rgba.SubImage(image.Rect(x0, bounds.Min.Y, x1, bounds.Max.Y))
			} else {
				canvas := image.NewRGBA(image.Rect(0, 0, x1-x0, h))
				draw.Draw(canvas, canvas.Bounds(), img, image.Pt(x0, bounds.Min.Y), draw.Src)
				view = canvas
			}
			errs[i] = savePNG(filepath.Join(outDir, name), view)
		})
	}
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func sampleBackground(img image.Image, b image.Rectangle) color.RGBA {
	insetX := min(4, b.Dx()/20)
	insetY := min(4, b.Dy()/20)
	pts := [4]image.Point{
		{b.Min.X + insetX, b.Min.Y + insetY},
		{b.Max.X - 1 - insetX, b.Min.Y + insetY},
		{b.Min.X + insetX, b.Max.Y - 1 - insetY},
		{b.Max.X - 1 - insetX, b.Max.Y - 1 - insetY},
	}

	var rs, gs, bs [4]int
	for i, p := range pts {
		r, g, bl, _ := img.At(p.X, p.Y).RGBA()
		rs[i], gs[i], bs[i] = int(r>>8), int(g>>8), int(bl>>8)
	}
	slices.Sort(rs[:])
	slices.Sort(gs[:])
	slices.Sort(bs[:])

	return color.RGBA{
		R: uint8((rs[1] + rs[2]) / 2),
		G: uint8((gs[1] + gs[2]) / 2),
		B: uint8((bs[1] + bs[2]) / 2),
		A: 255,
	}
}

func detectHorizontalSpans(img image.Image, b image.Rectangle, bg color.RGBA, tol int) []span {
	const minColPixels = 3
	if b.Empty() {
		return nil
	}

	w := b.Dx()
	mergeGap := max(4, w/200)
	minSpanW := max(10, w/40)

	fg := newBGMatcher(bg, tol)
	counts := countForegroundColumns(img, b, fg, minColPixels)

	var spans []span
	inSpan := false
	start := 0

	appendSpan := func(minX, maxX int) {
		// Merge tiny gaps within a single object.
		if len(spans) > 0 && minX-spans[len(spans)-1].maxX <= mergeGap {
			spans[len(spans)-1].maxX = maxX
			return
		}
		spans = append(spans, span{minX: minX, maxX: maxX})
	}

	for dx, c := range counts {
		active := c >= minColPixels
		x := b.Min.X + dx
		if active && !inSpan {
			start = x
			inSpan = true
		} else if !active && inSpan {
			appendSpan(start, x-1)
			inSpan = false
		}
	}
	if inSpan {
		appendSpan(start, b.Max.X-1)
	}

	// Filter out isolated noise specks.
	return slices.DeleteFunc(spans, func(s span) bool {
		return s.maxX-s.minX+1 < minSpanW
	})
}

func countForegroundColumns(img image.Image, b image.Rectangle, fg bgMatcher, limit uint8) []uint8 {
	w, h := b.Dx(), b.Dy()
	workers := min(runtime.GOMAXPROCS(0), 8)
	if w*h < minParallelPixels || h < workers {
		workers = 1
	}

	if workers == 1 {
		counts := make([]uint8, w)
		rr := newRowReader(img, b)
		scanColumnCounts(&rr, b.Min.Y, b.Max.Y, fg, limit, counts)
		return counts
	}

	perWorker := make([][]uint8, workers)
	var wg sync.WaitGroup
	for i := range workers {
		y0 := b.Min.Y + (i*h)/workers
		y1 := b.Min.Y + ((i+1)*h)/workers
		counts := make([]uint8, w)
		perWorker[i] = counts
		wg.Go(func() {
			rr := newRowReader(img, b)
			scanColumnCounts(&rr, y0, y1, fg, limit, counts)
		})
	}
	wg.Wait()

	total := perWorker[0]
	for _, counts := range perWorker[1:] {
		for x, c := range counts {
			if total[x] < limit {
				total[x] += min(c, limit-total[x])
			}
		}
	}
	return total
}

func scanColumnCounts(rr *rowReader, y0, y1 int, fg bgMatcher, limit uint8, counts []uint8) {
	remaining := len(counts)
	for y := y0; y < y1 && remaining > 0; y++ {
		row := rr.row(y)
		for x := 0; x < len(counts) && len(row) >= 4; x, row = x+1, row[4:] {
			if counts[x] < limit && fg.isForeground(row[0], row[1], row[2]) {
				counts[x]++
				if counts[x] == limit {
					remaining--
				}
			}
		}
	}
}

func detectViewBoxes(img image.Image, b image.Rectangle, spans []span, bg color.RGBA, tol int) []viewBox {
	boxes := make([]viewBox, len(spans))
	for i, s := range spans {
		boxes[i] = viewBox{minX: s.minX, maxX: s.maxX, minY: b.Max.Y, maxY: b.Min.Y - 1}
	}
	if b.Empty() || len(spans) == 0 {
		for i := range boxes {
			boxes[i].minY, boxes[i].maxY = b.Min.Y, b.Max.Y-1
		}
		return boxes
	}

	fg := newBGMatcher(bg, tol)
	rr := newRowReader(img, b)

	// Top-down pass: find the top edge of each view independently.
	remaining := len(boxes)
	for y := b.Min.Y; y < b.Max.Y && remaining > 0; y++ {
		row := rr.row(y)
		for i := range boxes {
			if boxes[i].minY < b.Max.Y {
				continue
			}
			if spanHasForeground(row, b.Min.X, spans[i], fg) {
				boxes[i].minY = y
				remaining--
			}
		}
	}

	// Bottom-up pass: find the bottom edge of each view independently.
	remaining = 0
	for i := range boxes {
		if boxes[i].minY < b.Max.Y {
			remaining++
		} else {
			boxes[i].minY, boxes[i].maxY = b.Min.Y, b.Max.Y-1
		}
	}
	for y := b.Max.Y - 1; y >= b.Min.Y && remaining > 0; y-- {
		row := rr.row(y)
		for i := range boxes {
			if boxes[i].maxY >= b.Min.Y || boxes[i].minY > y {
				continue
			}
			if spanHasForeground(row, b.Min.X, spans[i], fg) {
				boxes[i].maxY = y
				remaining--
			}
		}
	}

	return boxes
}

func spanHasForeground(row []byte, minX int, s span, fg bgMatcher) bool {
	const minRowPixels = 2
	fgCount := 0
	seg := row[(s.minX-minX)*4 : (s.maxX-minX+1)*4]
	for ; len(seg) >= 4; seg = seg[4:] {
		if fg.isForeground(seg[0], seg[1], seg[2]) {
			fgCount++
			if fgCount >= minRowPixels {
				return true
			}
		}
	}
	return false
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

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
