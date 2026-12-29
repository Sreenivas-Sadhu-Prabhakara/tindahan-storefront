package shop

import (
	"fmt"
	"strings"
)

// WhatsAppNumber turns the number the owner typed into the bare international
// digits a wa.me link needs: a country code and the subscriber number, no plus
// sign, no spaces, no brackets. A wa.me link built from the wrong digits opens
// a chat with nobody, or the wrong somebody, and the customer taps "send"
// believing the order has gone — so this refuses a number it cannot make sense
// of rather than guessing, and names what it read.
//
// The currency code decides the country when the owner typed a local number:
// INR means India (country code 91), PHP means the Philippines (63). A number
// already in international form is accepted for either.
func WhatsAppNumber(raw, currencyCode string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("no WhatsApp number is set for the shop")
	}
	// Keep only digits; drop +, -, spaces, brackets, a leading 00 trunk.
	var digits strings.Builder
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	d := digits.String()
	if d == "" {
		return "", fmt.Errorf("%q has no digits in it", raw)
	}
	d = strings.TrimPrefix(d, "00") // some people write the trunk as 00

	switch strings.ToUpper(strings.TrimSpace(currencyCode)) {
	case "PHP":
		return normalisePH(d, raw)
	default: // INR
		return normaliseIN(d, raw)
	}
}

// normaliseIN accepts a 10-digit Indian mobile (starting 6–9), or that number
// already carrying the 91 country code.
func normaliseIN(d, raw string) (string, error) {
	switch {
	case len(d) == 10 && d[0] >= '6' && d[0] <= '9':
		return "91" + d, nil
	case len(d) == 12 && strings.HasPrefix(d, "91") && d[2] >= '6' && d[2] <= '9':
		return d, nil
	default:
		return "", fmt.Errorf("%q does not look like an Indian mobile number; type the 10 digits, or the number with its 91 country code", raw)
	}
}

// normalisePH accepts a local 11-digit mobile (09XXXXXXXXX), the 10-digit form
// without the trunk zero (9XXXXXXXXX), or the number already carrying 63.
func normalisePH(d, raw string) (string, error) {
	switch {
	case len(d) == 11 && strings.HasPrefix(d, "09"):
		return "63" + d[1:], nil
	case len(d) == 10 && d[0] == '9':
		return "63" + d, nil
	case len(d) == 12 && strings.HasPrefix(d, "639"):
		return d, nil
	default:
		return "", fmt.Errorf("%q does not look like a Philippine mobile number; type it as 09XX XXX XXXX, or with its 63 country code", raw)
	}
}
