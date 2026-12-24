package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func testLogo(t *testing.T) image.Image {
	t.Helper()
	b, err := os.ReadFile("resources/tray.png")
	if err != nil {
		t.Fatal(err)
	}
	img := decodeTrayLogo(b)
	if img == nil {
		t.Fatal("decodeTrayLogo returned nil")
	}
	return img
}

func TestFormatTrayTooltip(t *testing.T) {
	snap := QuotaSnapshot{
		OK:         true,
		Limit5h:    QuotaWindow{Present: true, UsedRatio: 0.228},
		MonthTotal: QuotaWindow{Present: true, UsedRatio: 0.114},
	}
	ov := SessionOverview{ActiveCount: 2}
	if got, want := formatTrayTooltip(snap, ov), "5h 23% · 月 11% · 2 个会话运行中"; got != want {
		t.Fatalf("tooltip = %q, want %q", got, want)
	}

	snap.OK = false
	snap.Error = "timeout"
	ov.ActiveCount = 0
	if got, want := formatTrayTooltip(snap, ov), "5h 23% · 月 11% · 0 个会话运行中 · 刷新异常"; got != want {
		t.Fatalf("error tooltip = %q, want %q", got, want)
	}

	empty := formatTrayTooltip(QuotaSnapshot{}, SessionOverview{})
	if empty != "Kimi Glance · 0 个会话运行中" {
		t.Fatalf("empty tooltip = %q", empty)
	}
}

func decodeRing(t *testing.T, remaining float64) image.Image {
	t.Helper()
	b, err := renderTrayRingPNG(remaining, testLogo(t))
	if err != nil {
		t.Fatalf("renderTrayRingPNG(%v): %v", remaining, err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if img.Bounds().Dx() != trayRingSize || img.Bounds().Dy() != trayRingSize {
		t.Fatalf("size = %v", img.Bounds())
	}
	return img
}

func countRingPixels(img image.Image, test func(color.NRGBA) bool) int {
	n := 0
	for y := 0; y < trayRingSize; y++ {
		for x := 0; x < trayRingSize; x++ {
			d := math.Hypot(float64(x)+0.5-16, float64(y)+0.5-16)
			if d < 11.5 {
				continue
			}
			r, g, b, a := img.At(x, y).RGBA()
			c := color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
			if c.A > 200 && test(c) {
				n++
			}
		}
	}
	return n
}

func TestRenderTrayRingPNG(t *testing.T) {
	full := decodeRing(t, 1.0)
	half := decodeRing(t, 0.5)
	empty := decodeRing(t, 0.0)

	for _, pt := range [][2]int{{0, 0}, {31, 31}} {
		_, _, _, a := full.At(pt[0], pt[1]).RGBA()
		if a != 0 {
			t.Fatalf("corner pixel %v alpha = %d, want transparent", pt, a)
		}
	}

	cr, cg, cb, ca := full.At(16, 16).RGBA()
	if ca>>8 < 250 || cb>>8 < 200 || cr>>8 > 80 || cg>>8 > 180 {
		t.Fatalf("center logo pixel = rgba(%d,%d,%d,%d), want opaque Kimi blue", cr>>8, cg>>8, cb>>8, ca>>8)
	}
	whiteBars := 0
	for y := 8; y < 24; y++ {
		for x := 8; x < 24; x++ {
			r, g, b, a := full.At(x, y).RGBA()
			if a>>8 > 230 && r>>8 > 220 && g>>8 > 220 && b>>8 > 220 {
				whiteBars++
			}
		}
	}
	if whiteBars < 4 {
		t.Fatalf("expected white bars of logo in center, got %d white pixels", whiteBars)
	}

	isBlue := func(c color.NRGBA) bool { return c.B > 180 && c.R < 80 }
	fullBlue := countRingPixels(full, isBlue)
	halfBlue := countRingPixels(half, isBlue)
	emptyBlue := countRingPixels(empty, isBlue)
	if !(fullBlue > halfBlue && halfBlue > 20 && emptyBlue == 0) {
		t.Fatalf("ring blue pixel counts full=%d half=%d empty=%d", fullBlue, halfBlue, emptyBlue)
	}

	low := decodeRing(t, 0.05)
	isRed := func(c color.NRGBA) bool { return c.R > 200 && c.G < 100 }
	if n := countRingPixels(low, isRed); n < 5 {
		t.Fatalf("expected red ring at 5%% remaining, red pixels=%d", n)
	}

	if trayRingIconKey(0.771) != trayRingIconKey(0.768) {
		t.Fatal("icon key should quantize to integer percent")
	}
	if trayRingIconKey(0.771) == trayRingIconKey(0.75) {
		t.Fatal("icon key should change across integer percent")
	}
}

func TestRenderTrayTemplatePNG(t *testing.T) {
	b, err := renderTrayTemplatePNG()
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < trayRingSize; y++ {
		for x := 0; x < trayRingSize; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r != g || g != b {
				t.Fatalf("template pixel (%d,%d) is not monochrome: rgba(%d,%d,%d)", x, y, r>>8, g>>8, b>>8)
			}
		}
	}

	for _, x := range []int{12, 20} {
		if _, _, _, a := img.At(x, 16).RGBA(); a>>8 > 15 {
			t.Fatalf("eye hole (%d,16) alpha = %d, want transparent", x, a>>8)
		}
	}
	for _, pt := range [][2]int{{16, 4}, {16, 16}, {16, 27}, {4, 16}, {27, 16}} {
		if _, _, _, a := img.At(pt[0], pt[1]).RGBA(); a>>8 < 240 {
			t.Fatalf("logo body %v alpha = %d, want nearly opaque", pt, a>>8)
		}
	}
	for _, pt := range [][2]int{{0, 0}, {31, 31}} {
		if _, _, _, a := img.At(pt[0], pt[1]).RGBA(); a != 0 {
			t.Fatalf("corner %v should be transparent, alpha = %d", pt, a>>8)
		}
	}
}

func TestExportTrayRingPreviews(t *testing.T) {
	dir := os.Getenv("TRAY_RING_OUT_DIR")
	if dir == "" {
		t.Skip("TRAY_RING_OUT_DIR not set")
	}
	for _, pct := range []float64{1.0, 0.75, 0.5, 0.23, 0.15, 0.05} {
		b, err := renderTrayRingPNG(pct, testLogo(t))
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(dir, "ring-"+trayRingIconKey(pct)+".png")
		if err := os.WriteFile(name, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tb, err := renderTrayTemplatePNG()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "template.png"), tb, 0o644); err != nil {
		t.Fatal(err)
	}
}
