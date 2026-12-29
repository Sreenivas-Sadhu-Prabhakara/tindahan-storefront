package shop

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// A quantity is held in thousandths of the product's unit — 1.5 kg is 1500,
// one tin is 1000 — so a shop that sells loose goods by weight is priced
// exactly in integer arithmetic, with no fractional-unit floating point
// anywhere. 1000 milli-units is one whole unit.
const milli = 1000

const (
	maxQtyMilli = 100_000_000 // 100,000 units, generous for any one line
)

// QuoteRequest is what a customer's browser sends to be priced: the lines they
// have put in their basket, how they want it fulfilled, and who they are. It
// carries no prices — prices come only from the current catalog, so a basket
// built against yesterday's price is re-priced at today's and the customer is
// never quoted a figure the shop has moved on from.
type QuoteRequest struct {
	Lines      []RequestLine `json:"lines"`
	Fulfilment string        `json:"fulfilment"` // "pickup" or "delivery"
	Customer   Customer      `json:"customer"`
}

// RequestLine is one basket line: a product id and a quantity in milli-units.
type RequestLine struct {
	ProductID string `json:"productId"`
	QtyMilli  int64  `json:"qtyMilli"`
}

// Customer is the little the shop needs to fulfil the order. None of it is
// stored; it travels in the WhatsApp message and nowhere else.
type Customer struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
	Note    string `json:"note"`
}

// Quote is the priced pick-list. OK is the single gate: it is true only when
// the order can actually be placed, and the WhatsApp link is filled in only
// then. A quote that is not OK carries its reasons in Problems and an empty
// link, so a basket that cannot be ordered can never be made to look as though
// it has been sent.
type Quote struct {
	Currency     Currency    `json:"currency"`
	Lines        []QuoteLine `json:"lines"`
	Subtotal     Money       `json:"subtotal"`
	DeliveryFee  Money       `json:"deliveryFee"`
	Total        Money       `json:"total"`
	Fulfilment   string      `json:"fulfilment"`
	Problems     []string    `json:"problems"`
	OK           bool        `json:"ok"`
	Message      string      `json:"message"`
	WhatsAppLink string      `json:"whatsAppLink"`
	WhatsAppTo   string      `json:"whatsAppTo"` // the normalised number, shown so it is not a mystery
	PreparedAt   string      `json:"preparedAt"`

	// display strings, so the browser never does money arithmetic of its own
	SubtotalDisplay    string `json:"subtotalDisplay"`
	DeliveryFeeDisplay string `json:"deliveryFeeDisplay"`
	TotalDisplay       string `json:"totalDisplay"`
}

// QuoteLine is one priced line of the pick-list.
type QuoteLine struct {
	ProductID        string `json:"productId"`
	Name             string `json:"name"`
	Unit             string `json:"unit"`
	QtyMilli         int64  `json:"qtyMilli"`
	QtyDisplay       string `json:"qtyDisplay"`
	UnitPrice        Money  `json:"unitPrice"`
	UnitPriceDisplay string `json:"unitPriceDisplay"`
	LineTotal        Money  `json:"lineTotal"`
	LineTotalDisplay string `json:"lineTotalDisplay"`
	Rounded          bool   `json:"rounded"` // the unit price times the quantity was not a whole number of coins
}

// qtyPattern allows an integer or up to three decimal places. A comma is not
// allowed at all in a quantity, so a decimal comma cannot slip through as a
// different number.
var qtyPattern = regexp.MustCompile(`^\d+(\.\d{1,3})?$`)

// ParseQuantity reads a typed quantity and returns it in milli-units. It
// refuses zero, a negative, a comma, and a fourth decimal place.
func ParseQuantity(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("no quantity was typed")
	}
	if strings.ContainsRune(s, ',') {
		return 0, fmt.Errorf("%q has a comma; type a quantity as a plain number like 2 or 1.5", raw)
	}
	if !qtyPattern.MatchString(s) {
		return 0, fmt.Errorf("%q is not a quantity; use a number like 2 or 1.5 (up to three decimals)", raw)
	}
	intPart, fracPart := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, fracPart = s[:dot], s[dot+1:]
	}
	for len(fracPart) < 3 {
		fracPart += "0"
	}
	var whole, frac int64
	fmt.Sscanf(intPart, "%d", &whole)
	fmt.Sscanf(fracPart, "%d", &frac)
	m := whole*milli + frac
	if m <= 0 {
		return 0, fmt.Errorf("a quantity must be above zero")
	}
	if m > maxQtyMilli {
		return 0, fmt.Errorf("%q is a larger quantity than this tool handles", raw)
	}
	return m, nil
}

// QtyDisplay renders a milli-unit quantity for reading: a whole number has no
// decimals, a fractional one shows just the places it uses.
func QtyDisplay(m int64) string {
	whole := m / milli
	frac := m % milli
	if frac == 0 {
		return fmt.Sprintf("%d", whole)
	}
	s := fmt.Sprintf("%d.%03d", whole, frac)
	return strings.TrimRight(s, "0")
}

// lineTotal multiplies a unit price by a milli-unit quantity and rounds the
// result half-up to the nearest minor unit. Half-up is the rounding a shop
// counter uses: a half-paisa rounds up, in the customer's disfavour by at most
// one coin, and the tool says on the line when it has rounded. The overflow
// guard keeps a silly-large basket from wrapping int64 into a negative total.
func lineTotal(unit Money, qtyMilli int64) (total Money, rounded bool, err error) {
	if qtyMilli <= 0 {
		return 0, false, fmt.Errorf("quantity must be above zero")
	}
	if unit != 0 && qtyMilli > (math.MaxInt64-500)/int64(unit) {
		return 0, false, fmt.Errorf("that quantity and price are too large to price")
	}
	product := int64(unit) * qtyMilli
	total = Money((product + milli/2) / milli)
	rounded = product%milli != 0
	return total, rounded, nil
}

// PriceOrder is the one place an order is priced. It reads the request against
// the current catalog, works out every line, the subtotal, the delivery fee
// and the grand total in exact integer arithmetic, and decides whether the
// order can be placed. The now argument is the moment the quote is prepared; it
// is passed in rather than read from the clock so the result is testable.
func PriceOrder(c *Catalog, req QuoteRequest, now time.Time) Quote {
	cur := c.Currency()
	q := Quote{
		Currency:   cur,
		Lines:      []QuoteLine{},
		Problems:   []string{},
		Fulfilment: strings.ToLower(strings.TrimSpace(req.Fulfilment)),
		PreparedAt: now.Format("2006-01-02 15:04"),
	}

	for _, rl := range req.Lines {
		if rl.QtyMilli <= 0 {
			continue // an empty basket line is simply not ordered
		}
		p, found := c.Find(rl.ProductID)
		if !found {
			q.Problems = append(q.Problems, "An item in your basket is no longer on the list. Remove it and check the current list.")
			continue
		}
		if !p.Available {
			q.Problems = append(q.Problems, fmt.Sprintf("%q is not available right now. Remove it to send your order.", p.Name))
			continue
		}
		lt, rounded, err := lineTotal(p.Price, rl.QtyMilli)
		if err != nil {
			q.Problems = append(q.Problems, fmt.Sprintf("%q: %s", p.Name, err.Error()))
			continue
		}
		q.Lines = append(q.Lines, QuoteLine{
			ProductID:        p.ID,
			Name:             p.Name,
			Unit:             p.Unit,
			QtyMilli:         rl.QtyMilli,
			QtyDisplay:       QtyDisplay(rl.QtyMilli),
			UnitPrice:        p.Price,
			UnitPriceDisplay: p.Price.Display(cur),
			LineTotal:        lt,
			LineTotalDisplay: lt.Display(cur),
			Rounded:          rounded,
		})
		q.Subtotal += lt
	}

	// fulfilment, validated against what the shop offers (never trust the form)
	switch q.Fulfilment {
	case "delivery":
		if !c.Shop.OffersDelivery {
			q.Problems = append(q.Problems, "This shop does not offer delivery. Choose pickup.")
		} else {
			q.DeliveryFee = c.Shop.DeliveryFee
		}
	case "pickup":
		if !c.Shop.OffersPickup {
			q.Problems = append(q.Problems, "This shop does not offer pickup. Choose delivery.")
		}
	case "":
		q.Problems = append(q.Problems, "Choose pickup or delivery.")
	default:
		q.Problems = append(q.Problems, "Choose pickup or delivery.")
	}

	q.Total = q.Subtotal + q.DeliveryFee

	// gates that stop an order looking placeable when it is not
	if len(q.Lines) == 0 {
		q.Problems = append(q.Problems, "Your basket is empty. Add something before you send an order.")
	}
	if c.Shop.MinimumOrder > 0 && len(q.Lines) > 0 && q.Subtotal < c.Shop.MinimumOrder {
		short := c.Shop.MinimumOrder - q.Subtotal
		q.Problems = append(q.Problems, fmt.Sprintf("The smallest order this shop takes is %s. Add %s more.",
			c.Shop.MinimumOrder.Display(cur), short.Display(cur)))
	}
	if strings.TrimSpace(req.Customer.Name) == "" {
		q.Problems = append(q.Problems, "Add your name so the shop knows whose order it is.")
	}
	if q.Fulfilment == "delivery" && c.Shop.OffersDelivery && strings.TrimSpace(req.Customer.Address) == "" {
		q.Problems = append(q.Problems, "Add a delivery address.")
	}

	to, phoneErr := WhatsAppNumber(c.Shop.WhatsApp, c.Shop.CurrencyCode)
	if phoneErr != nil {
		q.Problems = append(q.Problems, "This shop has not set a valid WhatsApp number yet, so the order cannot be sent. Ask the shop to fix it.")
	}

	q.SubtotalDisplay = q.Subtotal.Display(cur)
	q.DeliveryFeeDisplay = q.DeliveryFee.Display(cur)
	q.TotalDisplay = q.Total.Display(cur)

	q.OK = len(q.Problems) == 0
	q.Message = buildMessage(c, req, q)
	if q.OK {
		q.WhatsAppTo = to
		q.WhatsAppLink = "https://wa.me/" + to + "?text=" + url.QueryEscape(q.Message)
	}
	return q
}

// buildMessage writes the structured pick-list the customer sends. It is plain
// text, the same whether or not the order is placeable, so the preview the
// customer reads is exactly what the shop will receive. It never uses the words
// "paid" or "confirmed": this is a request the shop will confirm, not a
// settled sale.
func buildMessage(c *Catalog, req QuoteRequest, q Quote) string {
	cur := q.Currency
	var b strings.Builder
	name := strings.TrimSpace(c.Shop.Name)
	if name == "" {
		name = "the shop"
	}
	fmt.Fprintf(&b, "New order for %s\n", name)
	fmt.Fprintf(&b, "(prepared %s — please confirm)\n\n", q.PreparedAt)

	for i, l := range q.Lines {
		unit := ""
		if l.Unit != "" {
			unit = " " + l.Unit
		}
		fmt.Fprintf(&b, "%d. %s%s x %s = %s\n", i+1, l.Name, unit, l.QtyDisplay, l.LineTotalDisplay)
	}
	if len(q.Lines) == 0 {
		b.WriteString("(no items)\n")
	}

	fmt.Fprintf(&b, "\nItems: %s\n", q.SubtotalDisplay)
	if q.Fulfilment == "delivery" {
		fmt.Fprintf(&b, "Delivery: %s\n", q.DeliveryFeeDisplay)
	}
	fmt.Fprintf(&b, "Total: %s  (%s)\n", q.TotalDisplay, cur.Code)

	switch q.Fulfilment {
	case "delivery":
		b.WriteString("\nFulfilment: home delivery\n")
		if addr := strings.TrimSpace(req.Customer.Address); addr != "" {
			fmt.Fprintf(&b, "Address: %s\n", addr)
		}
	case "pickup":
		b.WriteString("\nFulfilment: pickup\n")
	}
	if n := strings.TrimSpace(req.Customer.Name); n != "" {
		fmt.Fprintf(&b, "Name: %s\n", n)
	}
	if p := strings.TrimSpace(req.Customer.Phone); p != "" {
		fmt.Fprintf(&b, "Phone: %s\n", p)
	}
	if note := strings.TrimSpace(req.Customer.Note); note != "" {
		fmt.Fprintf(&b, "Note: %s\n", note)
	}
	return b.String()
}
