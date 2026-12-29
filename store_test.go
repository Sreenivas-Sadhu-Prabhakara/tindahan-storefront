package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/tindahan-storefront/internal/shop"
)

func TestStore_PersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "data.json")

	s, err := OpenStore(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(c *shop.Catalog) error {
		c.Shop.Name = "Kumar Stores"
		c.Shop.WhatsApp = "9876543210"
		_, err := c.PutProduct(shop.Product{Name: "Rice", Unit: "per kg", Price: 12000, Available: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// the file exists and is owner-only
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode = %v, want 0600", info.Mode().Perm())
	}

	// reopen: the catalog comes back
	s2, err := OpenStore(p)
	if err != nil {
		t.Fatal(err)
	}
	s2.Read(func(c *shop.Catalog) {
		if c.Shop.Name != "Kumar Stores" || len(c.Products) != 1 || c.Products[0].Price != 12000 {
			t.Fatalf("catalog did not round-trip: %+v", c)
		}
	})
}

func TestStore_FailedWriteKeepsOldFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "data.json")
	s, _ := OpenStore(p)
	s.Write(func(c *shop.Catalog) error {
		_, err := c.PutProduct(shop.Product{Name: "Rice", Price: 12000, Available: true})
		return err
	})
	before, _ := os.ReadFile(p)

	// a write whose fn fails must not touch the file
	err := s.Write(func(c *shop.Catalog) error {
		c.Shop.Name = "changed"
		_, perr := c.PutProduct(shop.Product{Name: "", Price: 0}) // invalid -> error
		return perr
	})
	if err == nil {
		t.Fatal("expected the invalid write to fail")
	}
	after, _ := os.ReadFile(p)
	if string(before) != string(after) {
		t.Fatalf("failed write changed the file on disk")
	}
	s.Read(func(c *shop.Catalog) {
		if c.Shop.Name == "changed" {
			t.Fatalf("failed write changed memory")
		}
	})
}
