package commands

import (
	"context"
	"fmt"

	"github.com/cbs/core/internal/ledger/aggregate"
	"github.com/cbs/core/internal/ledger/projections"
	"github.com/cbs/core/internal/ledger/repository"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/google/uuid"
)

// ReverseEntryCommand holds the input for reversing a settled entry pair.
// EntryID may be either entry of the original debit/credit pair — both are
// reversed together, since reversing only one side would unbalance the ledger.
type ReverseEntryCommand struct {
	EntryID    uuid.UUID `json:"-"`
	Reason     string    `json:"reason"`
	ReversedBy uuid.UUID `json:"reversed_by"`
}

// ReverseEntryResult is returned on successful reversal.
type ReverseEntryResult struct {
	OriginalDebitID  uuid.UUID `json:"original_debit_id"`
	OriginalCreditID uuid.UUID `json:"original_credit_id"`
	ReversalDebitID  uuid.UUID `json:"reversal_debit_id"`
	ReversalCreditID uuid.UUID `json:"reversal_credit_id"`
}

// ReverseEntryHandler orchestrates the ReverseEntry command.
type ReverseEntryHandler struct {
	repo       *repository.EntryRepository
	projection *projections.EntryProjection
}

func NewReverseEntryHandler(repo *repository.EntryRepository, proj *projections.EntryProjection) *ReverseEntryHandler {
	return &ReverseEntryHandler{repo: repo, projection: proj}
}

// Handle executes the ReverseEntry command.
// Flow: find the original pair by transaction → validate both are settled →
// mark both REVERSED → post a new (unsettled) audit-trail pair referencing them.
func (h *ReverseEntryHandler) Handle(ctx context.Context, cmd ReverseEntryCommand) (*ReverseEntryResult, error) {
	anchor, err := h.projection.FindByID(ctx, cmd.EntryID)
	if err != nil {
		return nil, err
	}

	pairRows, err := h.projection.ListByTransaction(ctx, anchor.TransactionID)
	if err != nil {
		return nil, fmt.Errorf("reverse entry: list by transaction: %w", err)
	}

	var debitRow, creditRow *projections.EntryReadModel
	for _, row := range pairRows {
		if row.IsReversal {
			continue
		}
		switch aggregate.Direction(row.Direction) {
		case aggregate.Debit:
			debitRow = row
		case aggregate.Credit:
			creditRow = row
		}
	}
	if debitRow == nil || creditRow == nil {
		return nil, errors.New(errors.CodeValidation,
			fmt.Sprintf("transaction %s does not have a complete debit/credit pair to reverse", anchor.TransactionID))
	}
	if debitRow.Status != "SETTLED" || creditRow.Status != "SETTLED" {
		return nil, errors.New(errors.CodeValidation,
			fmt.Sprintf("both entries must be SETTLED to reverse (debit: %s, credit: %s)", debitRow.Status, creditRow.Status))
	}

	debitEntry, err := h.repo.GetByID(ctx, debitRow.ID)
	if err != nil {
		return nil, err
	}
	creditEntry, err := h.repo.GetByID(ctx, creditRow.ID)
	if err != nil {
		return nil, err
	}

	reversalDebitID, reversalCreditID := uuid.New(), uuid.New()

	// ── Mark both originals REVERSED — this is what removes them from the
	// SETTLED-only balance/trial-balance views. ─────────────────────────────
	if err := debitEntry.Reverse(reversalCreditID); err != nil {
		return nil, err
	}
	if err := creditEntry.Reverse(reversalDebitID); err != nil {
		return nil, err
	}
	// Captured before Save() clears each aggregate's pending events.
	debitReversedEvt := debitEntry.PendingEvents()[len(debitEntry.PendingEvents())-1].(aggregate.EntryReversed_)
	creditReversedEvt := creditEntry.PendingEvents()[len(creditEntry.PendingEvents())-1].(aggregate.EntryReversed_)

	if err := h.repo.Save(ctx, debitEntry); err != nil {
		return nil, fmt.Errorf("reverse entry: save reversed debit: %w", err)
	}
	if err := h.repo.Save(ctx, creditEntry); err != nil {
		return nil, fmt.Errorf("reverse entry: save reversed credit: %w", err)
	}

	amount, err := money.New(debitRow.AmountKobo, money.Currency(debitRow.Currency))
	if err != nil {
		return nil, fmt.Errorf("reverse entry: rebuild amount: %w", err)
	}

	// ── Post the audit-trail pair — same accounts, flipped directions,
	// intentionally left PENDING (never settled; see LedgerEntry.Settle). ──
	newPair, err := aggregate.NewEntryPair(
		aggregate.NewEntryParams{
			ID:            reversalDebitID,
			TransactionID: anchor.TransactionID,
			AccountID:     creditRow.AccountID,
			Direction:     aggregate.Debit,
			Amount:        amount,
			ValueDate:     debitRow.ValueDate,
			Description:   "Reversal: " + cmd.Reason,
			Reference:     debitRow.ID.String(),
			EntryCode:     derefStr(debitRow.EntryCode),
			PostedBy:      cmd.ReversedBy,
			IsReversal:    true,
			ReversalOf:    &debitRow.ID,
		},
		aggregate.NewEntryParams{
			ID:            reversalCreditID,
			TransactionID: anchor.TransactionID,
			AccountID:     debitRow.AccountID,
			Direction:     aggregate.Credit,
			Amount:        amount,
			ValueDate:     creditRow.ValueDate,
			Description:   "Reversal: " + cmd.Reason,
			Reference:     creditRow.ID.String(),
			EntryCode:     derefStr(creditRow.EntryCode),
			PostedBy:      cmd.ReversedBy,
			IsReversal:    true,
			ReversalOf:    &creditRow.ID,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("reverse entry: build reversal pair: %w", err)
	}

	reversalDebitEvt := newPair.Debit.PendingEvents()[0].(aggregate.EntryPosted)
	reversalCreditEvt := newPair.Credit.PendingEvents()[0].(aggregate.EntryPosted)

	if err := h.repo.Save(ctx, newPair.Debit); err != nil {
		return nil, fmt.Errorf("reverse entry: save reversal debit: %w", err)
	}
	if err := h.repo.Save(ctx, newPair.Credit); err != nil {
		return nil, fmt.Errorf("reverse entry: save reversal credit: %w", err)
	}

	// ── Project (non-fatal — EventStoreDB is the source of truth) ─────────
	_ = h.projection.OnEntryReversed(ctx, debitReversedEvt)
	_ = h.projection.OnEntryReversed(ctx, creditReversedEvt)
	_ = h.projection.OnEntryPosted(ctx, reversalDebitEvt)
	_ = h.projection.OnEntryPosted(ctx, reversalCreditEvt)

	return &ReverseEntryResult{
		OriginalDebitID:  debitRow.ID,
		OriginalCreditID: creditRow.ID,
		ReversalDebitID:  reversalDebitID,
		ReversalCreditID: reversalCreditID,
	}, nil
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
