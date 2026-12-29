package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/tindahan-storefront/internal/shop"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large; a catalog of a few hundred products is well inside this.
const maxBodyBytes = 2 << 20 // 2 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. The only external address the tool ever
// produces is a wa.me link, and that is a link the customer taps in their own
// browser — the tool itself makes no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/quote", s.handleQuote)
	s.mux.HandleFunc("PUT /api/shop", s.handlePutShop)
	s.mux.HandleFunc("PUT /api/product", s.handlePutProduct)
	s.mux.HandleFunc("DELETE /api/product", s.handleDeleteProduct)
	s.mux.HandleFunc("GET /api/catalog.csv", s.handleExportCSV)
}

// ---------- state ----------

type productView struct {
	shop.Product
	PriceDisplay string `json:"priceDisplay"`
	PricePlain   string `json:"pricePlain"`
}

type stateResponse struct {
	DataFile      string          `json:"dataFile"`
	Shop          shop.Shop       `json:"shop"`
	Currency      shop.Currency   `json:"currency"`
	Currencies    []shop.Currency `json:"currencies"`
	Products      []productView   `json:"products"`
	Categories    []string        `json:"categories"`
	LookAlikes    [][]string      `json:"lookAlikes"`
	WhatsAppTo    string          `json:"whatsAppTo"`
	WhatsAppError string          `json:"whatsAppError"`
	// echoes of the shop's money fields in the plain form the inputs read back
	DeliveryFeePlain  string `json:"deliveryFeePlain"`
	MinimumOrderPlain string `json:"minimumOrderPlain"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		DataFile:   s.store.Path(),
		Currencies: shop.Currencies(),
		Products:   []productView{},
		Categories: []string{},
		LookAlikes: [][]string{},
	}
	s.store.Read(func(c *shop.Catalog) {
		cur := c.Currency()
		out.Shop = c.Shop
		out.Currency = cur
		for _, p := range c.Products {
			out.Products = append(out.Products, productView{
				Product:      p,
				PriceDisplay: p.Price.Display(cur),
				PricePlain:   p.Price.Plain(cur),
			})
		}
		out.Categories = c.Categories()
		if la := c.LookAlikes(); la != nil {
			// turn ids into names for the warning the owner reads
			for _, group := range la {
				names := make([]string, 0, len(group))
				for _, id := range group {
					if p, ok := c.Find(id); ok {
						names = append(names, p.Name)
					}
				}
				out.LookAlikes = append(out.LookAlikes, names)
			}
		}
		out.DeliveryFeePlain = c.Shop.DeliveryFee.Plain(cur)
		out.MinimumOrderPlain = c.Shop.MinimumOrder.Plain(cur)
		if to, err := shop.WhatsAppNumber(c.Shop.WhatsApp, c.Shop.CurrencyCode); err != nil {
			if strings.TrimSpace(c.Shop.WhatsApp) != "" {
				out.WhatsAppError = err.Error()
			}
		} else {
			out.WhatsAppTo = to
		}
	})
	writeJSON(w, http.StatusOK, out)
}

// ---------- quote ----------

type quoteLineIn struct {
	ProductID string `json:"productId"`
	Qty       string `json:"qty"`
}

type quoteIn struct {
	Lines      []quoteLineIn `json:"lines"`
	Fulfilment string        `json:"fulfilment"`
	Customer   shop.Customer `json:"customer"`
}

func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	var in quoteIn
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// Quantities are parsed here, in Go, so the comma and decimal rules are the
	// same ones the tests pin down and a typed "1,5" can never slip through.
	req := shop.QuoteRequest{Fulfilment: in.Fulfilment, Customer: in.Customer}
	var parseProblems []string
	for _, l := range in.Lines {
		if strings.TrimSpace(l.Qty) == "" {
			continue
		}
		m, err := shop.ParseQuantity(l.Qty)
		if err != nil {
			parseProblems = append(parseProblems, "A quantity could not be read: "+err.Error())
			continue
		}
		req.Lines = append(req.Lines, shop.RequestLine{ProductID: l.ProductID, QtyMilli: m})
	}

	var q shop.Quote
	s.store.Read(func(c *shop.Catalog) {
		q = shop.PriceOrder(c, req, time.Now())
	})
	if len(parseProblems) > 0 {
		q.Problems = append(parseProblems, q.Problems...)
		q.OK = false
		q.WhatsAppLink = ""
	}
	writeJSON(w, http.StatusOK, q)
}

// ---------- writes ----------

type shopIn struct {
	Name           string `json:"name"`
	CurrencyCode   string `json:"currencyCode"`
	WhatsApp       string `json:"whatsApp"`
	OffersPickup   bool   `json:"offersPickup"`
	OffersDelivery bool   `json:"offersDelivery"`
	DeliveryFee    string `json:"deliveryFee"`
	MinimumOrder   string `json:"minimumOrder"`
	Note           string `json:"note"`
	PickupNote     string `json:"pickupNote"`
	DeliveryNote   string `json:"deliveryNote"`
}

func (s *Server) handlePutShop(w http.ResponseWriter, r *http.Request) {
	var in shopIn
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cur, ok := shop.CurrencyFor(in.CurrencyCode)
	if !ok {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a currency this tool handles (INR or PHP)", in.CurrencyCode))
		return
	}
	fee, err := moneyOrZero(in.DeliveryFee, cur)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("delivery fee: %w", err))
		return
	}
	min, err := moneyOrZero(in.MinimumOrder, cur)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("minimum order: %w", err))
		return
	}
	if err := s.store.Write(func(c *shop.Catalog) error {
		c.Shop = shop.Shop{
			Name:           strings.TrimSpace(in.Name),
			CurrencyCode:   cur.Code,
			WhatsApp:       strings.TrimSpace(in.WhatsApp),
			OffersPickup:   in.OffersPickup,
			OffersDelivery: in.OffersDelivery,
			DeliveryFee:    fee,
			MinimumOrder:   min,
			Note:           strings.TrimSpace(in.Note),
			PickupNote:     strings.TrimSpace(in.PickupNote),
			DeliveryNote:   strings.TrimSpace(in.DeliveryNote),
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type productIn struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Price     string `json:"price"`
	Category  string `json:"category"`
	Note      string `json:"note"`
	Available bool   `json:"available"`
	// Accepted and ignored. /api/state returns each product as a productView
	// carrying these two computed display fields; the catalog's one-tap
	// availability toggle echoes a whole product object back here. Decoding is
	// strict (DisallowUnknownFields) to catch a real typo or an injected field,
	// so the tool must accept its own output back — Price above is the only
	// source of truth for the amount.
	PriceDisplay string `json:"priceDisplay"`
	PricePlain   string `json:"pricePlain"`
}

func (s *Server) handlePutProduct(w http.ResponseWriter, r *http.Request) {
	var in productIn
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved shop.Product
	if err := s.store.Write(func(c *shop.Catalog) error {
		price, err := shop.ParseMoney(in.Price, c.Currency())
		if err != nil {
			return fmt.Errorf("price: %w", err)
		}
		saved, err = c.PutProduct(shop.Product{
			ID: in.ID, Name: in.Name, Unit: in.Unit, Price: price,
			Category: in.Category, Note: in.Note, Available: in.Available,
		})
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteProduct(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which product? give an id"))
		return
	}
	if err := s.store.Write(func(c *shop.Catalog) error {
		if !c.RemoveProduct(id) {
			return fmt.Errorf("no product with id %q is in the catalog", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

// handleExportCSV writes the whole catalog as a CSV for backup or editing in a
// spreadsheet. Prices are in the plain decimal form that reads straight back.
func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="catalog.csv"`)
	s.store.Read(func(c *shop.Catalog) {
		cur := c.Currency()
		fmt.Fprintf(w, "id,name,unit,price_%s,category,available,note\n", strings.ToLower(cur.Code))
		for _, p := range c.Products {
			fmt.Fprintf(w, "%s,%s,%s,%s,%s,%t,%s\n",
				csvField(p.ID), csvField(p.Name), csvField(p.Unit),
				p.Price.Plain(cur), csvField(p.Category), p.Available, csvField(p.Note))
		}
	})
}

// ---------- plumbing ----------

func moneyOrZero(raw string, cur shop.Currency) (shop.Money, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	return shop.ParseMoney(raw, cur)
}

func csvField(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
