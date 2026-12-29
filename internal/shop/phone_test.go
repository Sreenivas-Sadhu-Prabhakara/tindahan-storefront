package shop

import "testing"

func TestWhatsAppNumber_India(t *testing.T) {
	ok := map[string]string{
		"9876543210":      "919876543210",
		"+91 98765 43210": "919876543210",
		"91 98765-43210":  "919876543210",
		"0091 9876543210": "919876543210",
		"919876543210":    "919876543210",
	}
	for raw, want := range ok {
		got, err := WhatsAppNumber(raw, "INR")
		if err != nil || got != want {
			t.Errorf("IN %q = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "123", "5876543210", "98765", "1234567890123"} {
		if _, err := WhatsAppNumber(raw, "INR"); err == nil {
			t.Errorf("IN %q should fail", raw)
		}
	}
}

func TestWhatsAppNumber_Philippines(t *testing.T) {
	ok := map[string]string{
		"09171234567":      "639171234567",
		"9171234567":       "639171234567",
		"+63 917 123 4567": "639171234567",
		"639171234567":     "639171234567",
	}
	for raw, want := range ok {
		got, err := WhatsAppNumber(raw, "PHP")
		if err != nil || got != want {
			t.Errorf("PH %q = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "0917", "0817123456", "12345"} {
		if _, err := WhatsAppNumber(raw, "PHP"); err == nil {
			t.Errorf("PH %q should fail", raw)
		}
	}
}
