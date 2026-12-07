package storefront

import "testing"

func TestPaletteFromColorsAzulBlancoDorado(t *testing.T) {
	c, ok := PaletteFromColors([]string{"azul", "blanco", "dorado"})
	if !ok {
		t.Fatal("expected a palette for azul/blanco/dorado")
	}
	if c.Primary != "#1E3A8A" || c.Bg != "#FFFFFF" || c.Accent != "#B8860B" {
		t.Fatalf("unexpected palette: %+v", c)
	}
	if err := CheckContrast(c); err != nil {
		t.Fatal(err)
	}
	if n := Normalize(Theme{Template: PeachPop, Colors: c}); n.Colors != c {
		t.Fatalf("Normalize dropped the custom colours: %+v", n.Colors)
	}
}

func TestPaletteFromColorsAlwaysAccessible(t *testing.T) {
	for name := range namedColors {
		for _, extra := range [][]string{nil, {"blanco"}, {"negro"}, {"beige"}, {"dorado"}} {
			in := append([]string{name}, extra...)
			c, ok := PaletteFromColors(in)
			if !ok {
				if len(StrongColors(in)) == 0 && name == "blanco" || name == "beige" {
					continue // only light neutrals: nothing to build a primary from
				}
				t.Fatalf("%v: no palette", in)
			}
			if err := CheckContrast(c); err != nil {
				t.Fatalf("%v: %v (%+v)", in, err, c)
			}
		}
	}
}

func TestPaletteFromColorsNeedsAColour(t *testing.T) {
	if _, ok := PaletteFromColors(nil); ok {
		t.Fatal("no colours must not build a palette")
	}
	if _, ok := PaletteFromColors([]string{"blanco"}); ok {
		t.Fatal("white alone must not build a palette")
	}
	if c, ok := PaletteFromColors([]string{"negro", "blanco"}); !ok || c.Primary != "#111111" {
		t.Fatalf("black and white: %+v %v", c, ok)
	}
}
