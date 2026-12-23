package ui

import (
	"math"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

// cardTones are the colours a card takes from its source app's accent. It
// is the Go form of the panel design's oklch(from <accent> L min(c, X) h):
// the accent keeps its hue, its chroma is capped so the tone stays calm,
// and the lightness is fixed per role.
type cardTones struct {
	HeaderFill  mygoui.Color
	HeaderText  mygoui.Color
	Ring        mygoui.Color
	HoverRing   mygoui.Color
	ButtonFill  mygoui.Color
	ButtonHover mygoui.Color
	ButtonText  mygoui.Color
}

type toneRecipe struct {
	lightness float64
	maxChroma float64
}

type toneRecipes struct {
	headerFill  toneRecipe
	headerText  toneRecipe
	ring        toneRecipe
	hoverRing   toneRecipe
	buttonFill  toneRecipe
	buttonHover toneRecipe
	buttonText  toneRecipe
}

var lightToneRecipes = toneRecipes{
	headerFill:  toneRecipe{0.91, 0.06},
	headerText:  toneRecipe{0.32, 0.09},
	ring:        toneRecipe{0.64, 0.07},
	hoverRing:   toneRecipe{0.76, 0.055},
	buttonFill:  toneRecipe{0.91, 0.05},
	buttonHover: toneRecipe{0.84, 0.08},
	buttonText:  toneRecipe{0.33, 0.09},
}

var darkToneRecipes = toneRecipes{
	headerFill:  toneRecipe{0.40, 0.08},
	headerText:  toneRecipe{0.93, 0.04},
	ring:        toneRecipe{0.72, 0.06},
	hoverRing:   toneRecipe{0.56, 0.055},
	buttonFill:  toneRecipe{0.40, 0.07},
	buttonHover: toneRecipe{0.47, 0.08},
	buttonText:  toneRecipe{0.94, 0.04},
}

func cardToneSet(accent domain.ColorHex, dark bool) cardTones {
	chroma, hue := oklchOf(string(accent))
	recipes := lightToneRecipes
	if dark {
		recipes = darkToneRecipes
	}
	tone := func(r toneRecipe) mygoui.Color {
		return oklchColor(r.lightness, math.Min(chroma, r.maxChroma), hue)
	}
	return cardTones{
		HeaderFill:  tone(recipes.headerFill),
		HeaderText:  tone(recipes.headerText),
		Ring:        tone(recipes.ring),
		HoverRing:   tone(recipes.hoverRing),
		ButtonFill:  tone(recipes.buttonFill),
		ButtonHover: tone(recipes.buttonHover),
		ButtonText:  tone(recipes.buttonText),
	}
}

// oklchOf returns the chroma and hue, in radians, of an #rrggbb colour.
func oklchOf(hex string) (chroma, hue float64) {
	r, g, b, ok := parseHexRGB(hex)
	if !ok {
		return 0, 0
	}
	_, a, bb := linearToOklab(srgbToLinear(r), srgbToLinear(g), srgbToLinear(b))
	return math.Hypot(a, bb), math.Atan2(bb, a)
}

func oklchColor(lightness, chroma, hue float64) mygoui.Color {
	r, g, b := oklabToLinear(lightness, chroma*math.Cos(hue), chroma*math.Sin(hue))
	return mygoui.RGB(
		channelByte(linearToSrgb(r)),
		channelByte(linearToSrgb(g)),
		channelByte(linearToSrgb(b)),
	)
}

func parseHexRGB(hex string) (r, g, b float64, ok bool) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) < 6 {
		return 0, 0, 0, false
	}
	var v [6]uint8
	for i := 0; i < 6; i++ {
		d, valid := hexDigit(s[i])
		if !valid {
			return 0, 0, 0, false
		}
		v[i] = d
	}
	return float64(v[0]<<4|v[1]) / 255, float64(v[2]<<4|v[3]) / 255, float64(v[4]<<4|v[5]) / 255, true
}

func hexDigit(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSrgb(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

func linearToOklab(r, g, b float64) (l, a, bb float64) {
	lc := 0.4122214708*r + 0.5363325363*g + 0.0514459929*b
	mc := 0.2119034982*r + 0.6806995451*g + 0.1073969566*b
	sc := 0.0883024619*r + 0.2817188376*g + 0.6299787005*b
	lr, mr, sr := math.Cbrt(lc), math.Cbrt(mc), math.Cbrt(sc)
	return 0.2104542553*lr + 0.7936177850*mr - 0.0040720468*sr,
		1.9779984951*lr - 2.4285922050*mr + 0.4505937099*sr,
		0.0259040371*lr + 0.7827717662*mr - 0.8086757660*sr
}

func oklabToLinear(l, a, b float64) (r, g, bl float64) {
	lr := l + 0.3963377774*a + 0.2158037573*b
	mr := l - 0.1055613458*a - 0.0638541728*b
	sr := l - 0.0894841775*a - 1.2914855480*b
	lc, mc, sc := lr*lr*lr, mr*mr*mr, sr*sr*sr
	return 4.0767416621*lc - 3.3077115913*mc + 0.2309699292*sc,
		-1.2684380046*lc + 2.6097574011*mc - 0.3413193965*sc,
		-0.0041960863*lc - 0.7034186147*mc + 1.7076147010*sc
}

// channelByte clamps an out-of-gamut channel back into sRGB.
func channelByte(v float64) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 1:
		return 255
	}
	return uint8(math.Round(v * 255))
}
