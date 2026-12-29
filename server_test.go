package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	return httptest.NewServer(NewServer(store, ui))
}

func do(t *testing.T, srv *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var r *http.Request
	if body != nil {
		raw, _ := json.Marshal(body)
		r, _ = http.NewRequest(method, srv.URL+path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r, _ = http.NewRequest(method, srv.URL+path, nil)
	}
	resp, err := srv.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestServer_FullFlow(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	// set up the shop
	code, _ := do(t, srv, "PUT", "/api/shop", map[string]any{
		"name": "Kumar Stores", "currencyCode": "INR", "whatsApp": "98765 43210",
		"offersPickup": true, "offersDelivery": true, "deliveryFee": "30", "minimumOrder": "",
	})
	if code != 200 {
		t.Fatalf("put shop: %d", code)
	}

	// add two products
	for _, p := range []map[string]any{
		{"name": "Basmati Rice", "unit": "per kg", "price": "120", "available": true},
		{"name": "Eggs", "unit": "per tray", "price": "85.50", "available": true},
	} {
		if code, _ := do(t, srv, "PUT", "/api/product", p); code != 200 {
			t.Fatalf("put product %v: %d", p["name"], code)
		}
	}

	// state shows the shop, currency and normalised number
	_, st := do(t, srv, "GET", "/api/state", nil)
	if st["whatsAppTo"] != "919876543210" {
		t.Fatalf("whatsAppTo = %v", st["whatsAppTo"])
	}
	prods := st["products"].([]any)
	if len(prods) != 2 {
		t.Fatalf("products = %d", len(prods))
	}

	// a good order quotes OK with a wa.me link
	_, q := do(t, srv, "POST", "/api/quote", map[string]any{
		"fulfilment": "pickup",
		"customer":   map[string]any{"name": "Asha"},
		"lines":      []map[string]any{{"productId": "basmati-rice", "qty": "2"}, {"productId": "eggs", "qty": "1"}},
	})
	if q["ok"] != true {
		t.Fatalf("expected ok, problems: %v", q["problems"])
	}
	if link, _ := q["whatsAppLink"].(string); !strings.Contains(link, "wa.me/919876543210") {
		t.Fatalf("link = %q", link)
	}
	if q["totalDisplay"] != "₹325.50" {
		t.Fatalf("total = %v, want ₹325.50", q["totalDisplay"])
	}

	// a comma quantity is refused server-side (trap 25) and blocks the order
	_, bad := do(t, srv, "POST", "/api/quote", map[string]any{
		"fulfilment": "pickup", "customer": map[string]any{"name": "Asha"},
		"lines": []map[string]any{{"productId": "basmati-rice", "qty": "1,5"}},
	})
	if bad["ok"] != false {
		t.Fatalf("comma qty should block")
	}
	if link, _ := bad["whatsAppLink"].(string); link != "" {
		t.Fatalf("blocked order still has a link: %q", link)
	}

	// delete a product
	if code, _ := do(t, srv, "DELETE", "/api/product?id=eggs", nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	_, st2 := do(t, srv, "GET", "/api/state", nil)
	if len(st2["products"].([]any)) != 1 {
		t.Fatalf("expected 1 product after delete")
	}
}

// The catalog's "Mark sold out" / "Put on sale" toggle echoes a product object
// straight from /api/state (which carries the computed priceDisplay and
// pricePlain fields) back to PUT /api/product. The server must accept its own
// output and flip availability, not reject the toggle so a sold-out item stays
// orderable on the storefront.
func TestServer_ToggleAvailabilityFromStateEcho(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	do(t, srv, "PUT", "/api/shop", map[string]any{"currencyCode": "INR", "offersPickup": true})
	if code, _ := do(t, srv, "PUT", "/api/product", map[string]any{
		"name": "Loose rice", "unit": "per kg", "price": "62.50", "available": true,
	}); code != 200 {
		t.Fatalf("put product: %d", code)
	}

	_, st := do(t, srv, "GET", "/api/state", nil)
	view := st["products"].([]any)[0].(map[string]any)
	if view["pricePlain"] != "62.50" {
		t.Fatalf("state view missing pricePlain echo: %v", view)
	}

	// echo the whole productView back verbatim, flipping availability, exactly
	// as the catalog toggle does (price overwritten with the plain string)
	view["available"] = false
	view["price"] = view["pricePlain"]
	if code, _ := do(t, srv, "PUT", "/api/product", view); code != 200 {
		t.Fatalf("toggle (state echo) should succeed, got %d", code)
	}

	_, st2 := do(t, srv, "GET", "/api/state", nil)
	got := st2["products"].([]any)[0].(map[string]any)
	if got["available"] != false {
		t.Fatalf("availability did not flip: %v", got["available"])
	}
	if got["priceDisplay"] != "₹62.50" {
		t.Fatalf("price must be unchanged by a toggle, got %v", got["priceDisplay"])
	}
}

func TestServer_RejectsBadPriceAndCurrency(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	if code, _ := do(t, srv, "PUT", "/api/shop", map[string]any{"currencyCode": "USD"}); code != 400 {
		t.Fatalf("USD should be rejected, got %d", code)
	}
	do(t, srv, "PUT", "/api/shop", map[string]any{"currencyCode": "INR", "offersPickup": true})
	if code, _ := do(t, srv, "PUT", "/api/product", map[string]any{"name": "Rice", "price": "1,5"}); code != 400 {
		t.Fatalf("bad price should be rejected, got %d", code)
	}
}

func TestServer_ExportCSV(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	do(t, srv, "PUT", "/api/shop", map[string]any{"currencyCode": "INR", "offersPickup": true})
	do(t, srv, "PUT", "/api/product", map[string]any{"name": "Rice, loose", "unit": "per kg", "price": "120", "available": true})
	resp, err := srv.Client().Get(srv.URL + "/api/catalog.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := new(strings.Builder)
	io_Copy(body, resp)
	out := body.String()
	if !strings.Contains(out, "price_inr") || !strings.Contains(out, `"Rice, loose"`) || !strings.Contains(out, "120.00") {
		t.Fatalf("csv missing expected fields:\n%s", out)
	}
}

func io_Copy(dst *strings.Builder, resp *http.Response) {
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		dst.Write(buf[:n])
		if err != nil {
			return
		}
	}
}

func TestOpenStore_RefusesEmptyFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "data.json")
	if err := os.WriteFile(p, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(p); err == nil {
		t.Fatal("an empty data file must be refused, not opened as new")
	}
}
