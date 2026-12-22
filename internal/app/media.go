package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

const (
	DefaultThumbMaxSide = 480
	thumbJPEGQuality    = 82
	accentSampleSize    = 16
	accentHueBuckets    = 24

	DefaultAccentHex domain.ColorHex = "#3B82F6"
	LightTextHex     domain.ColorHex = "#FFFFFF"
	DarkTextHex      domain.ColorHex = "#111827"
)

func GenerateThumbnailJPEG(imgBytes []byte, maxSide int) (jpg []byte, width int, height int, formatLabel string, ok bool) {
	if len(imgBytes) == 0 {
		return nil, 0, 0, "", false
	}
	src, format, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		return nil, 0, 0, "", false
	}

	bounds := src.Bounds()
	width = bounds.Dx()
	height = bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, 0, 0, "", false
	}

	if maxSide <= 0 {
		maxSide = DefaultThumbMaxSide
	}

	dstW, dstH := fitWithinMaxSide(width, height, maxSide)
	rgba := toPremulRGBA(src)
	if dstW != width || dstH != height {
		rgba = resampleBilinearRGBA(rgba, dstW, dstH)
	}
	opaque := flattenOverWhite(rgba)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, opaque, &jpeg.Options{Quality: thumbJPEGQuality}); err != nil {
		return nil, 0, 0, "", false
	}

	return buf.Bytes(), width, height, normalizeDecodedImageFormat(format), true
}

func ExtractAccentHex(pngBytes []byte) domain.ColorHex {
	if len(pngBytes) == 0 {
		return DefaultAccentHex
	}
	src, _, err := image.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return DefaultAccentHex
	}
	bounds := src.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return DefaultAccentHex
	}

	sampled := resampleBilinearRGBA(toPremulRGBA(src), accentSampleSize, accentSampleSize)

	type hueBucket struct {
		weight float64
		sumR   float64
		sumG   float64
		sumB   float64
	}
	var buckets [accentHueBuckets]hueBucket

	for y := 0; y < accentSampleSize; y++ {
		for x := 0; x < accentSampleSize; x++ {
			off := sampled.PixOffset(x, y)
			pr := sampled.Pix[off]
			pg := sampled.Pix[off+1]
			pb := sampled.Pix[off+2]
			a := sampled.Pix[off+3]
			if a < 128 {
				continue
			}

			r, g, b, af := unpremultiplyRGBA(pr, pg, pb, a)

			h, s, l, delta := rgbToHSL(r, g, b)
			if l > 0.90 || l < 0.12 || s < 0.20 || delta < 0.08 {
				continue
			}

			idx := int(math.Floor(h/360.0*float64(accentHueBuckets))) % accentHueBuckets
			if idx < 0 {
				idx += accentHueBuckets
			}
			weight := af * (0.3 + s) * (1.0 - math.Abs(l-0.5))
			buckets[idx].weight += weight
			buckets[idx].sumR += r * weight
			buckets[idx].sumG += g * weight
			buckets[idx].sumB += b * weight
		}
	}

	bestIdx := -1
	bestWeight := 0.0
	for i := range buckets {
		if buckets[i].weight > bestWeight {
			bestWeight = buckets[i].weight
			bestIdx = i
		}
	}
	if bestIdx < 0 || bestWeight <= 0 {
		return DefaultAccentHex
	}

	win := buckets[bestIdx]
	r8 := uint8(math.Round(clampUnitFloat(win.sumR/win.weight) * 255.0))
	g8 := uint8(math.Round(clampUnitFloat(win.sumG/win.weight) * 255.0))
	b8 := uint8(math.Round(clampUnitFloat(win.sumB/win.weight) * 255.0))
	return domain.ColorHex(fmt.Sprintf("#%02X%02X%02X", r8, g8, b8))
}

func ReadableTextColorHex(bg domain.ColorHex) domain.ColorHex {
	parsed, err := domain.ParseColorHex(string(bg))
	if err != nil {
		parsed = DefaultAccentHex
	}
	r, g, b := parseRGBHex(parsed)
	bgLum := relativeLuminance(r, g, b)
	darkR, darkG, darkB := parseRGBHex(DarkTextHex)
	darkLum := relativeLuminance(darkR, darkG, darkB)

	contrastLight := (1.0 + 0.05) / (bgLum + 0.05)
	contrastDark := (bgLum + 0.05) / (darkLum + 0.05)
	if contrastLight >= contrastDark {
		return LightTextHex
	}
	return DarkTextHex
}

func fitWithinMaxSide(width, height, maxSide int) (int, int) {
	if width <= maxSide && height <= maxSide {
		return width, height
	}
	if width >= height {
		dstW := maxSide
		dstH := max(1, int(math.Round(float64(height)*float64(maxSide)/float64(width))))
		return dstW, dstH
	}
	dstH := maxSide
	dstW := max(1, int(math.Round(float64(width)*float64(maxSide)/float64(height))))
	return dstW, dstH
}

func toPremulRGBA(src image.Image) *image.RGBA {
	bounds := src.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, a := src.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(r >> 8),
				G: uint8(g >> 8),
				B: uint8(b >> 8),
				A: uint8(a >> 8),
			})
		}
	}
	return dst
}

func resampleBilinearRGBA(src *image.RGBA, dstW, dstH int) *image.RGBA {
	srcW := src.Bounds().Dx()
	srcH := src.Bounds().Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))

	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	for dy := 0; dy < dstH; dy++ {
		sy := (float64(dy)+0.5)*scaleY - 0.5
		y0 := clampInt(int(math.Floor(sy)), 0, srcH-1)
		y1 := clampInt(y0+1, 0, srcH-1)
		fy := clampUnitFloat(sy - float64(y0))
		wy0 := 1.0 - fy
		wy1 := fy

		for dx := 0; dx < dstW; dx++ {
			sx := (float64(dx)+0.5)*scaleX - 0.5
			x0 := clampInt(int(math.Floor(sx)), 0, srcW-1)
			x1 := clampInt(x0+1, 0, srcW-1)
			fx := clampUnitFloat(sx - float64(x0))
			wx0 := 1.0 - fx
			wx1 := fx

			o00 := src.PixOffset(x0, y0)
			o10 := src.PixOffset(x1, y0)
			o01 := src.PixOffset(x0, y1)
			o11 := src.PixOffset(x1, y1)

			w00 := wx0 * wy0
			w10 := wx1 * wy0
			w01 := wx0 * wy1
			w11 := wx1 * wy1

			doff := dst.PixOffset(dx, dy)
			for c := 0; c < 4; c++ {
				v := float64(src.Pix[o00+c])*w00 +
					float64(src.Pix[o10+c])*w10 +
					float64(src.Pix[o01+c])*w01 +
					float64(src.Pix[o11+c])*w11
				dst.Pix[doff+c] = uint8(math.Round(clampFloat(v, 0, 255)))
			}
		}
	}
	return dst
}

func flattenOverWhite(src *image.RGBA) *image.RGBA {
	w := src.Bounds().Dx()
	h := src.Bounds().Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := src.PixOffset(x, y)
			a := src.Pix[off+3]
			invA := 255 - a
			doff := dst.PixOffset(x, y)
			dst.Pix[doff] = satAddUint8(src.Pix[off], invA)
			dst.Pix[doff+1] = satAddUint8(src.Pix[off+1], invA)
			dst.Pix[doff+2] = satAddUint8(src.Pix[off+2], invA)
			dst.Pix[doff+3] = 255
		}
	}
	return dst
}

func satAddUint8(a, b uint8) uint8 {
	sum := int(a) + int(b)
	if sum > 255 {
		return 255
	}
	return uint8(sum)
}

func normalizeDecodedImageFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "png":
		return "PNG"
	case "jpeg", "jpg":
		return "JPEG"
	case "gif":
		return "GIF"
	default:
		if format == "" {
			return "IMAGE"
		}
		return strings.ToUpper(format)
	}
}

func rgbToHSL(r, g, b float64) (h, s, l, delta float64) {
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	delta = maxC - minC
	l = (maxC + minC) / 2.0
	if delta == 0 {
		return 0, 0, l, 0
	}
	denom := 1.0 - math.Abs(2.0*l-1.0)
	if denom > 0 {
		s = delta / denom
	}
	switch maxC {
	case r:
		h = 60.0 * math.Mod((g-b)/delta, 6.0)
	case g:
		h = 60.0 * ((b-r)/delta + 2.0)
	default:
		h = 60.0 * ((r-g)/delta + 4.0)
	}
	if h < 0 {
		h += 360.0
	}
	return h, s, l, delta
}

func parseRGBHex(hexColor domain.ColorHex) (uint8, uint8, uint8) {
	s := string(hexColor)
	if len(s) < 7 || s[0] != '#' {
		return 0, 0, 0
	}
	r, _ := strconv.ParseUint(s[1:3], 16, 8)
	g, _ := strconv.ParseUint(s[3:5], 16, 8)
	b, _ := strconv.ParseUint(s[5:7], 16, 8)
	return uint8(r), uint8(g), uint8(b)
}

func relativeLuminance(r, g, b uint8) float64 {
	return 0.2126*linearizeSRGB(r) + 0.7152*linearizeSRGB(g) + 0.0722*linearizeSRGB(b)
}

func linearizeSRGB(v uint8) float64 {
	c := float64(v) / 255.0
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func unpremultiplyRGBA(pr, pg, pb, a uint8) (r, g, b, af float64) {
	af = float64(a) / 255.0
	if af <= 0 {
		return 0, 0, 0, 0
	}
	return clampUnitFloat((float64(pr) / 255.0) / af),
		clampUnitFloat((float64(pg) / 255.0) / af),
		clampUnitFloat((float64(pb) / 255.0) / af),
		af
}

func clampUnitFloat(v float64) float64 {
	return clampFloat(v, 0, 1)
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
