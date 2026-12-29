package shop

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Catalog is the whole of what this tool keeps: the shop's own settings and the
// list of things it sells. There is no order in here. An order is built by a
// customer in their browser and sent to the owner's WhatsApp; this tool never
// receives one, stores one, or marks one paid. What persists is the catalog,
// and only the catalog.
type Catalog struct {
	Shop     Shop      `json:"shop"`
	Products []Product `json:"products"`
}

// Shop is everything about the storefront that is not a product: its name, the
// currency its prices are in, the WhatsApp number an order is sent to, and the
// fulfilment the shop offers.
type Shop struct {
	Name         string `json:"name"`
	CurrencyCode string `json:"currencyCode"`
	// WhatsApp is the number exactly as the owner typed it. It is normalised to
	// the international form a wa.me link needs only when a link is built, so
	// what the owner sees is what they entered and the normalisation is visible
	// beside it rather than hidden in the stored value.
	WhatsApp       string `json:"whatsApp"`
	OffersPickup   bool   `json:"offersPickup"`
	OffersDelivery bool   `json:"offersDelivery"`
	DeliveryFee    Money  `json:"deliveryFee"`
	MinimumOrder   Money  `json:"minimumOrder"`
	Note           string `json:"note"` // a line shown to customers at the top
	PickupNote     string `json:"pickupNote"`
	DeliveryNote   string `json:"deliveryNote"`
}

// Product is one sellable line. Price is in the shop's currency, in minor
// units. Unit is the free-text label the owner sells by — "each", "per kg",
// "per 500g pack" — and is shown to the customer so the quantity is never
// ambiguous. Available is the owner's switch: an unavailable product stays in
// the catalog (so its price and name are remembered) but cannot be ordered and
// does not appear on the storefront.
type Product struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Price     Money  `json:"price"`
	Category  string `json:"category"`
	Note      string `json:"note"`
	Available bool   `json:"available"`
}

// New returns an empty catalog with sensible defaults: the rupee, pickup
// offered. Starting empty is deliberate — a seeded example catalog teaches the
// owner's customers to order things the shop does not sell.
func New() *Catalog {
	return &Catalog{
		Shop: Shop{
			CurrencyCode: "INR",
			OffersPickup: true,
		},
		Products: []Product{},
	}
}

var slugStrip = regexp.MustCompile(`[^a-z0-9]+`)

// slug turns a name into a stable, URL-safe id. It is only ever used to seed a
// new product's id; once set, an id never changes, so editing a product's name
// does not strand the orders a customer may already be building against it.
func slug(name string) string {
	s := slugStrip.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
	return strings.Trim(s, "-")
}

// normKey folds a name for look-alike detection: lower case, punctuation gone,
// runs of space collapsed. "A. Rao" and "a rao" fold to the same key. Used to
// warn the owner when two products would read as the same thing to a customer.
func normKey(s string) string {
	return slugStrip.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), " ")
}

// Normalise fixes up a freshly loaded or freshly built catalog so the rest of
// the code can assume it is well formed: a known currency, an id on every
// product, no nil slice.
func (c *Catalog) Normalise() {
	if c.Products == nil {
		c.Products = []Product{}
	}
	if _, ok := CurrencyFor(c.Shop.CurrencyCode); !ok {
		c.Shop.CurrencyCode = "INR"
	}
	c.Shop.CurrencyCode = strings.ToUpper(strings.TrimSpace(c.Shop.CurrencyCode))
	for i := range c.Products {
		if strings.TrimSpace(c.Products[i].ID) == "" {
			c.Products[i].ID = c.uniqueID(slug(c.Products[i].Name), i)
		}
	}
}

// Currency is the shop's currency, resolved.
func (c *Catalog) Currency() Currency {
	cur, _ := CurrencyFor(c.Shop.CurrencyCode)
	return cur
}

// uniqueID returns id if no other product (one at index skip is ignored) holds
// it, else id-2, id-3, and so on.
func (c *Catalog) uniqueID(id string, skip int) string {
	if id == "" {
		id = "item"
	}
	try := id
	for n := 2; ; n++ {
		clash := false
		for i := range c.Products {
			if i == skip {
				continue
			}
			if c.Products[i].ID == try {
				clash = true
				break
			}
		}
		if !clash {
			return try
		}
		try = fmt.Sprintf("%s-%d", id, n)
	}
}

// Find returns the product with an id and whether it was found.
func (c *Catalog) Find(id string) (Product, bool) {
	for _, p := range c.Products {
		if p.ID == id {
			return p, true
		}
	}
	return Product{}, false
}

// PutProduct adds a product or updates the one with the same id. It validates
// the fields that would otherwise mislead: a nameless product, a price of zero
// (a customer cannot be shown a free sale by accident), an unknown unit is
// fine. The saved product is returned, with its id filled in for a new one.
func (c *Catalog) PutProduct(p Product) (Product, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Unit = strings.TrimSpace(p.Unit)
	p.Category = strings.TrimSpace(p.Category)
	p.Note = strings.TrimSpace(p.Note)
	p.ID = strings.TrimSpace(p.ID)
	if p.Name == "" {
		return Product{}, fmt.Errorf("a product needs a name")
	}
	if p.Price <= 0 {
		return Product{}, fmt.Errorf("%q needs a price above zero", p.Name)
	}
	if p.Price > maxMinor {
		return Product{}, fmt.Errorf("%q has a price larger than this tool handles", p.Name)
	}

	for i := range c.Products {
		if c.Products[i].ID == p.ID && p.ID != "" {
			c.Products[i] = p
			return p, nil
		}
	}
	if p.ID == "" {
		p.ID = c.uniqueID(slug(p.Name), -1)
	} else {
		p.ID = c.uniqueID(p.ID, -1)
	}
	c.Products = append(c.Products, p)
	return p, nil
}

// RemoveProduct drops the product with an id and reports whether one went.
func (c *Catalog) RemoveProduct(id string) bool {
	for i := range c.Products {
		if c.Products[i].ID == id {
			c.Products = append(c.Products[:i], c.Products[i+1:]...)
			return true
		}
	}
	return false
}

// Available is the products a customer may order, in display order: by
// category, then by name. The storefront shows these and no others.
func (c *Catalog) Available() []Product {
	var out []Product
	for _, p := range c.Products {
		if p.Available {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// LookAlikes returns groups of product ids whose names fold to the same key —
// "Rice" and "rice ", say. The storefront shows a customer two separate
// buttons for them and quietly reports "no clash" on neither; this warns the
// owner so they can merge or rename before a customer is confused.
func (c *Catalog) LookAlikes() [][]string {
	byKey := map[string][]string{}
	order := []string{}
	for _, p := range c.Products {
		k := normKey(p.Name)
		if k == "" {
			continue
		}
		if _, seen := byKey[k]; !seen {
			order = append(order, k)
		}
		byKey[k] = append(byKey[k], p.ID)
	}
	var out [][]string
	for _, k := range order {
		if len(byKey[k]) > 1 {
			out = append(out, byKey[k])
		}
	}
	return out
}

// Categories lists the distinct non-empty categories among available products,
// in display order, so the storefront can group its buttons.
func (c *Catalog) Categories() []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range c.Available() {
		if p.Category != "" && !seen[p.Category] {
			seen[p.Category] = true
			out = append(out, p.Category)
		}
	}
	sort.Strings(out)
	return out
}
