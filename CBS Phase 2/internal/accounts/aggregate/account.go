// Package aggregate contains the Account aggregate.
package aggregate

import (
	"fmt"
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/google/uuid"
)

// AccountType classifies an account for double-entry purposes.
type AccountType string

const (
	Asset     AccountType = "ASSET"
	Liability AccountType = "LIABILITY"
	Income    AccountType = "INCOME"
	Expense   AccountType = "EXPENSE"
	Equity    AccountType = "EQUITY"
	System    AccountType = "SYSTEM"
)

func (t AccountType) Valid() bool {
	switch t {
	case Asset, Liability, Income, Expense, Equity, System:
		return true
	default:
		return false
	}
}

// AccountStatus represents the lifecycle state of an account.
type AccountStatus string

const (
	AccountActive            AccountStatus = "ACTIVE"
	AccountFrozen            AccountStatus = "FROZEN"
	AccountDormant           AccountStatus = "DORMANT"
	AccountClosed            AccountStatus = "CLOSED"
	AccountPendingActivation AccountStatus = "PENDING_ACTIVATION"
)

// Account is the aggregate governing an account's lifecycle (open, freeze, limits).
// Balances are never stored here — they are always derived from settled ledger entries.
type Account struct {
	domain.AggregateRoot

	AccountNumber string
	CustomerID    uuid.UUID
	ProductID     uuid.UUID
	AccountType   AccountType
	Currency      string
	AccountLabel  string
	Status        AccountStatus

	DailyDebitLimit *int64
	SingleTxnLimit  *int64
	BalanceFloor    int64
	BalanceCeiling  *int64

	OpenedBy  uuid.UUID
	OpenedAt  time.Time
	UpdatedAt time.Time
}

// OpenAccountParams holds the data required to open a new account.
type OpenAccountParams struct {
	ID              uuid.UUID
	AccountNumber   string
	CustomerID      uuid.UUID
	ProductID       uuid.UUID
	AccountType     AccountType
	Currency        string
	AccountLabel    string
	DailyDebitLimit *int64
	SingleTxnLimit  *int64
	BalanceFloor    int64
	BalanceCeiling  *int64
	OpenedBy        uuid.UUID
}

// Open creates a new Account, raising AccountOpened.
func Open(p OpenAccountParams) (*Account, error) {
	if err := validateOpen(p); err != nil {
		return nil, err
	}

	a := &Account{}
	a.SetID(p.ID)

	evt := AccountOpened{
		BaseEvent:       domain.BaseEvent{AggID: p.ID},
		AccountNumber:   p.AccountNumber,
		CustomerID:      p.CustomerID,
		ProductID:       p.ProductID,
		AccountType:     p.AccountType,
		Currency:        p.Currency,
		AccountLabel:    p.AccountLabel,
		DailyDebitLimit: p.DailyDebitLimit,
		SingleTxnLimit:  p.SingleTxnLimit,
		BalanceFloor:    p.BalanceFloor,
		BalanceCeiling:  p.BalanceCeiling,
		OpenedBy:        p.OpenedBy,
		OccurredAt:      time.Now().UTC(),
	}

	a.apply(evt)
	a.RaiseEvent(evt)
	return a, nil
}

// Freeze marks the account as FROZEN — no debits/credits may post while frozen.
func (a *Account) Freeze(reason string) error {
	if a.Status == AccountFrozen {
		return errors.New(errors.CodeValidation, "account is already frozen")
	}
	if a.Status == AccountClosed {
		return errors.New(errors.CodeAccountClosed, "cannot freeze a closed account")
	}

	evt := EvtAccountFrozen{
		BaseEvent:  domain.BaseEvent{AggID: a.ID()},
		Reason:     reason,
		OccurredAt: time.Now().UTC(),
	}
	a.apply(evt)
	a.RaiseEvent(evt)
	return nil
}

// Unfreeze reinstates an ACTIVE status on a previously frozen account.
func (a *Account) Unfreeze() error {
	if a.Status != AccountFrozen {
		return errors.New(errors.CodeValidation, "account is not frozen")
	}

	evt := EvtAccountUnfrozen{
		BaseEvent:  domain.BaseEvent{AggID: a.ID()},
		OccurredAt: time.Now().UTC(),
	}
	a.apply(evt)
	a.RaiseEvent(evt)
	return nil
}

// UpdateLimits changes the per-account daily debit / single transaction limits.
func (a *Account) UpdateLimits(dailyDebitLimit, singleTxnLimit *int64) error {
	if a.Status == AccountClosed {
		return errors.New(errors.CodeAccountClosed, "cannot update limits on a closed account")
	}

	evt := AccountLimitsUpdated{
		BaseEvent:       domain.BaseEvent{AggID: a.ID()},
		DailyDebitLimit: dailyDebitLimit,
		SingleTxnLimit:  singleTxnLimit,
		OccurredAt:      time.Now().UTC(),
	}
	a.apply(evt)
	a.RaiseEvent(evt)
	return nil
}

// Apply reconstitutes state from events (called by the repository when replaying a stream).
func (a *Account) Apply(evt domain.Event) { a.apply(evt) }

func (a *Account) apply(evt domain.Event) {
	switch e := evt.(type) {
	case AccountOpened:
		a.onAccountOpened(e)
	case EvtAccountFrozen:
		a.onAccountFrozen(e)
	case EvtAccountUnfrozen:
		a.onAccountUnfrozen(e)
	case AccountLimitsUpdated:
		a.onLimitsUpdated(e)
	}
}

func (a *Account) onAccountOpened(e AccountOpened) {
	a.SetID(e.AggID)
	a.AccountNumber = e.AccountNumber
	a.CustomerID = e.CustomerID
	a.ProductID = e.ProductID
	a.AccountType = e.AccountType
	a.Currency = e.Currency
	a.AccountLabel = e.AccountLabel
	a.Status = AccountActive
	a.DailyDebitLimit = e.DailyDebitLimit
	a.SingleTxnLimit = e.SingleTxnLimit
	a.BalanceFloor = e.BalanceFloor
	a.BalanceCeiling = e.BalanceCeiling
	a.OpenedBy = e.OpenedBy
	a.OpenedAt = e.OccurredAt
	a.UpdatedAt = e.OccurredAt
}

func (a *Account) onAccountFrozen(e EvtAccountFrozen) {
	a.Status = AccountFrozen
	a.UpdatedAt = e.OccurredAt
}

func (a *Account) onAccountUnfrozen(e EvtAccountUnfrozen) {
	a.Status = AccountActive
	a.UpdatedAt = e.OccurredAt
}

func (a *Account) onLimitsUpdated(e AccountLimitsUpdated) {
	a.DailyDebitLimit = e.DailyDebitLimit
	a.SingleTxnLimit = e.SingleTxnLimit
	a.UpdatedAt = e.OccurredAt
}

func validateOpen(p OpenAccountParams) error {
	if p.ID == uuid.Nil {
		return errors.New(errors.CodeValidation, "account ID is required")
	}
	if p.AccountNumber == "" {
		return errors.New(errors.CodeValidation, "account number is required")
	}
	if p.CustomerID == uuid.Nil {
		return errors.New(errors.CodeValidation, "customer ID is required")
	}
	if p.ProductID == uuid.Nil {
		return errors.New(errors.CodeValidation, "product ID is required")
	}
	if !p.AccountType.Valid() {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid account type: %s", p.AccountType))
	}
	if p.Currency == "" {
		return errors.New(errors.CodeValidation, "currency is required")
	}
	if p.BalanceFloor < 0 {
		return errors.New(errors.CodeValidation, "balance floor cannot be negative")
	}
	return nil
}
