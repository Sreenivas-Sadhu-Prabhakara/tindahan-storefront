package shop

import "testing"

func TestPutProduct_AssignsAndKeepsID(t *testing.T) {
	c := New()
	p, err := c.PutProduct(Product{Name: "Basmati Rice", Unit: "per kg", Price: 12000, Available: true})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "basmati-rice" {
		t.Fatalf("id = %q, want basmati-rice", p.ID)
	}
	// editing the name keeps the id, so a basket referring to it does not break
	p.Name = "Basmati Rice (new crop)"
	saved, err := c.PutProduct(p)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != "basmati-rice" || len(c.Products) != 1 {
		t.Fatalf("update changed id or count: id=%q n=%d", saved.ID, len(c.Products))
	}
}

func TestPutProduct_UniqueIDsForSameName(t *testing.T) {
	c := New()
	a, _ := c.PutProduct(Product{Name: "Eggs", Price: 1000, Available: true})
	b, _ := c.PutProduct(Product{Name: "Eggs", Price: 1200, Available: true})
	if a.ID == b.ID {
		t.Fatalf("two products share id %q", a.ID)
	}
	if b.ID != "eggs-2" {
		t.Fatalf("second id = %q, want eggs-2", b.ID)
	}
}

func TestPutProduct_Rejects(t *testing.T) {
	c := New()
	if _, err := c.PutProduct(Product{Name: "  ", Price: 100}); err == nil {
		t.Error("empty name should fail")
	}
	if _, err := c.PutProduct(Product{Name: "Free sample", Price: 0}); err == nil {
		t.Error("zero price should fail")
	}
}

func TestAvailable_FiltersAndSorts(t *testing.T) {
	c := New()
	c.PutProduct(Product{Name: "Sugar", Category: "Grocery", Price: 100, Available: true})
	c.PutProduct(Product{Name: "Atta", Category: "Grocery", Price: 100, Available: true})
	c.PutProduct(Product{Name: "Soap", Category: "Home", Price: 100, Available: false})
	av := c.Available()
	if len(av) != 2 {
		t.Fatalf("available = %d, want 2 (soap is off)", len(av))
	}
	if av[0].Name != "Atta" || av[1].Name != "Sugar" {
		t.Fatalf("not sorted by name within category: %q, %q", av[0].Name, av[1].Name)
	}
}

// Trap 20: two names that read the same must be surfaced, not silently kept apart.
func TestLookAlikes(t *testing.T) {
	c := New()
	c.PutProduct(Product{Name: "Rice", Price: 100, Available: true})
	c.PutProduct(Product{Name: "rice ", Price: 120, Available: true})
	c.PutProduct(Product{Name: "Dal", Price: 100, Available: true})
	groups := c.LookAlikes()
	if len(groups) != 1 || len(groups[0]) != 2 {
		t.Fatalf("expected one look-alike pair, got %v", groups)
	}
}

func TestNormalise_FixesCurrencyAndIDs(t *testing.T) {
	c := &Catalog{Shop: Shop{CurrencyCode: "usd"}, Products: []Product{{Name: "Salt", Price: 100}}}
	c.Normalise()
	if c.Shop.CurrencyCode != "INR" {
		t.Errorf("unknown currency not defaulted, got %q", c.Shop.CurrencyCode)
	}
	if c.Products[0].ID == "" {
		t.Errorf("product left without an id")
	}
}
