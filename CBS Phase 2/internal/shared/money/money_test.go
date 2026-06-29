package money_test

import (
	"testing"

	"github.com/cbs/core/internal/shared/money"
)

func TestNew_Valid(t *testing.T) {
	m, err := money.New(100050, money.NGN)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if m.Amount() != 100050 {
		t.Errorf("expected 100050 kobo, got %d", m.Amount())
	}
}

func TestNew_NegativeAmount_ReturnsError(t *testing.T) {
	_, err := money.New(-1, money.NGN)
	if err == nil {
		t.Fatal("expected error for negative amount")
	}
}

func TestNew_Zero_IsValid(t *testing.T) {
	m, err := money.New(0, money.NGN)
	if err != nil {
		t.Fatalf("expected zero money to be valid, got: %v", err)
	}
	if !m.IsZero() {
		t.Error("expected IsZero() to be true")
	}
}

func TestAdd(t *testing.T) {
	a := money.MustNew(50000, money.NGN)
	b := money.MustNew(25000, money.NGN)
	c := a.Add(b)
	if c.Amount() != 75000 {
		t.Errorf("expected 75000, got %d", c.Amount())
	}
}

func TestSub_HappyPath(t *testing.T) {
	a := money.MustNew(50000, money.NGN)
	b := money.MustNew(25000, money.NGN)
	c, err := a.Sub(b)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if c.Amount() != 25000 {
		t.Errorf("expected 25000, got %d", c.Amount())
	}
}

func TestSub_WouldGoNegative_ReturnsError(t *testing.T) {
	a := money.MustNew(10000, money.NGN)
	b := money.MustNew(20000, money.NGN)
	_, err := a.Sub(b)
	if err == nil {
		t.Fatal("expected error when subtraction goes negative")
	}
}

func TestFromMajorUnits(t *testing.T) {
	// ₦1,000.50 = 100050 kobo
	m, err := money.FromMajorUnits(1000, 50, money.NGN)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if m.Amount() != 100050 {
		t.Errorf("expected 100050 kobo, got %d", m.Amount())
	}
}

func TestFromMajorUnits_InvalidMinor_ReturnsError(t *testing.T) {
	_, err := money.FromMajorUnits(1000, 100, money.NGN) // 100 minor is invalid
	if err == nil {
		t.Fatal("expected error for minor >= 100")
	}
}

func TestGreaterThan(t *testing.T) {
	a := money.MustNew(50000, money.NGN)
	b := money.MustNew(30000, money.NGN)
	if !a.GreaterThan(b) {
		t.Error("expected 50000 > 30000")
	}
	if b.GreaterThan(a) {
		t.Error("expected 30000 not > 50000")
	}
}

func TestEqual(t *testing.T) {
	a := money.MustNew(50000, money.NGN)
	b := money.MustNew(50000, money.NGN)
	c := money.MustNew(50000, money.USD)
	if !a.Equal(b) {
		t.Error("expected equal amounts in same currency to be equal")
	}
	if a.Equal(c) {
		t.Error("expected different currencies to not be equal")
	}
}

func TestAdd_DifferentCurrencies_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic on currency mismatch")
		}
	}()
	a := money.MustNew(50000, money.NGN)
	b := money.MustNew(50000, money.USD)
	a.Add(b) // should panic
}
