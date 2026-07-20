// Package commands contains all write-side command handlers for the ledger context.
package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cbs/core/internal/ledger/aggregate"
	"github.com/cbs/core/internal/ledger/projections"
	"github.com/cbs/core/internal/ledger/repository"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/cbs/core/pkg/ledgerfeed"
	"github.com/cbs/core/pkg/redis"
	"github.com/google/uuid"
)

// PostEntryCommand holds the input for posting a balanced debit/credit entry pair.
type PostEntryCommand struct {
	TransactionID   uuid.UUID `json:"transaction_id"`
	DebitAccountID  uuid.UUID `json:"debit_account_id"`
	CreditAccountID uuid.UUID `json:"credit_account_id"`
	AmountKobo      int64     `json:"amount_kobo"`
	Currency        string    `json:"currency"`
	ValueDate       time.Time `json:"value_date"`
	Description     string    `json:"description"`
	Reference       string    `json:"reference"`
	EntryCode       string    `json:"entry_code"`
	PostedBy        uuid.UUID `json:"posted_by"`

	// Idempotency — client must provide this to prevent duplicates
	IdempotencyKey string `json:"-"` // from X-Idempotency-Key header
}

// PostEntryResult is returned on successful entry posting.
type PostEntryResult struct {
	DebitEntryID  uuid.UUID `json:"debit_entry_id"`
	CreditEntryID uuid.UUID `json:"credit_entry_id"`
}

// PostEntryHandler orchestrates the PostEntry command.
type PostEntryHandler struct {
	repo       *repository.EntryRepository
	projection *projections.EntryProjection
	redis      *redis.Client
}

func NewPostEntryHandler(
	repo *repository.EntryRepository,
	projection *projections.EntryProjection,
	rdb *redis.Client,
) *PostEntryHandler {
	return &PostEntryHandler{repo: repo, projection: projection, redis: rdb}
}

// Handle executes the PostEntry command.
// Flow: idempotency check → build balanced entry pair → persist both → project both
func (h *PostEntryHandler) Handle(ctx context.Context, cmd PostEntryCommand) (*PostEntryResult, error) {
	// ── Layer 1: Idempotency check (Redis) ────────────────────────────────
	if cmd.IdempotencyKey != "" {
		existing, err := h.redis.GetIdempotencyValue(ctx, "post-entry:"+cmd.IdempotencyKey)
		if err != nil {
			return nil, fmt.Errorf("post entry: idempotency check: %w", err)
		}
		if existing != "" {
			debitID, creditID, err := parsePairIDs(existing)
			if err != nil {
				return nil, fmt.Errorf("post entry: parse cached ids: %w", err)
			}
			return &PostEntryResult{DebitEntryID: debitID, CreditEntryID: creditID}, nil
		}
	}

	amount, err := money.New(cmd.AmountKobo, money.Currency(cmd.Currency))
	if err != nil {
		return nil, errors.New(errors.CodeValidation, err.Error())
	}

	debitID, creditID := uuid.New(), uuid.New()
	pair, err := aggregate.NewEntryPair(
		aggregate.NewEntryParams{
			ID:            debitID,
			TransactionID: cmd.TransactionID,
			AccountID:     cmd.DebitAccountID,
			Direction:     aggregate.Debit,
			Amount:        amount,
			ValueDate:     cmd.ValueDate,
			Description:   cmd.Description,
			Reference:     cmd.Reference,
			EntryCode:     cmd.EntryCode,
			PostedBy:      cmd.PostedBy,
		},
		aggregate.NewEntryParams{
			ID:            creditID,
			TransactionID: cmd.TransactionID,
			AccountID:     cmd.CreditAccountID,
			Direction:     aggregate.Credit,
			Amount:        amount,
			ValueDate:     cmd.ValueDate,
			Description:   cmd.Description,
			Reference:     cmd.Reference,
			EntryCode:     cmd.EntryCode,
			PostedBy:      cmd.PostedBy,
		},
	)
	if err != nil {
		return nil, err // domain validation errors propagate as-is (e.g. imbalanced entries)
	}

	// Capture the posted events before Save() clears each aggregate's pending events.
	debitEvt := pair.Debit.PendingEvents()[0].(aggregate.EntryPosted)
	creditEvt := pair.Credit.PendingEvents()[0].(aggregate.EntryPosted)

	// ── Persist to EventStoreDB (source of truth) ─────────────────────────
	if err := h.repo.Save(ctx, pair.Debit); err != nil {
		return nil, fmt.Errorf("post entry: save debit: %w", err)
	}
	if err := h.repo.Save(ctx, pair.Credit); err != nil {
		return nil, fmt.Errorf("post entry: save credit: %w", err)
	}

	// ── Project to PostgreSQL (read model) ────────────────────────────────
	// Projection failure is non-fatal — EventStoreDB is the source of truth.
	// In production, this would emit a metric/alert.
	if err := h.projection.OnEntryPosted(ctx, debitEvt); err != nil {
		_ = err // TODO: log projection failure
	}
	if err := h.projection.OnEntryPosted(ctx, creditEvt); err != nil {
		_ = err // TODO: log projection failure
	}

	// ── Store idempotency key ─────────────────────────────────────────────
	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "post-entry:"+cmd.IdempotencyKey, formatPairIDs(debitID, creditID))
	}

	return &PostEntryResult{DebitEntryID: debitID, CreditEntryID: creditID}, nil
}

// SettleEntryCommand holds the input for settling a pending ledger entry.
type SettleEntryCommand struct {
	EntryID uuid.UUID `json:"-"` // from URL param
}

// SettleEntryHandler orchestrates the SettleEntry command.
type SettleEntryHandler struct {
	repo       *repository.EntryRepository
	projection *projections.EntryProjection
	feed       *ledgerfeed.Hub // broadcasts to the Phase 8 dashboard's live feed
}

func NewSettleEntryHandler(repo *repository.EntryRepository, proj *projections.EntryProjection, feed *ledgerfeed.Hub) *SettleEntryHandler {
	return &SettleEntryHandler{repo: repo, projection: proj, feed: feed}
}

// Handle executes the SettleEntry command.
func (h *SettleEntryHandler) Handle(ctx context.Context, cmd SettleEntryCommand) error {
	entry, err := h.repo.GetByID(ctx, cmd.EntryID)
	if err != nil {
		return err
	}

	if err := entry.Settle(); err != nil {
		return err
	}
	settledEvt := entry.PendingEvents()[0].(aggregate.EntrySettled_)

	if err := h.repo.Save(ctx, entry); err != nil {
		return fmt.Errorf("settle entry: save: %w", err)
	}

	_ = h.projection.OnEntrySettled(ctx, settledEvt)

	if h.feed != nil {
		payload, err := json.Marshal(ledgerfeed.EntryEvent{
			Type:          "entry_settled",
			ID:            entry.ID(),
			TransactionID: entry.TransactionID,
			AccountID:     entry.AccountID,
			Direction:     string(entry.Direction),
			AmountKobo:    entry.Amount.Kobo(),
			Currency:      string(entry.Amount.Currency()),
			EntryCode:     entry.EntryCode,
			Description:   entry.Description,
			SettledAt:     settledEvt.OccurredAt,
		})
		if err == nil {
			h.feed.Broadcast(payload)
		}
	}

	return nil
}

// ── Idempotency cache encoding ──────────────────────────────────────────────

func formatPairIDs(debitID, creditID uuid.UUID) string {
	return debitID.String() + "," + creditID.String()
}

func parsePairIDs(s string) (debitID, creditID uuid.UUID, err error) {
	parts := strings.SplitN(s, ",", 2)
	if len(parts) != 2 {
		return uuid.Nil, uuid.Nil, fmt.Errorf("malformed cached pair ids: %q", s)
	}
	debitID, err = uuid.Parse(parts[0])
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	creditID, err = uuid.Parse(parts[1])
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return debitID, creditID, nil
}
