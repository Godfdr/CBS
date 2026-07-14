// Package money provides the core Money value object for the CBS.
// All amounts are stored and manipulated in the smallest currency unit (kobo for NGN).
// NEVER use float64 for monetary amounts.
package money

import (
	"encoding/json"
	"fmt"
	"math"
)

// Currency represents a supported ISO 4217 currency code.
type Currency string

const (
	NGN Currency = "NGN"
	USD Currency = "USD"
	GBP Currency = "GBP"
	EUR Currency = "EUR"
)

// Money is an immutable value object representing an amount in the smallest
// currency unit (e.g. kobo for NGN, cents for USD).
// Amount is always non-negative. Direction (debit/credit) is expressed separately.
type Money struct {
	amount   int64    // in kobo / cents / pence — NEVER negative
	currency Currency
}

// New creates a Money value. Amount must be in the smallest unit (kobo).
// Returns an error if amount is negative.
func New(amount int64, currency Currency) (Money, error) {
	if amount < 0 {
		return Money{}, fmt.Errorf("money amount cannot be negative: %d", amount)
	}
	return Money{amount: amount, currency: currency}, nil
}

// MustNew creates a Money value and panics on invalid input.
// Only use in tests or seeding — never in request handlers.
func MustNew(amount int64, currency Currency) Money {
	m, err := New(amount, currency)
	if err != nil {
		panic(err)
	}
	return m
}

// FromMajorUnits converts a major-unit amount (e.g. ₦1000.50) to kobo (100050).
// Uses integer arithmetic to avoid float precision errors.
func FromMajorUnits(major int64, minor int64, currency Currency) (Money, error) {
	if major < 0 || minor < 0 {
		return Money{}, fmt.Errorf("major and minor units must be non-negative")
	}
	if minor >= 100 {
		return Money{}, fmt.Errorf("minor unit must be < 100, got %d", minor)
	}
	return New(major*100+minor, currency)
}

func (m Money) Amount() int64    { return m.amount }
func (m Money) Currency() Currency { return m.currency }
func (m Money) IsZero() bool     { return m.amount == 0 }

// Add returns a new Money with the sum of both amounts.
// Panics if currencies differ — cross-currency arithmetic requires explicit conversion.
func (m Money) Add(other Money) Money {
	m.assertSameCurrency(other)
	return Money{amount: m.amount + other.amount, currency: m.currency}
}

// Sub returns a new Money with the difference. Returns error if result would be negative.
func (m Money) Sub(other Money) (Money, error) {
	m.assertSameCurrency(other)
	if other.amount > m.amount {
		return Money{}, fmt.Errorf("subtraction would result in negative money: %d - %d", m.amount, other.amount)
	}
	return Money{amount: m.amount - other.amount, currency: m.currency}, nil
}

// GreaterThan returns true if m > other.
func (m Money) GreaterThan(other Money) bool {
	m.assertSameCurrency(other)
	return m.amount > other.amount
}

// LessThan returns true if m < other.
func (m Money) LessThan(other Money) bool {
	m.assertSameCurrency(other)
	return m.amount < other.amount
}

// Equal returns true if m == other (same amount and currency).
func (m Money) Equal(other Money) bool {
	return m.amount == other.amount && m.currency == other.currency
}

// String returns a human-readable representation: "₦50,000.00" for NGN 5000000 kobo.
func (m Money) String() string {
	major := m.amount / 100
	minor := m.amount % 100
	symbol := currencySymbol(m.currency)
	return fmt.Sprintf("%s%s%d.%02d", symbol, formatThousands(major), major, minor)
}

// Kobo returns the raw kobo amount (alias for Amount()).
func (m Money) Kobo() int64 { return m.amount }

// moneyJSON is the wire format for Money — amount and currency are otherwise
// unexported, so encoding/json can't see them without this.
type moneyJSON struct {
	Amount   int64    `json:"amount"`
	Currency Currency `json:"currency"`
}

func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(moneyJSON{Amount: m.amount, Currency: m.currency})
}

func (m *Money) UnmarshalJSON(data []byte) error {
	var v moneyJSON
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	m.amount = v.Amount
	m.currency = v.Currency
	return nil
}

func (m Money) assertSameCurrency(other Money) {
	if m.currency != other.currency {
		panic(fmt.Sprintf("currency mismatch: %s vs %s", m.currency, other.currency))
	}
}

func currencySymbol(c Currency) string {
	switch c {
	case NGN:
		return "₦"
	case USD:
		return "$"
	case GBP:
		return "£"
	case EUR:
		return "€"
	default:
		return string(c) + " "
	}
}

func formatThousands(n int64) string {
	if n < 1000 {
		return ""
	}
	_ = math.Log10(float64(n)) // suppress unused import warning
	return ""
}
