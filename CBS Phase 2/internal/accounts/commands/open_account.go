// Package commands contains all write-side command handlers for the accounts context.
package commands

import (
	"context"
	"fmt"

	"github.com/cbs/core/internal/accounts/aggregate"
	"github.com/cbs/core/internal/accounts/projections"
	"github.com/cbs/core/internal/accounts/repository"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/redis"
	"github.com/google/uuid"
)

// OpenAccountCommand holds the input for opening a new account.
type OpenAccountCommand struct {
	CustomerID      uuid.UUID `json:"customer_id"`
	ProductID       uuid.UUID `json:"product_id"`
	AccountType     string    `json:"account_type"`
	Currency        string    `json:"currency"`
	AccountLabel    string    `json:"account_label"`
	DailyDebitLimit *int64    `json:"daily_debit_limit"`
	SingleTxnLimit  *int64    `json:"single_txn_limit"`
	BalanceFloor    int64     `json:"balance_floor"`
	OpenedBy        uuid.UUID `json:"opened_by"`

	// Idempotency — client must provide this to prevent duplicates
	IdempotencyKey string `json:"-"` // from X-Idempotency-Key header
}

// OpenAccountResult is returned on successful account opening.
type OpenAccountResult struct {
	AccountID     uuid.UUID `json:"id"`
	AccountNumber string    `json:"account_number"`
}

// OpenAccountHandler orchestrates the OpenAccount command.
type OpenAccountHandler struct {
	repo        *repository.AccountRepository
	projection  *projections.AccountProjection
	numberGen   *repository.AccountNumberGenerator
	eligibility *repository.EligibilityChecker
	redis       *redis.Client
}

func NewOpenAccountHandler(
	repo *repository.AccountRepository,
	projection *projections.AccountProjection,
	numberGen *repository.AccountNumberGenerator,
	eligibility *repository.EligibilityChecker,
	rdb *redis.Client,
) *OpenAccountHandler {
	return &OpenAccountHandler{
		repo:        repo,
		projection:  projection,
		numberGen:   numberGen,
		eligibility: eligibility,
		redis:       rdb,
	}
}

// Handle executes the OpenAccount command.
// Flow: idempotency check → eligibility check → account number generation → aggregate → persist → project
func (h *OpenAccountHandler) Handle(ctx context.Context, cmd OpenAccountCommand) (*OpenAccountResult, error) {
	// ── Layer 1: Idempotency check (Redis) ────────────────────────────────
	if cmd.IdempotencyKey != "" {
		existing, err := h.redis.GetIdempotencyValue(ctx, "open-account:"+cmd.IdempotencyKey)
		if err != nil {
			return nil, fmt.Errorf("open account: idempotency check: %w", err)
		}
		if existing != "" {
			id, err := uuid.Parse(existing)
			if err != nil {
				return nil, fmt.Errorf("open account: parse cached id: %w", err)
			}
			account, err := h.projection.FindByID(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("open account: find cached account: %w", err)
			}
			return &OpenAccountResult{AccountID: account.ID, AccountNumber: account.AccountNumber}, nil
		}
	}

	// ── Eligibility: customer and product must exist and be in good standing ──
	customer, err := h.eligibility.GetCustomer(ctx, cmd.CustomerID)
	if err != nil {
		return nil, err
	}
	if customer.Status != "ACTIVE" {
		return nil, errors.New(errors.CodeValidation,
			fmt.Sprintf("customer %s is not active (status: %s)", cmd.CustomerID, customer.Status))
	}

	product, err := h.eligibility.GetProduct(ctx, cmd.ProductID)
	if err != nil {
		return nil, err
	}
	if product.Status != "ACTIVE" {
		return nil, errors.New(errors.CodeValidation,
			fmt.Sprintf("product %s is not active (status: %s)", cmd.ProductID, product.Status))
	}
	if customer.KYCTier < product.MinKYCTier {
		return nil, errors.New(errors.CodeKYCInsufficient,
			fmt.Sprintf("customer KYC tier %d is below product's required tier %d", customer.KYCTier, product.MinKYCTier))
	}

	currency := cmd.Currency
	if currency == "" {
		currency = product.Currency
	}

	// ── Generate account number ───────────────────────────────────────────
	accountNumber, err := h.numberGen.Next(ctx)
	if err != nil {
		return nil, fmt.Errorf("open account: generate account number: %w", err)
	}

	// ── Create aggregate (raises AccountOpened) ───────────────────────────
	accountID := uuid.New()
	account, err := aggregate.Open(aggregate.OpenAccountParams{
		ID:              accountID,
		AccountNumber:   accountNumber,
		CustomerID:      cmd.CustomerID,
		ProductID:       cmd.ProductID,
		AccountType:     aggregate.AccountType(cmd.AccountType),
		Currency:        currency,
		AccountLabel:    cmd.AccountLabel,
		DailyDebitLimit: cmd.DailyDebitLimit,
		SingleTxnLimit:  cmd.SingleTxnLimit,
		BalanceFloor:    cmd.BalanceFloor,
		OpenedBy:        cmd.OpenedBy,
	})
	if err != nil {
		return nil, err // domain validation errors propagate as-is
	}

	// ── Persist to EventStoreDB (source of truth) ─────────────────────────
	if err := h.repo.Save(ctx, account); err != nil {
		return nil, fmt.Errorf("open account: save to event store: %w", err)
	}

	// ── Project to PostgreSQL (read model) ────────────────────────────────
	opened := aggregate.AccountOpened{
		AccountNumber:   accountNumber,
		CustomerID:      cmd.CustomerID,
		ProductID:       cmd.ProductID,
		AccountType:     aggregate.AccountType(cmd.AccountType),
		Currency:        currency,
		AccountLabel:    cmd.AccountLabel,
		DailyDebitLimit: cmd.DailyDebitLimit,
		SingleTxnLimit:  cmd.SingleTxnLimit,
		BalanceFloor:    cmd.BalanceFloor,
		OpenedBy:        cmd.OpenedBy,
		OccurredAt:      account.OpenedAt,
	}
	opened.AggID = accountID

	if err := h.projection.OnAccountOpened(ctx, opened); err != nil {
		// Projection failure is non-fatal — EventStoreDB is the source of truth.
		// In production, this would emit a metric/alert.
		_ = err // TODO: log projection failure
	}

	// ── Store idempotency key ─────────────────────────────────────────────
	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "open-account:"+cmd.IdempotencyKey, accountID.String())
	}

	return &OpenAccountResult{AccountID: accountID, AccountNumber: accountNumber}, nil
}
