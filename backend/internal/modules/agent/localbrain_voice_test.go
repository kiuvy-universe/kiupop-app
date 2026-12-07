package agent

import (
	"context"
	"testing"
)

// Real Google Speech-to-Text transcripts from the KPOP-WOW-001 demo (synthetic
// voices reading Spanish catalogs). The local brain must keep whole product
// names, read "18,500" as colones and find the business name.
func TestLocalBrainReadsVoiceTranscripts(t *testing.T) {
	cases := []struct {
		text  string
		name  string
		items map[string]int64
	}{
		{
			text:  "Hola Me llamo Ana y tengo una repostería en Heredia que se llama dulce hogar, vendo queque de naranja a 6500 colones galletas de avena a 3000 colones la docena y pan de banano a 4200.",
			items: map[string]int64{"Queque de naranja": 6500, "Pan de banano": 4200},
		},
		{
			text:  "mi negocio es flores del Valle en Cartago ramo de 12 rosas rojas, 18,500 colones arreglo de girasoles 12,000 entrego a domicilio y me escriben por WhatsApp",
			name:  "flores del Valle",
			items: map[string]int64{"Arreglo de girasoles": 12000},
		},
		{
			text:  "Vendo camisetas estampadas a 8000 colones gorras a 5500 y tazas personalizadas a 4990 tengo como 20 productos en total.",
			items: map[string]int64{"Camisetas estampadas": 8000, "Tazas personalizadas": 4990},
		},
		{
			text:  "Soy Dulce Luna, una repostería en San Ramón. Vendo queque de naranja a 6500, galletas de avena la docena a 3000 y pan de banano a 4200.",
			name:  "Dulce Luna",
			items: map[string]int64{"Queque de naranja": 6500, "Galletas de avena la docena": 3000, "Pan de banano": 4200},
		},
	}
	for _, c := range cases {
		ex, _, err := LocalBrain{}.Understand(context.Background(), TurnInput{Text: c.text})
		if err != nil {
			t.Fatal(err)
		}
		if c.name != "" && ex.BusinessName != c.name {
			t.Errorf("name = %q, want %q (%s)", ex.BusinessName, c.name, c.text)
		}
		got := map[string]int64{}
		for _, p := range ex.Products {
			got[p.Name] = p.PriceColones
		}
		for name, price := range c.items {
			if got[name] != price {
				t.Errorf("%q = %d, want %d; got %v", name, got[name], price, got)
			}
		}
	}
}

func TestPriceFillerKeepsWholeWords(t *testing.T) {
	for in, want := range map[string]string{
		"queque de naranja a ":   "queque de naranja",
		"docena a ":              "docena",
		"ramo ₡":                 "ramo",
		"caja de chocolates en ": "caja de chocolates",
		"pan: ":                  "pan",
		"Vitamina C ":            "Vitamina C ", // a capital C is part of the name
		"ramo c ":                "ramo",
	} {
		if got := priceFiller.ReplaceAllString(in, ""); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestNamesWithEnStayWhole(t *testing.T) {
	for text, want := range map[string]string{
		"Soy Café en Flor, vendo arreglos florales.":          "Café en Flor",
		"Mi negocio se llama Amor en Casa y vendo velas.":     "Amor en Casa",
		"Somos Joyería en Plata. Vendemos aretes y collares.": "Joyería en Plata",
	} {
		ex, _, err := LocalBrain{}.Understand(context.Background(), TurnInput{Text: text})
		if err != nil || ex.BusinessName != want {
			t.Errorf("%q → %q, want %q", text, ex.BusinessName, want)
		}
	}
}
