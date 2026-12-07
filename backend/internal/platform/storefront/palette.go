package storefront

import (
	"fmt"
	"math"
	"strconv"
)

// namedColors maps the merchant's colour words (normalised, see agent.validColors)
// to a brand-friendly base hex. Neutrals (blanco, negro, gris, beige, plateado)
// shape the background and text; the others become primary and accent.
var namedColors = map[string]string{
	"azul":     "#1E3A8A",
	"celeste":  "#0284C7",
	"turquesa": "#0F766E",
	"verde":    "#15803D",
	"rojo":     "#B91C1C",
	"vino":     "#7F1D1D",
	"rosado":   "#C2185B",
	"lila":     "#7E22CE",
	"morado":   "#6B21A8",
	"naranja":  "#C2410C",
	"durazno":  "#E07A5F",
	"amarillo": "#CA8A04",
	"dorado":   "#B8860B",
	"cafe":     "#7C4A21",
	"negro":    "#111111",
	"gris":     "#4B5563",
	"plateado": "#9CA3AF",
	"beige":    "#E8DCC4",
	"blanco":   "#FFFFFF",
}

var neutralColors = map[string]bool{"blanco": true, "negro": true, "gris": true, "plateado": true, "beige": true}

// StrongColors returns the non-neutral colours, in the merchant's order.
func StrongColors(names []string) []string {
	var out []string
	for _, n := range names {
		if _, ok := namedColors[n]; ok && !neutralColors[n] {
			out = append(out, n)
		}
	}
	return out
}

// PaletteFromColors builds an accessible colour set from the merchant's colour
// words ("azul, blanco y dorado"): the first strong colour is the primary, the
// second the accent; "negro" alone gives a black primary. The result always
// passes CheckContrast, or ok is false.
func PaletteFromColors(names []string) (Colors, bool) {
	strong := StrongColors(names)
	has := func(n string) bool {
		for _, x := range names {
			if x == n {
				return true
			}
		}
		return false
	}
	var primary, accent string
	switch {
	case len(strong) > 0:
		primary = namedColors[strong[0]]
		accent = primary
		if len(strong) > 1 {
			accent = namedColors[strong[1]]
		}
	case has("negro"):
		primary, accent = namedColors["negro"], namedColors["gris"]
	case has("gris") || has("plateado"):
		primary, accent = namedColors["gris"], namedColors["plateado"]
	default:
		return Colors{}, false
	}
	// White text on the primary needs 4.5:1; darken until it passes.
	primary = darkenUntil(primary, "#FFFFFF", 4.5)
	bg := mix(primary, "#FFFFFF", 0.96)
	if has("blanco") {
		bg = "#FFFFFF"
	} else if has("beige") {
		bg = mix(namedColors["beige"], "#FFFFFF", 0.6)
	}
	text := mix(primary, "#000000", 0.85)
	c := Colors{
		Primary:   primary,
		OnPrimary: "#FFFFFF",
		Secondary: mix(accent, "#FFFFFF", 0.82),
		Bg:        bg,
		Surface:   "#FFFFFF",
		Text:      text,
		Muted:     darkenUntil(mix(primary, "#6B7280", 0.7), "#FFFFFF", 4.6),
		Accent:    accent,
	}
	if CheckContrast(c) != nil {
		return Colors{}, false
	}
	return c, true
}

// darkenUntil mixes hex towards black until fg has at least min contrast on it.
func darkenUntil(hex, fg string, min float64) string {
	for i := 0; i < 20 && ContrastRatio(hex, fg) < min; i++ {
		hex = mix(hex, "#000000", 0.1)
	}
	return hex
}

// mix blends two colours per channel: w = 0 returns a, w = 1 returns b.
func mix(a, b string, w float64) string {
	ar, ag, ab := rgb(a)
	br, bg, bb := rgb(b)
	f := func(x, y float64) int { return int(math.Round(x*(1-w) + y*w)) }
	return fmt.Sprintf("#%02X%02X%02X", f(ar, br), f(ag, bg), f(ab, bb))
}

func rgb(hex string) (float64, float64, float64) {
	if !hexRe.MatchString(hex) {
		return 0, 0, 0
	}
	p := func(i int) float64 {
		v, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
		return float64(v)
	}
	return p(1), p(3), p(5)
}
