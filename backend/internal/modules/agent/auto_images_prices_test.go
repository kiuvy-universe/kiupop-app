package agent

import (
	"strings"
	"testing"
)

// KPOP-AI-003, from the owner's «Béisbol por el World» session: a bare "10000"
// answering "¿cuánto cuesta la gorra de béisbol azul?" must price that cap.
func TestBarePriceAnswersTheAskedProduct(t *testing.T) {
	bp := NewBlueprint()
	bp.Products = []DraftProduct{{ID: "g", Name: "Gorra de béisbol azul"}, {ID: "b", Name: "Bate deportivo", PriceMinor: 3_000_000}}
	// The model names the product from Kiu's own question.
	ch := Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Gorra de béisbol azul", PriceColones: 10000}}}, "10000", FieldPrices, false, func() string { return "x" })
	if bp.Products[0].PriceMinor != 1_000_000 || ch.PricedProducts != 1 || ch.RejectedPrices != 0 {
		t.Fatalf("bare answer not applied: %+v %+v", bp.Products[0], ch)
	}
	if bp.Products[0].Name != "Gorra de béisbol azul" || len(bp.Products) != 2 {
		t.Fatalf("a bare price must never rename or add products: %+v", bp.Products)
	}
	// A bare number never changes a price the merchant already set.
	Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Bate deportivo", PriceColones: 12000}}}, "12000", FieldPrices, false, func() string { return "x" })
	if bp.Products[0].PriceMinor != 1_000_000 || bp.Products[1].PriceMinor != 3_000_000 {
		t.Fatalf("priced products must not move: %+v", bp.Products)
	}
	// Outside a price question, an ungrounded name is still refused.
	before := bp.Products[1].PriceMinor
	ch = Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Bate deportivo", PriceColones: 9000}}}, "9000", FieldWhatsApp, false, func() string { return "x" })
	if bp.Products[1].PriceMinor != before || ch.RejectedPrices != 1 {
		t.Fatalf("ungrounded name outside a price question: %+v %+v", bp.Products[1], ch)
	}
	// An unknown name with one unpriced product prices that one.
	bp2 := NewBlueprint()
	bp2.Products = []DraftProduct{{ID: "m", Name: "Medias"}}
	Apply(&bp2, Extraction{Products: []ExtractedProduct{{Name: "Calcetines", PriceColones: 5000}}}, "5000", FieldPrices, false, func() string { return "x" })
	if bp2.Products[0].PriceMinor != 500_000 || bp2.Products[0].Name != "Medias" {
		t.Fatalf("single unpriced fallback: %+v", bp2.Products)
	}
}

func TestRedundantMilIsGrounded(t *testing.T) {
	if !PriceGrounded("20000 mil colines", 20000) || !PriceGrounded("15 mil", 15000) || PriceGrounded("15 mil", 15) {
		t.Fatalf("amounts: %v %v", MentionedAmounts("20000 mil colines"), MentionedAmounts("15 mil"))
	}
}

func TestAckNeverConfirmsARefusedPrice(t *testing.T) {
	bp := NewBlueprint()
	got := Ack(bp, Changes{RejectedPrices: 1}, false, "Anotado, la gorra queda en 20000 colones.")
	if strings.Contains(got, "20000 colones") || !strings.Contains(got, "No logré anotar ese precio") {
		t.Fatalf("ack: %q", got)
	}
	if got := Ack(bp, Changes{RejectedPrices: 1, PricedProducts: 1}, false, "Listo."); got != "Listo." {
		t.Fatalf("partial success keeps the reply: %q", got)
	}
}

func TestColourEmphasisKeepsTheOthers(t *testing.T) {
	bp := NewBlueprint()
	bp.Branding.Colors = []string{"azul", "blanco", "dorado"}
	var ch Changes
	updateBranding(&bp, Extraction{Colors: []string{"azul"}}, "el azul debe predominar", &ch)
	if strings.Join(bp.Branding.Colors, ",") != "azul,blanco,dorado" {
		t.Fatalf("emphasis dropped colours: %v", bp.Branding.Colors)
	}
	updateBranding(&bp, Extraction{Colors: []string{"dorado"}}, "que resalte más el dorado", &ch)
	if strings.Join(bp.Branding.Colors, ",") != "dorado,azul,blanco" {
		t.Fatalf("emphasis must lead with dorado: %v", bp.Branding.Colors)
	}
	// A plain change still replaces.
	updateBranding(&bp, Extraction{Colors: []string{"rojo", "negro"}}, "mejor rojo y negro", &ch)
	if strings.Join(bp.Branding.Colors, ",") != "rojo,negro" {
		t.Fatalf("replace: %v", bp.Branding.Colors)
	}
}

func TestMerchantCanDeclineGeneratedPhotos(t *testing.T) {
	for _, s := range []string{"no inventes fotos", "No me generes imágenes, porfa", "yo te paso mis fotos", "te mando las fotos ahorita", "sin imágenes inventadas"} {
		bp := NewBlueprint()
		ch := Apply(&bp, Extraction{GenerateImages: true}, s, "", false, func() string { return "x" })
		if !bp.NoGeneratedImages || bp.GenerateImages || ch.Images {
			t.Fatalf("%q must turn generated photos off: %+v", s, bp)
		}
		// Asking again turns them back on.
		Apply(&bp, Extraction{GenerateImages: true}, "mejor inventá las imágenes", "", false, func() string { return "x" })
		if bp.NoGeneratedImages || !bp.GenerateImages {
			t.Fatalf("explicit request after %q ignored", s)
		}
	}
	for _, s := range []string{"no tengo fotos", "vendo gorras", "no sé qué fotos usar"} {
		bp := NewBlueprint()
		Apply(&bp, Extraction{}, s, "", false, func() string { return "x" })
		if bp.NoGeneratedImages {
			t.Fatalf("%q is not a refusal", s)
		}
	}
}

func TestReadyChipsRespectMerchantColours(t *testing.T) {
	bp := NewBlueprint()
	bp.Branding.Colors = []string{"azul", "blanco", "dorado"}
	if r := readyReplies(bp); len(r) != 1 || r[0].Value != "__publish__" {
		t.Fatalf("no template chips over the merchant's colours: %+v", r)
	}
	if r := readyReplies(NewBlueprint()); len(r) < 2 {
		t.Fatalf("without colours, templates are offered: %+v", r)
	}
}

func TestOneMissingPriceReadsNaturally(t *testing.T) {
	bp := NewBlueprint()
	bp.Products = []DraftProduct{{ID: "g", Name: "Gorra de béisbol azul"}, {ID: "b", Name: "Bate", PriceMinor: 3_000_000}}
	q := localQuestion(bp, FieldPrices, 0)
	if !strings.HasPrefix(q.Text, "Me falta el precio de") || strings.Contains(q.Text, "cada uno") {
		t.Fatalf("question: %q", q.Text)
	}
	bp.Products = append(bp.Products, DraftProduct{ID: "o", Name: "Bola de béisbol"})
	if q := localQuestion(bp, FieldPrices, 0); !strings.Contains(q.Text, "cada uno") {
		t.Fatalf("plural: %q", q.Text)
	}
}

// Review F1: with several unpriced products, a bare price only lands on the one
// Kiu asked about, whatever name the model returns.
func TestBarePriceFollowsTheQuestionNotTheModel(t *testing.T) {
	mk := func(q string) Blueprint {
		bp := NewBlueprint()
		bp.Products = []DraftProduct{{ID: "g", Name: "Gorra"}, {ID: "c", Name: "Camisa"}, {ID: "m", Name: "Bola de béisbol"}}
		bp.Pending = &Question{Field: FieldPrices, Text: q}
		return bp
	}
	bp := mk("¿Cuánto cuesta la gorra?")
	Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Camisa", PriceColones: 10000}}}, "10000", FieldPrices, false, func() string { return "x" })
	if bp.Products[0].PriceMinor != 1_000_000 || bp.Products[1].PriceMinor != 0 {
		t.Fatalf("price must go to the asked gorra: %+v", bp.Products)
	}
	bp = mk("Me faltan los precios de gorra y camisa. ¿Cuánto cuesta cada uno?")
	Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Camisa", PriceColones: 10000}}}, "10000", FieldPrices, false, func() string { return "x" })
	if bp.Products[1].PriceMinor != 1_000_000 || bp.Products[0].PriceMinor != 0 {
		t.Fatalf("model may pick among the asked products: %+v", bp.Products)
	}
	bp = mk("Me faltan los precios de gorra y camisa. ¿Cuánto cuesta cada uno?")
	ch := Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Bola de béisbol", PriceColones: 10000}}}, "10000", FieldPrices, false, func() string { return "x" })
	if bp.Products[2].PriceMinor != 0 || ch.RejectedPrices != 1 {
		t.Fatalf("a product nobody asked about must not get the price: %+v %+v", bp.Products, ch)
	}
	bp = mk("¿Cuánto cuesta la gorra?")
	Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Gorra", PriceColones: 10000}}}, "10000 o 12000", FieldPrices, false, func() string { return "x" })
	if bp.Products[0].PriceMinor != 0 {
		t.Fatalf("two amounts are ambiguous: %+v", bp.Products)
	}
	bp = mk("¿Cuánto cuesta la gorra?")
	Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Gorra", PriceColones: 20000}}}, "20000 mil colones", FieldPrices, false, func() string { return "x" })
	if bp.Products[0].PriceMinor != 2_000_000 {
		t.Fatalf("redundant mil is one amount: %+v", bp.Products)
	}
}

// Review F2: a price the model invented (no number written) is not reported as
// "no logré anotar ese precio".
func TestInventedPriceIsNotReportedAsTheMerchants(t *testing.T) {
	bp := NewBlueprint()
	ch := Apply(&bp, Extraction{Products: []ExtractedProduct{{Name: "Gorras", PriceColones: 15000}}}, "vendo gorras, mi color es azul", "", false, func() string { return "x" })
	if ch.RejectedPrices != 0 || bp.Products[0].PriceMinor != 0 {
		t.Fatalf("invented price: %+v %+v", ch, bp.Products)
	}
}

func TestEmphasisDoesNotHijackANewSet(t *testing.T) {
	bp := NewBlueprint()
	bp.Branding.Colors = []string{"azul", "verde"}
	var ch Changes
	updateBranding(&bp, Extraction{Colors: []string{"rojo", "blanco"}}, "cambiá los colores: el principal rojo y secundario blanco", &ch)
	if strings.Join(bp.Branding.Colors, ",") != "rojo,blanco" {
		t.Fatalf("a new set replaces: %v", bp.Branding.Colors)
	}
	updateBranding(&bp, Extraction{Styles: []string{"elegante"}}, "algo elegante que resalte", &ch)
	if strings.Join(bp.Branding.Styles, ",") != "elegante" {
		t.Fatalf("styles never reorder: %v", bp.Branding.Styles)
	}
}

func TestOptOutPhrases(t *testing.T) {
	for _, s := range []string{"no quiero que inventes fotos", "no quiero fotos inventadas", "no necesito que generes fotos", "sin fotos inventadas", "sin fotos de IA", "no uses IA para las fotos", "te voy a pasar las fotos", "voy a mandarte mis fotos"} {
		if !noImagesRe.MatchString(s) {
			t.Errorf("opt-out missed: %q", s)
		}
	}
	for _, s := range []string{"repaso las fotos", "reenvío las fotos", "no creo que las fotos hagan falta", "no tengo fotos", "inventá las imágenes"} {
		if noImagesRe.MatchString(s) {
			t.Errorf("false opt-out: %q", s)
		}
	}
}
