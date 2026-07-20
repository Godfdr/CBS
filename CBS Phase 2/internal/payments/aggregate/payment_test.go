package aggregate_test

import (
	"testing"

	"github.com/cbs/core/internal/payments/aggregate"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/google/uuid"
)

var (
	custAcct     = uuid.New()
	suspenseAcct = uuid.New()
)

func TestInstructOutbound_HappyPath(t *testing.T) {
	p, err := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-001",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 100000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678",
		CounterpartyBankCode:      "000033",
		CounterpartyBankName:      "First Bank of Nigeria",
	})

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if p.Direction != aggregate.Outbound {
		t.Errorf("expected OUTBOUND, got %s", p.Direction)
	}
	if p.Status != aggregate.StatusInstructed {
		t.Errorf("expected INSTRUCTED, got %s", p.Status)
	}
	if p.RailType != aggregate.RailNIPSimulated {
		t.Errorf("expected NIP_SIMULATED, got %s", p.RailType)
	}
	if len(p.PendingEvents()) != 1 {
		t.Errorf("expected 1 pending event, got %d", len(p.PendingEvents()))
	}
}

func TestInstructOutbound_MissingCounterpartyAccount_ReturnsError(t *testing.T) {
	_, err := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-002",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 50000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "", // missing
		CounterpartyBankCode:      "000033",
	})
	if err == nil {
		t.Fatal("expected error for missing counterparty account number")
	}
	if !errors.IsCode(err, errors.CodeValidation) {
		t.Errorf("expected CodeValidation, got %v", err)
	}
}

func TestInstructOutbound_MissingBankCode_ReturnsError(t *testing.T) {
	_, err := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-003",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 50000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678",
		CounterpartyBankCode:      "", // missing
	})
	if err == nil {
		t.Fatal("expected error for missing counterparty bank code")
	}
}

func TestInstructOutbound_ZeroAmount_ReturnsError(t *testing.T) {
	_, err := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-004",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 0, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678",
		CounterpartyBankCode:      "000033",
	})
	if err == nil {
		t.Fatal("expected error for zero amount")
	}
}

func TestInstructInbound_HappyPath(t *testing.T) {
	p, err := aggregate.InstructInbound(aggregate.InstructInboundParams{
		ID: uuid.New(), PaymentReference: "PAY-IN-001",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 50000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "2098765432",
		CounterpartyBankCode:      "000017",
		CounterpartyBankName:      "Zenith Bank",
	})

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if p.Direction != aggregate.Inbound {
		t.Errorf("expected INBOUND, got %s", p.Direction)
	}
}

func TestStatusLifecycle_InstructedToSettled(t *testing.T) {
	p, _ := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-005",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 75000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678", CounterpartyBankCode: "000033",
	})
	p.ClearPendingEvents()

	if err := p.MarkProcessing(); err != nil {
		t.Fatalf("expected no error on MarkProcessing, got: %v", err)
	}
	if p.Status != aggregate.StatusProcessing {
		t.Errorf("expected PROCESSING, got %s", p.Status)
	}
	p.ClearPendingEvents()

	if err := p.Settle("NIP260718123456"); err != nil {
		t.Fatalf("expected no error on Settle, got: %v", err)
	}
	if p.Status != aggregate.StatusSettled {
		t.Errorf("expected SETTLED, got %s", p.Status)
	}
	if p.SettlementReference != "NIP260718123456" {
		t.Errorf("expected settlement reference to be set, got %s", p.SettlementReference)
	}
	if p.SettledAt == nil {
		t.Error("expected SettledAt to be set")
	}
}

func TestSettle_MustBeProcessingFirst(t *testing.T) {
	p, _ := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-006",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 20000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678", CounterpartyBankCode: "000033",
	})

	err := p.Settle("NIP260718000001")
	if err == nil {
		t.Fatal("expected error when settling from INSTRUCTED state")
	}
}

func TestFail_FromProcessing(t *testing.T) {
	p, _ := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-007",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 30000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678", CounterpartyBankCode: "000033",
	})
	p.MarkProcessing()

	if err := p.Fail("counterparty bank timeout", "RAIL_TIMEOUT"); err != nil {
		t.Fatalf("expected no error on Fail, got: %v", err)
	}
	if p.Status != aggregate.StatusFailed {
		t.Errorf("expected FAILED, got %s", p.Status)
	}
}

func TestFail_SettledPayment_ReturnsError(t *testing.T) {
	p, _ := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-008",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 40000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678", CounterpartyBankCode: "000033",
	})
	p.MarkProcessing()
	p.Settle("NIP260718000002")

	err := p.Fail("too late", "TOO_LATE")
	if err == nil {
		t.Fatal("expected error when failing an already settled payment")
	}
}

func TestReturn_FromSettled(t *testing.T) {
	p, _ := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-009",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 60000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678", CounterpartyBankCode: "000033",
	})
	p.MarkProcessing()
	p.Settle("NIP260718000003")

	if err := p.Return("account does not exist at receiving bank"); err != nil {
		t.Fatalf("expected no error on Return, got: %v", err)
	}
	if p.Status != aggregate.StatusReturned {
		t.Errorf("expected RETURNED, got %s", p.Status)
	}
}

func TestReturn_NotSettled_ReturnsError(t *testing.T) {
	p, _ := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-010",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 60000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678", CounterpartyBankCode: "000033",
	})

	err := p.Return("some reason")
	if err == nil {
		t.Fatal("expected error when returning a non-settled payment")
	}
}

func TestVersionIncrements(t *testing.T) {
	p, _ := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: uuid.New(), PaymentReference: "PAY-OUT-011",
		CustomerAccountID: custAcct, SuspenseAccountID: suspenseAcct,
		AmountKobo: 10000_00, Currency: money.NGN,
		CounterpartyAccountNumber: "3012345678", CounterpartyBankCode: "000033",
	})
	if p.Version() != 1 {
		t.Errorf("expected version 1, got %d", p.Version())
	}
	p.MarkProcessing()
	if p.Version() != 2 {
		t.Errorf("expected version 2, got %d", p.Version())
	}
	p.Settle("NIP260718000004")
	if p.Version() != 3 {
		t.Errorf("expected version 3, got %d", p.Version())
	}
}
