package shop

import "testing"

func inr() Currency { c, _ := CurrencyFor("INR"); return c }
func php() Currency { c, _ := CurrencyFor("PHP"); return c }

func TestParseMoney_PlainAndSymbol(t *testing.T) {
	cases := []struct {
		raw  string
		cur  Currency
		want Money
	}{
		{"1000", inr(), 100000},
		{"1234.50", inr(), 123450},
		{"1234.5", inr(), 123450},
		{"0.05", inr(), 5},
		{".50", inr(), 50},
		{"₹1,234.50", inr(), 123450},
		{"INR 1234.50", inr(), 123450},
		{"₱100.00", php(), 10000},
		{"  42 ", inr(), 4200},
	}
	for _, c := range cases {
		got, err := ParseMoney(c.raw, c.cur)
		if err != nil {
			t.Errorf("ParseMoney(%q): unexpected error %v", c.raw, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseMoney(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
}

func TestParseMoney_GroupingBothSystems(t *testing.T) {
	// 1,00,000 (Indian) and 100,000 (international) are the same amount.
	in, err := ParseMoney("1,00,000", inr())
	if err != nil || in != 10000000 {
		t.Fatalf("Indian grouping: got %d err %v", in, err)
	}
	intl, err := ParseMoney("100,000", php())
	if err != nil || intl != 10000000 {
		t.Fatalf("international grouping: got %d err %v", intl, err)
	}
	big, err := ParseMoney("12,34,567.89", inr())
	if err != nil || big != 123456789 {
		t.Fatalf("1234567.89: got %d err %v", big, err)
	}
}

// Trap 25: a comma must never be read as a decimal point or a slip accepted.
func TestParseMoney_RejectsBadCommas(t *testing.T) {
	for _, raw := range []string{"1,5", "1,50", "80,50", "1,00,00", "100,00", "1,2345", "12,3"} {
		if got, err := ParseMoney(raw, inr()); err == nil {
			t.Errorf("ParseMoney(%q) should fail, got %d", raw, got)
		}
	}
}

func TestParseMoney_RejectsJunk(t *testing.T) {
	for _, raw := range []string{"", "abc", "-5", "1.234", "1.2.3", "1,50.5", "₹"} {
		if _, err := ParseMoney(raw, inr()); err == nil {
			t.Errorf("ParseMoney(%q) should fail", raw)
		}
	}
}

// Trap 25 round-trip: the one form the tool writes back into an input (Plain)
// must parse to the same amount.
func TestMoney_PlainRoundTrips(t *testing.T) {
	for _, m := range []Money{0, 5, 50, 100, 123450, 10000000, 99, 100000001} {
		for _, cur := range []Currency{inr(), php()} {
			s := m.Plain(cur)
			back, err := ParseMoney(s, cur)
			if err != nil {
				t.Errorf("Plain(%d)=%q did not parse back: %v", m, s, err)
				continue
			}
			if back != m {
				t.Errorf("round trip %d -> %q -> %d", m, s, back)
			}
		}
	}
}

func TestMoney_Display(t *testing.T) {
	cases := []struct {
		m    Money
		cur  Currency
		want string
	}{
		{123450, inr(), "₹1,234.50"},
		{10000000, inr(), "₹1,00,000.00"},
		{100000000, inr(), "₹10,00,000.00"},
		{10000000, php(), "₱100,000.00"},
		{5, inr(), "₹0.05"},
		{0, php(), "₱0.00"},
	}
	for _, c := range cases {
		if got := c.m.Display(c.cur); got != c.want {
			t.Errorf("Display(%d, %s) = %q, want %q", c.m, c.cur.Code, got, c.want)
		}
	}
}
