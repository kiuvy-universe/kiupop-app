package agent

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kiuvy-universe/kiupop-app/backend/internal/platform/storefront"
)

// ToolResult is one audited tool execution (stored in agent_actions).
type ToolResult struct {
	Tool    string         `json:"tool"`
	Outcome string         `json:"outcome"` // ok | rejected | noop
	Summary map[string]any `json:"summary"`
}

// Changes says which parts of the blueprint a turn touched, so only those are rebuilt.
type Changes struct {
	Profile, Contact, Delivery, Branding, Payment, Template, Images bool
	NewProducts                                                     []string // product ids needing copy
	DropImageKeys                                                   []string // generated photos no longer used
	PricedProducts                                                  int
	RejectedPrices                                                  int  // prices the merchant wrote that Kiu could not use
	PhotoTurn                                                       bool // a photo upload: more may follow, don't draw yet
	Results                                                         []ToolResult
}

// Any reports whether anything changed.
func (c Changes) Any() bool {
	return c.Profile || c.Contact || c.Delivery || c.Branding || c.Payment || c.Template || len(c.NewProducts) > 0 || c.PricedProducts > 0
}

var validCategories = []string{"flores", "reposteria", "comida", "ropa", "belleza", "artesania", "mascotas", "plantas", "tecnologia", "servicios", "otro"}
var validStyles = []string{"elegante", "romantico", "moderno", "minimalista", "divertido", "natural", "fresco", "juvenil", "rustico", "lujoso", "colorido", "delicado", "deportivo", "urbano", "clasico", "profesional", "vintage"}
var validColors = []string{"azul", "celeste", "turquesa", "verde", "rojo", "vino", "rosado", "lila", "morado", "naranja", "durazno", "amarillo", "dorado", "cafe", "blanco", "negro", "gris", "plateado", "beige", "pastel"}

// trailingPriceRe strips a price glued to a name ("queque de zanahoria a 9500").
// Only after "a/por/en/=/:" or "₡", so "Aceite 500" keeps its size.
var trailingPriceRe = regexp.MustCompile(`(?i)(\s+(a|en|por)\s+₡?|\s*[=:]\s*₡?|\s*₡)\s*\d+(?:[.,\s]\d{3})*\s*(mil|k|colones)?\s*$`)

// additiveRe: "también en rojo" adds to the current colours instead of replacing them.
// emphasisRe: the merchant puts one colour first without dropping the others
// ("el azul debe predominar", "más azul", "que resalte el dorado").
var emphasisRe = regexp.MustCompile(`(?i)(predomin|protagonis|principal|dominant|resalt|destaqu|\bm[aá]s\s+(azul|celeste|turquesa|verde|rojo|vino|rosad|lila|morad|naranja|durazno|amarill|dorad|caf[eé]|blanc|negr|gris|platead|beige))`)

var additiveRe = regexp.MustCompile(`(?i)\b(tambi[eé]n|adem[aá]s|agreg|sum[aá])`)

// claimRe flags commercial claims the agent must never invent in copy.
var claimRe = regexp.MustCompile(`(?i)(₡|\$|€|\bcolones?\b|\bprecio|\bdescuento|\boferta|\bpromo|\bgratis\b|\d+\s*%|\bgarant[ií]a|\bcertificad|\b100\s*%|\bel mejor\b|\bla mejor\b|\bn[uú]mero uno\b)`)
var urlRe = regexp.MustCompile(`(?i)(https?://|www\.|\.com\b)`)

// Apply runs the typed tools over a proposal. text is the merchant's message;
// every factual value must be grounded in it. newID mints product ids.
func Apply(bp *Blueprint, ex Extraction, text string, pending string, testCheckout bool, newID func() string) Changes {
	var ch Changes
	ch.Results = append(ch.Results, updateBusinessProfile(bp, ex, text, pending, &ch))
	ch.Results = append(ch.Results, upsertDraftProducts(bp, ex.Products, text, pending, newID, &ch))
	ch.Results = append(ch.Results, updateContact(bp, ex, text, &ch))
	ch.Results = append(ch.Results, updateDelivery(bp, ex, text, pending, &ch))
	ch.Results = append(ch.Results, updateBranding(bp, ex, text, &ch))
	ch.Results = append(ch.Results, preparePaymentConfiguration(bp, ex.PaymentMethods, testCheckout, &ch))
	if noImagesRe.MatchString(text) {
		if !bp.NoGeneratedImages {
			bp.NoGeneratedImages, bp.GenerateImages = true, false
			ch.Results = append(ch.Results, ToolResult{Tool: "decline_product_images", Outcome: "ok", Summary: map[string]any{}})
		}
	} else if ex.GenerateImages && imageRequestRe.MatchString(text) && (!bp.GenerateImages || bp.NoGeneratedImages) {
		bp.GenerateImages, bp.NoGeneratedImages = true, false
		ch.Images = true
		ch.Results = append(ch.Results, ToolResult{Tool: "request_product_images", Outcome: "ok", Summary: map[string]any{"products": len(bp.Products)}})
	}
	if ex.SkipPending && pending != "" && !Essential(pending) {
		bp.Skipped = addUnique(bp.Skipped, pending)
	}
	return ch
}

// update_business_profile
func updateBusinessProfile(bp *Blueprint, ex Extraction, text, pending string, ch *Changes) ToolResult {
	r := ToolResult{Tool: "update_business_profile", Outcome: "noop", Summary: map[string]any{}}
	if name := strings.Join(strings.Fields(ex.BusinessName), " "); name != "" {
		n := utf8.RuneCountInString(name)
		switch {
		case n < 2 || n > 80 || urlRe.MatchString(name):
			r.Outcome, r.Summary["name"] = "rejected", "invalid"
		case !TextGrounded(text, name) && pending != FieldName:
			r.Outcome, r.Summary["name"] = "rejected", "not_in_message"
		case name != bp.Business.Name:
			bp.Business.Name = name
			r.Outcome, r.Summary["name"] = "ok", "set"
			ch.Profile = true
		}
	}
	if c := strings.ToLower(strings.TrimSpace(ex.Category)); c != "" && c != bp.Business.Category {
		if slices.Contains(validCategories, c) {
			bp.Business.Category = c
			r.Summary["category"] = c
			r.Outcome = "ok"
			ch.Profile = true
		}
	}
	if t := cleanCopy(ex.Tagline, 80); t != "" && t != bp.Business.Tagline {
		bp.Business.Tagline = t
		r.Outcome, r.Summary["tagline"] = "ok", "set"
		ch.Profile = true
	}
	if d := cleanCopy(ex.Description, 240); d != "" && d != bp.Business.Description {
		bp.Business.Description = d
		r.Outcome, r.Summary["description"] = "ok", "set"
		ch.Profile = true
	}
	return r
}

// cleanCopy strips commercial claims and URLs from model-written copy.
func cleanCopy(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return ""
	}
	var kept []string
	for _, sentence := range splitSentences(s) {
		if strings.TrimSpace(sentence) != "" && !claimRe.MatchString(sentence) && !urlRe.MatchString(sentence) {
			kept = append(kept, strings.TrimSpace(sentence))
		}
	}
	return truncate(strings.Join(kept, " "), max)
}

func splitSentences(text string) []string {
	var out []string
	r := []rune(text)
	start := 0
	for i, c := range r {
		if strings.ContainsRune(".!?", c) && (i+1 == len(r) || r[i+1] == ' ') {
			out = append(out, string(r[start:i+1]))
			start = i + 1
		}
	}
	if start < len(r) {
		out = append(out, string(r[start:]))
	}
	return out
}

// upsert_draft_products
func upsertDraftProducts(bp *Blueprint, in []ExtractedProduct, text, pending string, newID func() string, ch *Changes) ToolResult {
	r := ToolResult{Tool: "upsert_draft_products", Outcome: "noop", Summary: map[string]any{}}
	added, priced, rejected, badPrice := 0, 0, 0, 0
	for _, p := range in {
		name := strings.TrimSpace(trailingPriceRe.ReplaceAllString(strings.Join(strings.Fields(p.Name), " "), ""))
		price := int64(0)
		if p.PriceColones > 0 {
			if p.PriceColones >= 100 && PriceGrounded(text, p.PriceColones) && p.PriceColones <= 100_000_000 {
				price = p.PriceColones * 100 // minor units (céntimos)
			} else {
				rejected++ // never accept a price the merchant did not write
				badPrice++
			}
		}
		if name == "" {
			// "15 mil" as the answer to "¿cuánto cuesta X?" with exactly one unpriced product.
			if price > 0 {
				if idx := singleUnpriced(bp); idx >= 0 && pending == FieldPrices {
					bp.Products[idx].PriceMinor = price
					priced++
				} else {
					badPrice++
				}
			}
			continue
		}
		// "10000" answering "¿cuánto cuesta la gorra azul?": the name comes from
		// Kiu's question, not the merchant's text, so it is grounded by the
		// blueprint. Only a price may change this way, never the name.
		if price > 0 && pending == FieldPrices && !AnyWordGrounded(text, name) && !TextGrounded(text, name) {
			if idx := askedProduct(bp, name, text); idx >= 0 {
				bp.Products[idx].PriceMinor = price
				priced++
			} else {
				rejected++
				badPrice++
			}
			continue
		}
		n := utf8.RuneCountInString(name)
		if isCommandReply(name) {
			rejected++ // "Ya sé lo que quiero" is a button, not a product
			continue
		}
		if n < 2 || n > 60 || urlRe.MatchString(name) || claimRe.MatchString(stripCurrency(name)) {
			rejected++
			continue
		}
		if !AnyWordGrounded(text, name) && !TextGrounded(text, name) {
			rejected++
			if price > 0 {
				badPrice++
			}
			continue
		}
		idx := findProduct(bp, name)
		if idx >= 0 && price > 0 && bp.Products[idx].PriceMinor > 0 && bp.Products[idx].PriceMinor != price && addsDetail(bp.Products[idx].Name, name) {
			idx = -1 // "Gorra" ₡10.000 and "Gorra azul" ₡15.000 are two products, not one
		}
		if idx >= 0 {
			pp := &bp.Products[idx]
			if price > 0 && pp.PriceMinor != price {
				// A specific priced product refines a generic one ("Arreglos" -> "Arreglo de girasoles").
				if pp.PriceMinor == 0 && fold(pp.Name) != fold(name) && len(strings.Fields(name)) > len(strings.Fields(pp.Name)) {
					pp.Name = name
					pp.CopyStatus = "pending"
					ch.NewProducts = append(ch.NewProducts, pp.ID)
					resetGeneratedImage(pp, ch) // a photo drawn for "Arreglos" doesn't fit "Arreglo de girasoles"
				}
				pp.PriceMinor = price
				priced++
			}
			continue
		}
		if len(bp.Products) >= MaxProducts {
			rejected++
			continue
		}
		id := newID()
		bp.Products = append(bp.Products, DraftProduct{ID: id, Name: capFirst(name), PriceMinor: price, CopyStatus: "pending"})
		ch.NewProducts = append(ch.NewProducts, id)
		added++
		if price > 0 {
			priced++
		}
	}
	if added+priced > 0 {
		dropCategoryMentions(bp)
	}
	markFeatured(bp)
	ch.PricedProducts += priced
	if len(MentionedAmounts(text)) > 0 {
		ch.RejectedPrices += badPrice // only a number the merchant wrote deserves "no logré anotar ese precio"
	}
	if added+priced > 0 {
		r.Outcome = "ok"
	} else if rejected > 0 {
		r.Outcome = "rejected"
	}
	r.Summary["added"], r.Summary["priced"], r.Summary["rejected"] = added, priced, rejected
	return r
}

// addsDetail reports whether one name is the other plus a distinguishing word
// ("Gorra" → "Gorra azul"), not a re-spelling ("queque de zanahoria" →
// "queque zanahoria"), which is a price correction of the same product.
func addsDetail(a, b string) bool {
	words := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields(fold(s)) {
			if len([]rune(w)) >= 3 {
				m[stem(w)] = true
			}
		}
		return m
	}
	wa, wb := words(a), words(b)
	subset := func(x, y map[string]bool) bool {
		for w := range x {
			if !y[w] {
				return false
			}
		}
		return true
	}
	return len(wa) != len(wb) && (subset(wa, wb) || subset(wb, wa))
}

// resetGeneratedImage drops a generated (or pending) photo when the product
// changes identity, so enqueueImages draws the right one. The merchant's own
// photos are never touched.
func resetGeneratedImage(p *DraftProduct, ch *Changes) {
	if p.ImageGenerated {
		ch.DropImageKeys = append(ch.DropImageKeys, p.ImageKey)
		p.ImageKey, p.ImageGenerated, p.ImageStatus = "", false, ""
	} else if p.ImageStatus == "pending" || p.ImageStatus == "failed" {
		p.ImageStatus = ""
	}
}

// dropCategoryMentions removes an unpriced plural mention ("Gorras de béisbol")
// once concrete priced products of that kind exist ("Gorra azul" ₡10.000): it
// was the category, not a product, and asking its price confuses the merchant.
func dropCategoryMentions(bp *Blueprint) {
	head := func(name string) string {
		if f := strings.Fields(fold(name)); len(f) > 0 {
			return f[0]
		}
		return ""
	}
	isCategory := func(p DraftProduct) bool {
		h := head(p.Name)
		if p.PriceMinor > 0 || p.ImageKey != "" || p.CopyStatus == "user" || len([]rune(h)) <= 3 || !strings.HasSuffix(h, "s") {
			return false
		}
		for _, q := range bp.Products {
			if qh := head(q.Name); q.ID != p.ID && q.PriceMinor > 0 && qh != h && stem(qh) == stem(h) {
				return true
			}
		}
		return false
	}
	kept := make([]DraftProduct, 0, len(bp.Products))
	for _, p := range bp.Products {
		if !isCategory(p) {
			kept = append(kept, p)
		}
	}
	bp.Products = kept
}

func stripCurrency(s string) string { return strings.NewReplacer("₡", "", "$", "").Replace(s) }

// askedProduct resolves a bare price ("10000") to the unpriced product Kiu's
// pending question named. The model's product name only picks among those;
// an already-priced product is never changed this way, and a message with
// several amounts is ambiguous.
func askedProduct(bp *Blueprint, name, text string) int {
	if distinctAmounts(text) != 1 {
		return -1
	}
	var asked []int
	if bp.Pending != nil && bp.Pending.Field == FieldPrices {
		q := fold(bp.Pending.Text)
		for i, p := range bp.Products {
			if p.PriceMinor == 0 && strings.Contains(q, fold(p.Name)) {
				asked = append(asked, i)
			}
		}
	}
	if idx := findProduct(bp, name); idx >= 0 && slices.Contains(asked, idx) {
		return idx
	}
	if len(asked) == 1 {
		return asked[0]
	}
	if len(asked) == 0 {
		return singleUnpriced(bp)
	}
	return -1 // "Me faltan los precios de A y B" + "10000": which one?
}

func distinctAmounts(text string) int {
	seen := map[int64]bool{}
	for _, v := range MentionedAmounts(text) {
		seen[v] = true
	}
	n := len(seen)
	if n == 2 {
		// "20000 mil" yields 20000 and 20.000.000: one amount, written twice.
		vs := make([]int64, 0, 2)
		for v := range seen {
			vs = append(vs, v)
		}
		if vs[0]*1000 == vs[1] || vs[1]*1000 == vs[0] {
			return 1
		}
	}
	return n
}

func singleUnpriced(bp *Blueprint) int {
	idx := -1
	for i, p := range bp.Products {
		if p.PriceMinor == 0 {
			if idx >= 0 {
				return -1
			}
			idx = i
		}
	}
	return idx
}

func findProduct(bp *Blueprint, name string) int {
	for i, p := range bp.Products {
		if fold(p.Name) == fold(name) {
			return i
		}
	}
	for i, p := range bp.Products {
		if sameProduct(p.Name, name) {
			return i
		}
	}
	return -1
}

// markFeatured highlights up to three priced products (first mentioned first).
func markFeatured(bp *Blueprint) {
	n := 0
	for i := range bp.Products {
		bp.Products[i].Featured = bp.Products[i].PriceMinor > 0 && n < 3
		if bp.Products[i].Featured {
			n++
		}
	}
}

// update_contact_channels
func updateContact(bp *Blueprint, ex Extraction, text string, ch *Changes) ToolResult {
	r := ToolResult{Tool: "update_contact_channels", Outcome: "noop", Summary: map[string]any{}}
	if ex.WhatsApp != "" {
		phone, ok := NormalizeWhatsApp(ex.WhatsApp)
		switch {
		case !ok:
			r.Outcome, r.Summary["whatsapp"] = "rejected", "invalid"
		case !PhoneGrounded(text, phone):
			r.Outcome, r.Summary["whatsapp"] = "rejected", "not_in_message"
		case phone != bp.Contact.WhatsApp:
			bp.Contact.WhatsApp = phone
			r.Outcome, r.Summary["whatsapp"] = "ok", "set"
			ch.Contact = true
		}
	}
	if ig := strings.TrimPrefix(strings.TrimSpace(ex.Instagram), "@"); ig != "" && regexp.MustCompile(`^[A-Za-z0-9._]{2,30}$`).MatchString(ig) && strings.Contains(fold(text), fold(ig)) {
		if ig != bp.Contact.Instagram {
			bp.Contact.Instagram = ig
			r.Outcome, r.Summary["instagram"] = "ok", "set"
			ch.Contact = true
		}
	}
	return r
}

// update_delivery_options
func updateDelivery(bp *Blueprint, ex Extraction, text, pending string, ch *Changes) ToolResult {
	r := ToolResult{Tool: "update_delivery_options", Outcome: "noop", Summary: map[string]any{}}
	var modes []string
	for _, m := range ex.DeliveryModes {
		if (m == "delivery" || m == "pickup") && !slices.Contains(modes, m) {
			modes = append(modes, m)
		}
	}
	if len(modes) > 0 {
		sortStrings(modes)
		if !slices.Equal(modes, bp.Delivery.Modes) {
			bp.Delivery.Modes = modes
			r.Outcome, r.Summary["modes"] = "ok", modes
			ch.Delivery = true
		}
	}
	var zones []string
	for _, z := range ex.Zones {
		z = strings.Join(strings.Fields(z), " ")
		if z != "" && utf8.RuneCountInString(z) <= 40 && TextGrounded(text, z) && len(zones) < MaxZones {
			zones = append(zones, z)
		}
	}
	if len(zones) > 0 {
		for _, z := range zones {
			bp.Delivery.Zones = addUnique(bp.Delivery.Zones, z)
		}
		if len(bp.Delivery.Zones) > MaxZones {
			bp.Delivery.Zones = bp.Delivery.Zones[:MaxZones]
		}
		bp.Business.Zones = bp.Delivery.Zones
		r.Outcome, r.Summary["zones"] = "ok", len(bp.Delivery.Zones)
		ch.Delivery = true
	}
	return r
}

// update_branding_preferences. The merchant's latest words win: colours or
// styles stated now replace the previous ones ("mejor azul y blanco"), unless
// the message adds to them ("también rojo"). Colours stated after a template
// was picked by hand take over again, so "cambiá los colores" always works.
func updateBranding(bp *Blueprint, ex Extraction, text string, ch *Changes) ToolResult {
	r := ToolResult{Tool: "update_branding_preferences", Outcome: "noop", Summary: map[string]any{}}
	additive := additiveRe.MatchString(text)
	emphasis := emphasisRe.MatchString(text)
	merge := func(cur, in, valid []string, emphasis bool) []string {
		if emphasis {
			// "que predomine el azul" reorders, but only colours already chosen;
			// "el principal rojo y secundario blanco" is a new set and replaces.
			for _, v := range in {
				if !slices.Contains(cur, fold(strings.TrimSpace(v))) {
					emphasis = false
				}
			}
		}
		var next []string
		if additive && !emphasis {
			next = append(next, cur...)
		}
		for _, v := range in {
			if v = fold(strings.TrimSpace(v)); slices.Contains(valid, v) && !slices.Contains(next, v) {
				next = append(next, v)
			}
		}
		if emphasis && len(next) > 0 {
			// "que predomine el azul": that colour leads, the rest stay.
			for _, v := range cur {
				if !slices.Contains(next, v) {
					next = append(next, v)
				}
			}
		}
		return next
	}
	if styles := merge(bp.Branding.Styles, ex.Styles, validStyles, false); len(styles) > 0 && !slices.Equal(styles, bp.Branding.Styles) {
		bp.Branding.Styles = styles
		ch.Branding = true
	}
	if colors := merge(bp.Branding.Colors, ex.Colors, validColors, emphasis); len(colors) > 0 {
		if !slices.Equal(colors, bp.Branding.Colors) {
			bp.Branding.Colors = colors
			ch.Branding = true
		}
		if bp.Template.ByUser && ex.TemplateChoice == "" {
			bp.Template.ByUser = false // the colours they just asked for drive the look again
			ch.Branding = true
		}
	}
	if storefront.ValidTemplate(ex.TemplateChoice) && (bp.Template.ID != ex.TemplateChoice || !bp.Template.ByUser) {
		bp.Template = TemplateSelection{ID: ex.TemplateChoice, Reason: "Lo elegiste vos.", ByUser: true}
		ch.Template = true
		r.Summary["template"] = ex.TemplateChoice
	}
	if ch.Branding || ch.Template {
		r.Outcome = "ok"
		r.Summary["styles"], r.Summary["colors"] = bp.Branding.Styles, bp.Branding.Colors
	}
	return r
}

// prepare_payment_configuration: only ever test mode; real payments stay off.
func preparePaymentConfiguration(bp *Blueprint, methods []string, testCheckout bool, ch *Changes) ToolResult {
	r := ToolResult{Tool: "prepare_payment_configuration", Outcome: "noop", Summary: map[string]any{}}
	want := "none"
	if testCheckout {
		want = "test"
	}
	if bp.Payment.Checkout != want {
		bp.Payment.Checkout = want
		bp.Payment.PendingActivation = true
		ch.Payment = true
	}
	bp.Payment.RealPaymentsEnabled = false
	for _, m := range methods {
		if slices.Contains([]string{"SINPE Móvil", "Efectivo", "Transferencia bancaria", "Tarjeta"}, m) && !slices.Contains(bp.Payment.MethodsToCoordinate, m) {
			bp.Payment.MethodsToCoordinate = append(bp.Payment.MethodsToCoordinate, m)
			ch.Payment = true
		}
	}
	if ch.Payment {
		r.Outcome = "ok"
		r.Summary["checkout"], r.Summary["real_payments_enabled"] = bp.Payment.Checkout, false
	}
	return r
}
