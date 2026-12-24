package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
	"strconv"
	"strings"
)

const trayRingSize = 32

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func trayRingIconKey(remainingRatio float64) string {
	return strconv.Itoa(int(math.Round(clampUnit(remainingRatio) * 100)))
}

func decodeTrayLogo(b []byte) image.Image {
	if len(b) == 0 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return img
}

func formatTrayTooltip(snap QuotaSnapshot, ov SessionOverview) string {
	parts := []string{}
	if snap.Limit5h.Present {
		parts = append(parts, fmt.Sprintf("5h %d%%", int(math.Round(clampUnit(snap.Limit5h.UsedRatio)*100))))
	}
	if snap.MonthTotal.Present {
		parts = append(parts, fmt.Sprintf("月 %d%%", int(math.Round(clampUnit(snap.MonthTotal.UsedRatio)*100))))
	}
	parts = append(parts, fmt.Sprintf("%d 个会话运行中", ov.ActiveCount))
	if !snap.Limit5h.Present && !snap.MonthTotal.Present {
		parts = append([]string{"Kimi Glance"}, parts...)
	}
	if !snap.OK && snap.Error != "" {
		parts = append(parts, "刷新异常")
	}
	return strings.Join(parts, " · ")
}

func trayIconIsTemplate() bool {
	return runtime.GOOS == "darwin"
}

func defaultTrayIconPNG(fallback []byte) []byte {
	if trayIconIsTemplate() {
		if b, err := renderTrayTemplatePNG(); err == nil {
			return b
		}
	}
	return fallback
}

func renderTrayTemplatePNG() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, trayRingSize, trayRingSize))
	eyes := [2]float64{12.2, 19.8}
	for y := 0; y < trayRingSize; y++ {
		for x := 0; x < trayRingSize; x++ {
			inside := 0
			for sy := 0; sy < 8; sy++ {
				py := float64(y) + (float64(sy)+0.5)/8
				for sx := 0; sx < 8; sx++ {
					px := float64(x) + (float64(sx)+0.5)/8
					if roundedRectDistance(px, py, 16, 16, 12.5, 12.5, 6.5) > 0 {
						continue
					}
					inEye := false
					for _, cx := range eyes {
						if roundedRectDistance(px, py, cx, 16, 1.6, 3.8, 1.2) <= 0 {
							inEye = true
							break
						}
					}
					if !inEye {
						inside++
					}
				}
			}
			if inside == 0 {
				continue
			}
			i := img.PixOffset(x, y)
			img.Pix[i+0] = 255
			img.Pix[i+1] = 255
			img.Pix[i+2] = 255
			img.Pix[i+3] = uint8(math.Round(float64(inside) / 64 * 255))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderTrayRingPNG(remainingRatio float64, logo image.Image) ([]byte, error) {
	q := int(math.Round(clampUnit(remainingRatio) * 100))
	frac := float64(q) / 100

	fg := color.NRGBA{R: 23, G: 131, B: 255, A: 255}
	if q < 10 {
		fg = color.NRGBA{R: 239, G: 68, B: 68, A: 255}
	} else if q < 25 {
		fg = color.NRGBA{R: 245, G: 158, B: 11, A: 255}
	}
	track := color.NRGBA{R: 148, G: 155, B: 170, A: 105}

	const (
		size    = trayRingSize
		super   = 8
		c       = float64(size) / 2
		outerR  = 15.6
		innerR  = 11.8
		midR    = (outerR + innerR) / 2
		halfW   = (outerR - innerR) / 2
		logoPx  = 18
		logoOff = (size - logoPx) / 2
	)

	endAngle := frac * 2 * math.Pi
	endX := midR * math.Sin(endAngle)
	endY := -midR * math.Cos(endAngle)
	fullRing := q >= 100

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const nSub = float64(super * super)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var sumA, sumR, sumG, sumB float64
			for sy := 0; sy < super; sy++ {
				py := float64(y) + (float64(sy)+0.5)/super - c
				for sx := 0; sx < super; sx++ {
					px := float64(x) + (float64(sx)+0.5)/super - c
					d := math.Hypot(px, py)
					inBand := d >= innerR && d <= outerR
					inArc := false
					if q > 0 {
						if fullRing {
							inArc = inBand
						} else {
							theta := math.Atan2(px, -py)
							if theta < 0 {
								theta += 2 * math.Pi
							}
							inArc = (inBand && theta <= endAngle) || math.Hypot(px-endX, py-endY) <= halfW
						}
					}
					var col color.NRGBA
					switch {
					case inArc:
						col = fg
					case inBand:
						col = track
					default:
						continue
					}
					a := float64(col.A)
					sumA += a
					sumR += float64(col.R) * a
					sumG += float64(col.G) * a
					sumB += float64(col.B) * a
				}
			}
			i := img.PixOffset(x, y)
			if sumA <= 0 {
				continue
			}
			img.Pix[i+0] = uint8(math.Round(sumR / sumA))
			img.Pix[i+1] = uint8(math.Round(sumG / sumA))
			img.Pix[i+2] = uint8(math.Round(sumB / sumA))
			img.Pix[i+3] = uint8(math.Round(sumA / nSub))
		}
	}

	if logo != nil {
		lb := logo.Bounds()
		lw, lh := float64(lb.Dx()), float64(lb.Dy())
		for y := logoOff; y < logoOff+logoPx; y++ {
			sy := (float64(y-logoOff) + 0.5) * lh / logoPx
			for x := logoOff; x < logoOff+logoPx; x++ {
				sx := (float64(x-logoOff) + 0.5) * lw / logoPx
				sc := sampleBilinear(logo, sx-0.5, sy-0.5, lb.Min.X, lb.Min.Y, lb.Max.X, lb.Max.Y)
				dst := img.NRGBAAt(x, y)
				img.SetNRGBA(x, y, blendNRGBA(sc, dst))
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func roundedRectDistance(px, py, cx, cy, hw, hh, radius float64) float64 {
	qx := math.Abs(px-cx) - (hw - radius)
	qy := math.Abs(py-cy) - (hh - radius)
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	return outside + math.Min(math.Max(qx, qy), 0) - radius
}

func sampleBilinear(img image.Image, x, y float64, x0, y0, x1, y1 int) color.NRGBA {
	clampF := func(v, lo, hi float64) float64 {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	fx := clampF(math.Floor(x), float64(x0), float64(x1-1))
	fy := clampF(math.Floor(y), float64(y0), float64(y1-1))
	fx1 := clampF(fx+1, float64(x0), float64(x1-1))
	fy1 := clampF(fy+1, float64(y0), float64(y1-1))
	tx := clampF(x-fx, 0, 1)
	ty := clampF(y-fy, 0, 1)

	at := func(px, py int) (float64, float64, float64, float64) {
		r, g, b, a := img.At(px, py).RGBA()
		af := float64(a) / 255
		return float64(r>>8) / 255 * af, float64(g>>8) / 255 * af, float64(b>>8) / 255 * af, af
	}
	mix := func(a, b, t float64) float64 { return a*(1-t) + b*t }
	r00, g00, b00, a00 := at(int(fx), int(fy))
	r10, g10, b10, a10 := at(int(fx1), int(fy))
	r01, g01, b01, a01 := at(int(fx), int(fy1))
	r11, g11, b11, a11 := at(int(fx1), int(fy1))

	pr := mix(mix(r00, r10, tx), mix(r01, r11, tx), ty)
	pg := mix(mix(g00, g10, tx), mix(g01, g11, tx), ty)
	pb := mix(mix(b00, b10, tx), mix(b01, b11, tx), ty)
	pa := mix(mix(a00, a10, tx), mix(a01, a11, tx), ty)
	if pa <= 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		R: uint8(math.Round(clampUnit(pr/pa) * 255)),
		G: uint8(math.Round(clampUnit(pg/pa) * 255)),
		B: uint8(math.Round(clampUnit(pb/pa) * 255)),
		A: uint8(math.Round(clampUnit(pa) * 255)),
	}
}

func blendNRGBA(src, dst color.NRGBA) color.NRGBA {
	sa := float64(src.A) / 255
	da := float64(dst.A) / 255
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return color.NRGBA{}
	}
	ch := func(s, d uint8) uint8 {
		v := (float64(s)*sa + float64(d)*da*(1-sa)) / outA
		return uint8(math.Round(clampUnit(v/255) * 255))
	}
	return color.NRGBA{R: ch(src.R, dst.R), G: ch(src.G, dst.G), B: ch(src.B, dst.B), A: uint8(math.Round(outA * 255))}
}
