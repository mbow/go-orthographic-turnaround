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
	minY, maxY := detectVerticalBounds(img, bounds, spans, bg, 18)

	names := []string{"1_front.png", "2_left.png", "3_back.png", "4_right.png"}
	outDir := t.TempDir()
	if _, _, err := saveDetectedViews(img, spans, minY, maxY, bg, 48, false, outDir, names); err != nil {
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
	minY, maxY := detectVerticalBounds(img, bounds, spans, bg, 18)

	if len(spans) != 4 {
		t.Fatalf("got %d spans (%v), want 4", len(spans), spans)
	}
	for i, s := range spans {
		if s.minX < bounds.Min.X || s.maxX >= bounds.Max.X || s.minX > s.maxX {
			t.Errorf("span[%d] = %+v out of bounds %v", i, s, bounds)
		}
		if i > 0 && s.minX <= spans[i-1].maxX {
			t.Errorf("span[%d] = %+v overlaps previous %+v", i, s, spans[i-1])
		}
	}
	if minY < bounds.Min.Y || maxY >= bounds.Max.Y || minY > maxY {
		t.Errorf("vertical bounds (%d, %d) out of bounds %v", minY, maxY, bounds)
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
			minY, maxY := detectVerticalBounds(tc.img, b, spans, gotBG, 18)
			if minY != 50+tc.dy || maxY != 180+tc.dy {
				t.Errorf("vertical bounds = (%d, %d), want (%d, %d)", minY, maxY, 50+tc.dy, 180+tc.dy)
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
		checkView(t, a, repoPath("views", name))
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
	minY, maxY := detectVerticalBounds(img, rect, []span{{minX: 0, maxX: 99}}, bg, 18)
	if minY != 0 || maxY != 79 {
		t.Fatalf("expected fallback (0, 79), got (%d, %d)", minY, maxY)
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

func BenchmarkDetectVerticalBounds(b *testing.B) {
	img := loadExampleImage(b)
	bounds := img.Bounds()
	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, 18)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		minY, maxY := detectVerticalBounds(img, bounds, spans, bg, 18)
		if minY >= maxY {
			b.Fatalf("bad bounds: %d..%d", minY, maxY)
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
		minY, maxY := detectVerticalBounds(img, bounds, spans, bg, 18)
		if len(spans) != 4 || minY >= maxY {
			b.Fatal("unexpected detection")
		}
	}
}

func BenchmarkSave4ViewsSquare(b *testing.B) {
	img := loadExampleImage(b)
	bounds := img.Bounds()
	bg := sampleBackground(img, bounds)
	spans := detectHorizontalSpans(img, bounds, bg, 18)
	minY, maxY := detectVerticalBounds(img, bounds, spans, bg, 18)
	names := []string{"1_front.png", "2_left.png", "3_back.png", "4_right.png"}
	outDir := b.TempDir()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, _, err := saveDetectedViews(img, spans, minY, maxY, bg, 48, true, outDir, names); err != nil {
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
		minY, maxY := detectVerticalBounds(img, bounds, spans, bg, 18)
		if _, _, err := saveDetectedViews(img, spans, minY, maxY, bg, 48, true, outDir, names); err != nil {
			b.Fatal(err)
		}
	}
}
