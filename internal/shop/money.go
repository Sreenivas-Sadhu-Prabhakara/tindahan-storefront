package shop

import (
	"fmt"
	"regexp"
	"strings"
)

// Money is an amount in the smallest unit of a currency — paise for the rupee,
// centavos for the peso — held as a whole number. Nothing in this tool ever
// holds money in a floating-point number: 0.1 + 0.2 is not 0.3 in binary
// floating point, and a shop that adds a dozen such lines ends a few paise out
// in a way that reads as a bug to the customer and the owner both. Keeping the
// amount as an integer count of the smallest unit makes every sum exact.
type Money int64

// Currency is one of the two markets this tool serves. Both divide their major
// unit into 100 minor units and both are shown with that unit's own symbol.
// Grouping differs: the rupee groups by the Indian system (1,00,000), the peso
// by threes (100,000).
type Currency struct {
	Code           string `json:"code"`   // "INR" or "PHP"
	Symbol         string `json:"symbol"` // ₹ or ₱
	MinorUnits     int64  `json:"minorUnits"`
	IndianGrouping bool   `json:"-"`
}

var currencies = map[string]Currency{
	"INR": {Code: "INR", Symbol: "₹", MinorUnits: 100, IndianGrouping: true},
	"PHP": {Code: "PHP", Symbol: "₱", MinorUnits: 100, IndianGrouping: false},
}

// Currencies lists the supported currencies, for the settings form.
func Currencies() []Currency {
	return []Currency{currencies["INR"], currencies["PHP"]}
}

// CurrencyFor looks up a currency by code, defaulting to the rupee so that an
// empty or unknown code never leaves the tool without a way to show a price.
// The second result says whether the code was recognised, which validation
// uses to reject a bad one rather than silently changing it.
func CurrencyFor(code string) (Currency, bool) {
	c, ok := currencies[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return currencies["INR"], false
	}
	return c, true
}

// maxMinor caps any single amount the tool will accept. A billion major units
// is far above any neighbourhood shop's price and keeps every intermediate
// product (price times a quantity in thousandths) well inside int64, so no
// multiplication can overflow.
const maxMinor = Money(100_000_000_000) // 1,000,000,000.00

// These match the integer part of a typed amount. International grouping is
// threes after a lead of one to three digits; Indian grouping is a lead of one
// or two digits, then any number of two-digit groups, then a final three.
var (
	plainInt   = regexp.MustCompile(`^\d+$`)
	intlGroup  = regexp.MustCompile(`^\d{1,3}(,\d{3})+$`)
	indiaGroup = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}$`)
)

// ParseMoney reads an amount a person typed and returns it in minor units.
//
// It accepts a bare number (1234 or 1234.50), the currency symbol in front of
// it, and thousands separators in either the Indian (1,00,000) or the
// international (100,000) grouping. It refuses anything else — most pointedly a
// comma used as a decimal point (1,50), which has silently turned 1.50 into 150
// in other tools — and says what it read, so the person can see what the tool
// made of their typing rather than a wrong number appearing downstream.
//
// At most two decimal places are allowed, because a third would be a fraction
// of the smallest coin that does not exist. A value is never rounded here: a
// price is exact money the owner set, and a third decimal is a typo to be
// shown, not swallowed.
func ParseMoney(raw string, cur Currency) (Money, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, cur.Symbol))
	s = strings.TrimSpace(strings.TrimPrefix(s, cur.Code))
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, fmt.Errorf("%q has no number in it", raw)
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative; a price cannot be below zero", raw)
	}

	intPart, fracPart := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, fracPart = s[:dot], s[dot+1:]
		if strings.ContainsRune(fracPart, '.') {
			return 0, fmt.Errorf("%q has more than one decimal point", raw)
		}
	}

	if strings.ContainsRune(fracPart, ',') {
		return 0, fmt.Errorf("%q uses a comma after the decimal point; type the paise/centavos after a full stop, as 1234.50", raw)
	}
	if intPart == "" {
		intPart = "0" // a value like ".50"
	}
	if strings.ContainsRune(intPart, ',') {
		if !intlGroup.MatchString(intPart) && !indiaGroup.MatchString(intPart) {
			return 0, fmt.Errorf("%q is not grouped like a number; a comma is only a thousands separator (100,000 or 1,00,000), so this looks like a decimal comma or a slip", raw)
		}
		intPart = strings.ReplaceAll(intPart, ",", "")
	}
	if !plainInt.MatchString(intPart) {
		return 0, fmt.Errorf("%q is not a number", raw)
	}

	if len(fracPart) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places; the smallest coin is 0.01", raw)
	}
	for len(fracPart) < 2 {
		fracPart += "0"
	}
	if fracPart != "" && !plainInt.MatchString(fracPart) {
		return 0, fmt.Errorf("%q is not a number", raw)
	}

	var major, minor int64
	if _, err := fmt.Sscanf(intPart, "%d", &major); err != nil {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	if fracPart != "" {
		if _, err := fmt.Sscanf(fracPart, "%d", &minor); err != nil {
			return 0, fmt.Errorf("%q is not a number", raw)
		}
	}
	amount := Money(major)*Money(cur.MinorUnits) + Money(minor)
	if amount > maxMinor {
		return 0, fmt.Errorf("%q is larger than this tool handles", raw)
	}
	return amount, nil
}

// Plain renders the amount with a full stop and two decimals and no symbol and
// no grouping: 1234.50. This is the one form the tool ever writes back into an
// input box, and it reads straight back through ParseMoney, so a price the
// owner edits round-trips without a comma turning into anything.
func (m Money) Plain(cur Currency) string {
	neg := m < 0
	v := int64(m)
	if neg {
		v = -v
	}
	out := fmt.Sprintf("%d.%02d", v/cur.MinorUnits, v%cur.MinorUnits)
	if neg {
		out = "-" + out
	}
	return out
}

// Display renders the amount for reading — symbol, grouped integer part, two
// decimals: ₹1,234.50. It is never fed back into a parser.
func (m Money) Display(cur Currency) string {
	neg := m < 0
	v := int64(m)
	if neg {
		v = -v
	}
	major := v / cur.MinorUnits
	minor := v % cur.MinorUnits
	grouped := group(fmt.Sprintf("%d", major), cur.IndianGrouping)
	out := fmt.Sprintf("%s%s.%02d", cur.Symbol, grouped, minor)
	if neg {
		out = "-" + out
	}
	return out
}

// group inserts thousands separators into a run of digits, by threes for the
// international style and by the Indian lakh/crore style (the last three, then
// twos) otherwise.
func group(digits string, indian bool) string {
	n := len(digits)
	if n <= 3 {
		return digits
	}
	if !indian {
		var parts []string
		for n > 3 {
			parts = append([]string{digits[n-3:]}, parts...)
			digits = digits[:n-3]
			n -= 3
		}
		return strings.Join(append([]string{digits}, parts...), ",")
	}
	// Indian: last three, then groups of two.
	last3 := digits[n-3:]
	rest := digits[:n-3]
	var parts []string
	for len(rest) > 2 {
		parts = append([]string{rest[len(rest)-2:]}, parts...)
		rest = rest[:len(rest)-2]
	}
	parts = append([]string{rest}, parts...)
	return strings.Join(parts, ",") + "," + last3
}
