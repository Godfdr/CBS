package commands

import (
	"context"
	"fmt"

	"github.com/cbs/core/internal/accounts/aggregate"
	"github.com/cbs/core/internal/accounts/projections"
	"github.com/cbs/core/internal/accounts/repository"
	"github.com/google/uuid"
)

// UpdateLimitsCommand holds the input for changing an account's transaction limits.
type UpdateLimitsCommand struct {
	AccountID       uuid.UUID `json:"-"`
	DailyDebitLimit *int64    `json:"daily_debit_limit"`
	SingleTxnLimit  *int64    `json:"single_txn_limit"`
}

// UpdateLimitsHandler orchestrates the UpdateLimits command.
type UpdateLimitsHandler struct {
	repo       *repository.AccountRepository
	projection *projections.AccountProjection
}

func NewUpdateLimitsHandler(repo *repository.AccountRepository, proj *projections.AccountProjection) *UpdateLimitsHandler {
	return &UpdateLimitsHandler{repo: repo, projection: proj}
}

func (h *UpdateLimitsHandler) Handle(ctx context.Context, cmd UpdateLimitsCommand) error {
	account, err := h.repo.GetByID(ctx, cmd.AccountID)
	if err != nil {
		return err
	}
	if err := account.UpdateLimits(cmd.DailyDebitLimit, cmd.SingleTxnLimit); err != nil {
		return err
	}
	if err := h.repo.Save(ctx, account); err != nil {
		return fmt.Errorf("update limits: save: %w", err)
	}
	evt := aggregate.AccountLimitsUpdated{
		DailyDebitLimit: cmd.DailyDebitLimit,
		SingleTxnLimit:  cmd.SingleTxnLimit,
		OccurredAt:      account.UpdatedAt,
	}
	_ = h.projection.OnLimitsUpdated(ctx, evt, cmd.AccountID)
	return nil
}
