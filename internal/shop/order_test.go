package shop

import (
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 29, 10, 30, 0, 0, time.UTC)

// a shop that can actually take an order: name, currency, number, pickup on.
func readyShop() *Catalog {
	c := New()
	c.Shop.Name = "Kumar Stores"
	c.Shop.WhatsApp = "9876543210"
	c.Shop.OffersPickup = true
	c.PutProduct(Product{ID: "rice", Name: "Basmati Rice", Unit: "per kg", Price: 12000, Available: true})
	c.PutProduct(Product{ID: "eggs", Name: "Eggs", Unit: "per tray", Price: 8500, Available: true})
	return c
}

func order(ids map[string]int64, ful, name string) QuoteRequest {
	req := QuoteRequest{Fulfilment: ful, Customer: Customer{Name: name}}
	for id, q := range ids {
		req.Lines = append(req.Lines, RequestLine{ProductID: id, QtyMilli: q})
	}
	return req
}

func TestPriceOrder_Basic(t *testing.T) {
	c := readyShop()
	// 2 kg rice (₹240.00) + 1 tray eggs (₹85.00) = ₹325.00
	q := PriceOrder(c, order(map[string]int64{"rice": 2000, "eggs": 1000}, "pickup", "Asha"), at)
	if !q.OK {
		t.Fatalf("expected OK, problems: %v", q.Problems)
	}
	if q.Subtotal != 32500 || q.Total != 32500 {
		t.Fatalf("subtotal/total = %d/%d, want 32500", q.Subtotal, q.Total)
	}
	if q.WhatsAppLink == "" || !strings.Contains(q.WhatsAppLink, "wa.me/919876543210") {
		t.Fatalf("link wrong: %q", q.WhatsAppLink)
	}
	if !strings.Contains(q.Message, "Total: ₹325.00") {
		t.Fatalf("message missing total:\n%s", q.Message)
	}
}

// Trap 7/22: fractional quantity priced in exact integers, rounded half-up, and
// the rounding is flagged.
func TestPriceOrder_RoundingHalfUp(t *testing.T) {
	c := New()
	c.Shop.Name = "X"
	c.Shop.WhatsApp = "9876543210"
	c.Shop.OffersPickup = true
	// ₹100.50 per kg, 0.333 kg -> 10050 * 333 / 1000 = 3346.65 -> 3347 (₹33.47)
	c.PutProduct(Product{ID: "loose", Name: "Loose dal", Unit: "per kg", Price: 10050, Available: true})
	q := PriceOrder(c, order(map[string]int64{"loose": 333}, "pickup", "Ravi"), at)
	if !q.OK {
		t.Fatalf("problems: %v", q.Problems)
	}
	if q.Lines[0].LineTotal != 3347 {
		t.Fatalf("line total = %d, want 3347", q.Lines[0].LineTotal)
	}
	if !q.Lines[0].Rounded {
		t.Fatalf("rounding not flagged")
	}
	// exact half rounds up: ₹0.05 * 1.5 = 0.075 -> 0.08
	c.PutProduct(Product{ID: "tiny", Name: "Chilli", Unit: "per 10g", Price: 5, Available: true})
	q = PriceOrder(c, order(map[string]int64{"tiny": 1500}, "pickup", "Ravi"), at)
	if l := lineByID(q, "tiny"); l.LineTotal != 8 {
		t.Fatalf("half rounds up: got %d, want 8", l.LineTotal)
	}
}

// Trap 11: an empty basket must never read as a valid order.
func TestPriceOrder_EmptyBlocks(t *testing.T) {
	c := readyShop()
	q := PriceOrder(c, order(map[string]int64{"rice": 0}, "pickup", "Asha"), at)
	if q.OK || q.WhatsAppLink != "" {
		t.Fatalf("empty basket must not be OK; OK=%v link=%q", q.OK, q.WhatsAppLink)
	}
	if !hasProblem(q, "empty") {
		t.Fatalf("no empty-basket problem: %v", q.Problems)
	}
}

// Trap 3/11: an item that has gone from the list, or been switched off, is
// flagged loudly and blocks the order.
func TestPriceOrder_StaleItemsFlagged(t *testing.T) {
	c := readyShop()
	// unknown id
	q := PriceOrder(c, order(map[string]int64{"ghee": 1000}, "pickup", "Asha"), at)
	if q.OK || !hasProblem(q, "no longer on the list") {
		t.Fatalf("unknown item not flagged: OK=%v %v", q.OK, q.Problems)
	}
	// present but unavailable
	c.PutProduct(Product{ID: "rice", Name: "Basmati Rice", Unit: "per kg", Price: 12000, Available: false})
	q = PriceOrder(c, order(map[string]int64{"rice": 1000}, "pickup", "Asha"), at)
	if q.OK || !hasProblem(q, "not available") {
		t.Fatalf("unavailable item not flagged: OK=%v %v", q.OK, q.Problems)
	}
}

// Trap 3/21: a basket priced before a price change re-prices to the current price.
func TestPriceOrder_RepricesToCurrent(t *testing.T) {
	c := readyShop()
	req := order(map[string]int64{"rice": 1000}, "pickup", "Asha")
	if q := PriceOrder(c, req, at); q.Subtotal != 12000 {
		t.Fatalf("before: %d", q.Subtotal)
	}
	c.PutProduct(Product{ID: "rice", Name: "Basmati Rice", Unit: "per kg", Price: 15000, Available: true})
	if q := PriceOrder(c, req, at); q.Subtotal != 15000 {
		t.Fatalf("after price change, same basket should re-price to 15000, got %d", q.Subtotal)
	}
}

// Trap: delivery fee is part of the total and shown separately, in the message too.
func TestPriceOrder_DeliveryFeeInTotalAndMessage(t *testing.T) {
	c := readyShop()
	c.Shop.OffersDelivery = true
	c.Shop.DeliveryFee = 3000 // ₹30.00
	req := order(map[string]int64{"rice": 1000}, "delivery", "Asha")
	req.Customer.Address = "12 MG Road"
	q := PriceOrder(c, req, at)
	if !q.OK {
		t.Fatalf("problems: %v", q.Problems)
	}
	if q.Total != 15000 {
		t.Fatalf("total = %d, want 15000 (120 + 30)", q.Total)
	}
	if !strings.Contains(q.Message, "Delivery: ₹30.00") || !strings.Contains(q.Message, "Total: ₹150.00") {
		t.Fatalf("message missing delivery or total:\n%s", q.Message)
	}
}

func TestPriceOrder_DeliveryNeedsAddressAndOffer(t *testing.T) {
	c := readyShop() // delivery not offered
	q := PriceOrder(c, order(map[string]int64{"rice": 1000}, "delivery", "Asha"), at)
	if q.OK || !hasProblem(q, "does not offer delivery") {
		t.Fatalf("delivery when not offered: OK=%v %v", q.OK, q.Problems)
	}
	if q.DeliveryFee != 0 {
		t.Fatalf("no delivery fee when delivery not offered, got %d", q.DeliveryFee)
	}
	c.Shop.OffersDelivery = true
	q = PriceOrder(c, order(map[string]int64{"rice": 1000}, "delivery", "Asha"), at)
	if q.OK || !hasProblem(q, "delivery address") {
		t.Fatalf("missing address not flagged: OK=%v %v", q.OK, q.Problems)
	}
}

func TestPriceOrder_BelowMinimumBlocks(t *testing.T) {
	c := readyShop()
	c.Shop.MinimumOrder = 20000                                                     // ₹200.00
	q := PriceOrder(c, order(map[string]int64{"rice": 1000}, "pickup", "Asha"), at) // ₹120
	if q.OK || !hasProblem(q, "smallest order") {
		t.Fatalf("below minimum not blocked: OK=%v %v", q.OK, q.Problems)
	}
}

// Trap 1: a bad WhatsApp number blocks sending; no link is produced.
func TestPriceOrder_BadWhatsAppBlocks(t *testing.T) {
	c := readyShop()
	c.Shop.WhatsApp = "123"
	q := PriceOrder(c, order(map[string]int64{"rice": 1000}, "pickup", "Asha"), at)
	if q.OK || q.WhatsAppLink != "" {
		t.Fatalf("bad number must block: OK=%v link=%q", q.OK, q.WhatsAppLink)
	}
}

func TestPriceOrder_NeedsName(t *testing.T) {
	c := readyShop()
	q := PriceOrder(c, order(map[string]int64{"rice": 1000}, "pickup", ""), at)
	if q.OK || !hasProblem(q, "your name") {
		t.Fatalf("missing name not flagged: OK=%v %v", q.OK, q.Problems)
	}
}

// Trap 1: the message is a request to confirm, never a settled/paid sale.
func TestPriceOrder_MessageIsARequest(t *testing.T) {
	c := readyShop()
	q := PriceOrder(c, order(map[string]int64{"rice": 1000}, "pickup", "Asha"), at)
	low := strings.ToLower(q.Message)
	for _, bad := range []string{"paid", "confirmed", "order placed"} {
		if strings.Contains(low, bad) {
			t.Fatalf("message implies a settled order (%q):\n%s", bad, q.Message)
		}
	}
	if !strings.Contains(low, "please confirm") {
		t.Fatalf("message should ask the shop to confirm:\n%s", q.Message)
	}
}

func TestParseQuantity(t *testing.T) {
	ok := map[string]int64{"2": 2000, "1.5": 1500, "0.25": 250, "1.250": 1250, "10": 10000}
	for raw, want := range ok {
		got, err := ParseQuantity(raw)
		if err != nil || got != want {
			t.Errorf("ParseQuantity(%q) = %d, %v; want %d", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "0", "-1", "1,5", "2.0001", "abc", "1."} {
		if _, err := ParseQuantity(raw); err == nil {
			t.Errorf("ParseQuantity(%q) should fail", raw)
		}
	}
}

func TestQtyDisplay(t *testing.T) {
	cases := map[int64]string{2000: "2", 1500: "1.5", 250: "0.25", 1250: "1.25"}
	for m, want := range cases {
		if got := QtyDisplay(m); got != want {
			t.Errorf("QtyDisplay(%d) = %q, want %q", m, got, want)
		}
	}
}

func lineByID(q Quote, id string) QuoteLine {
	for _, l := range q.Lines {
		if l.ProductID == id {
			return l
		}
	}
	return QuoteLine{}
}

func hasProblem(q Quote, substr string) bool {
	for _, p := range q.Problems {
		if strings.Contains(strings.ToLower(p), strings.ToLower(substr)) {
			return true
		}
	}
	return false
}
