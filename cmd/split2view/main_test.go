package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func repoPath(elems ...string) string {
	return filepath.Join(append([]string{"..", ".."}, elems...)...)
}

func loadExampleImage(tb testing.TB) image.Image {
	tb.Helper()
	path := repoPath("example", "target-equal.jpeg")
	img, err := loadImage(path)
	if err != nil {
		tb.Fatalf("loadImage(%s): %v", path, err)
	}
	return img
}

func TestBGMatcherMatchesReferenceFormula(t *testing.T) {
	bgs := []color.RGBA{
		{R: 0, G: 0, B: 0, A: 255},
		{R: 10, G: 128, B: 250, A: 255},
		{R: 255, G: 255, B: 255, A: 255},
	}
	tols := []int{-10, -1, 0, 1, 18, 254, 255, 300}
	vals := []uint8{0, 1, 9, 10, 11, 28, 110, 128, 146, 232, 250, 254, 255}

	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}

	for _, bg := range bgs {
		for _, tol := range tols {
			m := newBGMatcher(bg, tol)
			for _, r := range vals {
				for _, g := range vals {
					for _, b := range vals {
						want := max(abs(int(r)-int(bg.R)), abs(int(g)-int(bg.G)), abs(int(b)-int(bg.B))) > tol
						if got := m.isForeground(r, g, b); got != want {
							t.Fatalf("bg=%v tol=%d rgb=(%d,%d,%d): got %v, want %v", bg, tol, r, g, b, got, want)
						}
					}
				}
			}
		}
	}
}

func TestExampleSquareFalseMatchesCommittedViews(t *testing.T) {
	img := loadExampleImage(t)
	bounds := img.Bounds()
	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, 18)
	if len(spans) != 4 {
		t.Fatalf("detected %d spans, want 4", len(spans))
	}
	boxes := detectViewBoxes(img, bounds, spans, bg, 18)

	names := []string{"1_front.png", "2_left.png", "3_back.png", "4_right.png"}
	outDir := t.TempDir()
	if _, _, err := saveDetectedViews(img, boxes, bg, 48, false, outDir, names); err != nil {
		t.Fatalf("saveDetectedViews: %v", err)
	}

	for _, name := range names {
		gotBytes, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		checkView(t, gotBytes, repoPath("testdata", "detected", name))
	}
}

func checkView(t *testing.T, got []byte, path string) {
	t.Helper()
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("generated PNG differs from %s", path)
	}
}

func TestExampleDetectionInvariants(t *testing.T) {
	img := loadExampleImage(t)
	bounds := img.Bounds()
	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, 18)
	boxes := detectViewBoxes(img, bounds, spans, bg, 18)

	if len(boxes) != 4 {
		t.Fatalf("got %d boxes (%v), want 4", len(boxes), boxes)
	}
	for i, v := range boxes {
		if v.minX < bounds.Min.X || v.maxX >= bounds.Max.X || v.minX > v.maxX {
			t.Errorf("box[%d] X = %d..%d out of bounds %v", i, v.minX, v.maxX, bounds)
		}
		if i > 0 && v.minX <= boxes[i-1].maxX {
			t.Errorf("box[%d] = %+v overlaps previous %+v", i, v, boxes[i-1])
		}
		if v.minY < bounds.Min.Y || v.maxY >= bounds.Max.Y || v.minY > v.maxY {
			t.Errorf("box[%d] Y = %d..%d out of bounds %v", i, v.minY, v.maxY, bounds)
		}
	}
}

func TestSyntheticImageFormats(t *testing.T) {
	// Non-zero origin rectangle with 4 bars and a small internal gap + noise speck.
	rect := image.Rect(10, 20, 410, 220)
	bg := color.RGBA{R: 240, G: 242, B: 245, A: 255}
	fg := color.RGBA{R: 20, G: 40, B: 80, A: 255}

	rgba := image.NewRGBA(rect)
	draw.Draw(rgba, rect, &image.Uniform{C: bg}, image.Point{}, draw.Src)

	barX := [][2]int{{30, 80}, {120, 170}, {210, 260}, {300, 350}}
	for _, bx := range barX {
		for y := 50; y <= 180; y++ {
			for x := bx[0]; x <= bx[1]; x++ {
				rgba.SetRGBA(x, y, fg)
			}
		}
	}
	// 2-pixel internal vertical gap inside bar 1 (should merge since mergeGap = max(4, 400/200) = 4).
	for y := 50; y <= 180; y++ {
		rgba.SetRGBA(55, y, bg)
		rgba.SetRGBA(56, y, bg)
	}
	// Isolated 3-pixel-wide noise speck (should be filtered out since minSpanW = max(10, 400/40) = 10).
	for y := 80; y <= 90; y++ {
		for x := 380; x <= 382; x++ {
			rgba.SetRGBA(x, y, fg)
		}
	}

	// Build NRGBA, Paletted, and PNG-roundtripped equivalents.
	nrgba := image.NewNRGBA(rect)
	draw.Draw(nrgba, rect, rgba, rect.Min, draw.Src)

	pal := color.Palette{bg, fg}
	paletted := image.NewPaletted(rect, pal)
	draw.Draw(paletted, rect, rgba, rect.Min, draw.Src)

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, rgba); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	decodedPNG, err := png.Decode(&pngBuf)
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}

	cases := []struct {
		name string
		img  image.Image
		dx   int
		dy   int
	}{
		{"RGBA_nonzero_origin", rgba, 0, 0},
		{"NRGBA_nonzero_origin", nrgba, 0, 0},
		{"Paletted_nonzero_origin", paletted, 0, 0},
		{"DecodedPNG_zero_origin", decodedPNG, -rect.Min.X, -rect.Min.Y},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.img.Bounds()
			gotBG := sampleBackground(tc.img, b)
			if gotBG != bg {
				t.Fatalf("bg = %+v, want %+v", gotBG, bg)
			}
			spans := detectHorizontalSpans(tc.img, b, gotBG, 18)
			if len(spans) != 4 {
				t.Fatalf("got %d spans (%v), want 4", len(spans), spans)
			}
			for i, bx := range barX {
				want := span{minX: bx[0] + tc.dx, maxX: bx[1] + tc.dx}
				if spans[i] != want {
					t.Errorf("span[%d] = %+v, want %+v", i, spans[i], want)
				}
			}
			boxes := detectViewBoxes(tc.img, b, spans, gotBG, 18)
			for i, v := range boxes {
				if v.minY != 50+tc.dy || v.maxY != 180+tc.dy {
					t.Errorf("box[%d] vertical bounds = (%d, %d), want (%d, %d)", i, v.minY, v.maxY, 50+tc.dy, 180+tc.dy)
				}
			}
		})
	}
}

func TestSplitEqualRGBAAndYCbCr(t *testing.T) {
	img := loadExampleImage(t)
	bounds := img.Bounds()
	names := []string{"1_front.png", "2_left.png", "3_back.png", "4_right.png"}

	outYCbCr := t.TempDir()
	if err := splitEqual(img, bounds, outYCbCr, names); err != nil {
		t.Fatalf("splitEqual(YCbCr): %v", err)
	}

	// Convert to RGBA and confirm splitEqual's zero-copy SubImage path writes identical bytes.
	rgba := image.NewRGBA(bounds)
	draw.Draw(rgba, bounds, img, bounds.Min, draw.Src)
	outRGBA := t.TempDir()
	if err := splitEqual(rgba, bounds, outRGBA, names); err != nil {
		t.Fatalf("splitEqual(RGBA): %v", err)
	}

	for _, name := range names {
		a, err := os.ReadFile(filepath.Join(outYCbCr, name))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(outRGBA, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between YCbCr and RGBA splitEqual paths", name)
		}
		checkView(t, a, repoPath("views", "target-equal", "target-equal_"+name))
	}
}

func TestUniformImageFallback(t *testing.T) {
	rect := image.Rect(0, 0, 100, 80)
	bg := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	img := image.NewRGBA(rect)
	draw.Draw(img, rect, &image.Uniform{C: bg}, image.Point{}, draw.Src)

	if spans := detectHorizontalSpans(img, rect, bg, 18); len(spans) != 0 {
		t.Fatalf("expected 0 spans on uniform image, got %v", spans)
	}
	boxes := detectViewBoxes(img, rect, []span{{minX: 0, maxX: 99}}, bg, 18)
	if len(boxes) != 1 || boxes[0].minY != 0 || boxes[0].maxY != 79 {
		t.Fatalf("expected fallback (0, 79), got %+v", boxes)
	}
}

func TestTargetOffsetVerticalAlignment(t *testing.T) {
	path := repoPath("example", "target-offset.png")
	img, err := loadImage(path)
	if err != nil {
		t.Fatalf("loadImage(%s): %v", path, err)
	}

	bounds := img.Bounds()
	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, 18)
	if len(spans) != 4 {
		t.Fatalf("detected %d spans, want 4", len(spans))
	}
	boxes := detectViewBoxes(img, bounds, spans, bg, 18)

	const pad = 48
	outDir := t.TempDir()
	names := []string{"1_front.png", "2_left.png", "3_back.png", "4_right.png"}
	canvasW, canvasH, err := saveDetectedViews(img, boxes, bg, pad, true, outDir, names)
	if err != nil {
		t.Fatalf("saveDetectedViews: %v", err)
	}
	if canvasW != canvasH {
		t.Fatalf("expected square canvas, got %dx%d", canvasW, canvasH)
	}

	for _, name := range names {
		outImg, err := loadImage(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		ob := outImg.Bounds()
		if ob.Dx() != canvasW || ob.Dy() != canvasH {
			t.Fatalf("%s size = %dx%d, want %dx%d", name, ob.Dx(), ob.Dy(), canvasW, canvasH)
		}
		outSpans := detectHorizontalSpans(outImg, ob, bg, 18)
		if len(outSpans) != 1 {
			t.Fatalf("%s detected %d spans, want 1", name, len(outSpans))
		}
		outBoxes := detectViewBoxes(outImg, ob, outSpans, bg, 18)
		v := outBoxes[0]

		topPad := v.minY
		botPad := ob.Dy() - 1 - v.maxY
		leftPad := v.minX
		rightPad := ob.Dx() - 1 - v.maxX

		if topPad < pad-1 || topPad > pad+1 {
			t.Errorf("%s topPad = %d, want %d±1", name, topPad, pad)
		}
		if botPad < pad-1 || botPad > pad+1 {
			t.Errorf("%s botPad = %d, want %d±1", name, botPad, pad)
		}
		if diff := leftPad - rightPad; diff < -2 || diff > 2 {
			t.Errorf("%s not horizontally centered: leftPad=%d rightPad=%d", name, leftPad, rightPad)
		}
	}
}

func TestSyntheticOffsetAndScaledViews(t *testing.T) {
	// 4 views placed at different Y offsets and different heights.
	rect := image.Rect(0, 0, 500, 300)
	bg := color.RGBA{R: 140, G: 140, B: 140, A: 255}
	fg := color.RGBA{R: 30, G: 30, B: 30, A: 255}

	src := image.NewRGBA(rect)
	draw.Draw(src, rect, &image.Uniform{C: bg}, image.Point{}, draw.Src)

	rects := []image.Rectangle{
		image.Rect(20, 60, 80, 220),    // 60x160
		image.Rect(140, 20, 190, 170),  // 50x150 (shifted up & shorter)
		image.Rect(260, 110, 320, 250), // 60x140 (shifted down & shorter)
		image.Rect(380, 90, 420, 250),  // 40x160 (shifted down, full height)
	}
	for _, r := range rects {
		draw.Draw(src, r, &image.Uniform{C: fg}, image.Point{}, draw.Src)
	}

	spans := detectHorizontalSpans(src, rect, bg, 18)
	if len(spans) != 4 {
		t.Fatalf("got %d spans, want 4", len(spans))
	}
	boxes := detectViewBoxes(src, rect, spans, bg, 18)

	const pad = 20
	outDir := t.TempDir()
	names := []string{"1.png", "2.png", "3.png", "4.png"}
	canvasW, canvasH, err := saveDetectedViews(src, boxes, bg, pad, true, outDir, names)
	if err != nil {
		t.Fatalf("saveDetectedViews: %v", err)
	}
	if canvasW != 200 || canvasH != 200 {
		t.Fatalf("canvas = %dx%d, want 200x200", canvasW, canvasH)
	}

	for _, name := range names {
		outImg, err := loadImage(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		ob := outImg.Bounds()
		outSpans := detectHorizontalSpans(outImg, ob, bg, 18)
		outBoxes := detectViewBoxes(outImg, ob, outSpans, bg, 18)
		v := outBoxes[0]
		if v.minY != pad || ob.Dy()-1-v.maxY != pad {
			t.Errorf("%s vertical bounds = %d..%d (canvasH=%d), want %d..%d",
				name, v.minY, v.maxY, ob.Dy(), pad, ob.Dy()-1-pad)
		}
	}
}

func TestDrawScaled(t *testing.T) {
	// Non-zero origin RGBA and NRGBA sources with a uniform solid fill should stay solid after scaling.
	srcRect := image.Rect(10, 20, 50, 100)
	c := color.RGBA{R: 42, G: 128, B: 210, A: 255}

	rgba := image.NewRGBA(srcRect)
	draw.Draw(rgba, srcRect, &image.Uniform{C: c}, image.Point{}, draw.Src)

	nrgba := image.NewNRGBA(srcRect)
	draw.Draw(nrgba, srcRect, rgba, srcRect.Min, draw.Src)

	for _, tc := range []struct {
		name string
		src  image.Image
	}{
		{"RGBA_nonzero_origin", rgba},
		{"NRGBA_nonzero_origin", nrgba},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dst := image.NewRGBA(image.Rect(0, 0, 80, 140))
			dstRect := image.Rect(10, 10, 60, 120)
			drawScaled(dst, dstRect, tc.src, srcRect)

			for y := dstRect.Min.Y; y < dstRect.Max.Y; y++ {
				for x := dstRect.Min.X; x < dstRect.Max.X; x++ {
					if got := dst.RGBAAt(x, y); got != c {
						t.Fatalf("at (%d,%d) got %v, want %v", x, y, got, c)
					}
				}
			}
		})
	}
}

func TestOutputTarget(t *testing.T) {
	cases := []struct {
		outDir  string
		inPath  string
		wantDir string
		want0   string
	}{
		{"views", "example/target.jpeg", filepath.Join("views", "target"), "target_1_front.png"},
		{"views", "knight.png", filepath.Join("views", "knight"), "knight_1_front.png"},
		{"out", "dir/hero.v2.jpg", filepath.Join("out", "hero.v2"), "hero.v2_1_front.png"},
		{"views", "noext", filepath.Join("views", "noext"), "noext_1_front.png"},
		{"views", ".png", filepath.Join("views", "view"), "view_1_front.png"},
	}

	for _, tc := range cases {
		gotDir, gotNames := outputTarget(tc.outDir, tc.inPath)
		if gotDir != tc.wantDir {
			t.Errorf("outputTarget(%q, %q) dir = %q, want %q", tc.outDir, tc.inPath, gotDir, tc.wantDir)
		}
		if len(gotNames) != 4 || gotNames[0] != tc.want0 {
			t.Errorf("outputTarget(%q, %q) names = %v, want first=%q (len 4)", tc.outDir, tc.inPath, gotNames, tc.want0)
		}
	}
}

func BenchmarkLoadImage(b *testing.B) {
	path := repoPath("example", "target-equal.jpeg")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := loadImage(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDetectHorizontalSpans(b *testing.B) {
	img := loadExampleImage(b)
	bounds := img.Bounds()
	bg := sampleBackground(img, bounds)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		spans := detectHorizontalSpans(img, bounds, bg, 18)
		if len(spans) != 4 {
			b.Fatalf("got %d spans", len(spans))
		}
	}
}

func BenchmarkDetectViewBoxes(b *testing.B) {
	img := loadExampleImage(b)
	bounds := img.Bounds()
	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, 18)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		boxes := detectViewBoxes(img, bounds, spans, bg, 18)
		if len(boxes) != 4 || boxes[0].minY >= boxes[0].maxY {
			b.Fatalf("bad boxes: %+v", boxes)
		}
	}
}

func BenchmarkPipelineDetectOnly(b *testing.B) {
	img := loadExampleImage(b)
	bounds := img.Bounds()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		bg := sampleBackground(img, bounds)
		spans := detectHorizontalSpans(img, bounds, bg, 18)
		boxes := detectViewBoxes(img, bounds, spans, bg, 18)
		if len(boxes) != 4 || boxes[0].minY >= boxes[0].maxY {
			b.Fatal("unexpected detection")
		}
	}
}

func BenchmarkSave4ViewsSquare(b *testing.B) {
	img := loadExampleImage(b)
	bounds := img.Bounds()
	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, 18)
	boxes := detectViewBoxes(img, bounds, spans, bg, 18)
	names := []string{"1_front.png", "2_left.png", "3_back.png", "4_right.png"}
	outDir := b.TempDir()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, _, err := saveDetectedViews(img, boxes, bg, 48, true, outDir, names); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEndToEndSquare(b *testing.B) {
	path := repoPath("example", "target-equal.jpeg")
	outDir := b.TempDir()
	names := []string{"1_front.png", "2_left.png", "3_back.png", "4_right.png"}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		img, err := loadImage(path)
		if err != nil {
			b.Fatal(err)
		}
		bounds := img.Bounds()
		bg := sampleBackground(img, bounds)
		spans := detectHorizontalSpans(img, bounds, bg, 18)
		boxes := detectViewBoxes(img, bounds, spans, bg, 18)
		if _, _, err := saveDetectedViews(img, boxes, bg, 48, true, outDir, names); err != nil {
			b.Fatal(err)
		}
	}
}
