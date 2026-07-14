package commands

import (
	"context"
	"fmt"

	"github.com/cbs/core/internal/accounts/aggregate"
	"github.com/cbs/core/internal/accounts/projections"
	"github.com/cbs/core/internal/accounts/repository"
	"github.com/google/uuid"
)

// FreezeAccountCommand holds the input for freezing an account.
type FreezeAccountCommand struct {
	AccountID uuid.UUID `json:"-"`
	Reason    string    `json:"reason"`
}

// FreezeAccountHandler orchestrates the FreezeAccount command.
type FreezeAccountHandler struct {
	repo       *repository.AccountRepository
	projection *projections.AccountProjection
}

func NewFreezeAccountHandler(repo *repository.AccountRepository, proj *projections.AccountProjection) *FreezeAccountHandler {
	return &FreezeAccountHandler{repo: repo, projection: proj}
}

func (h *FreezeAccountHandler) Handle(ctx context.Context, cmd FreezeAccountCommand) error {
	account, err := h.repo.GetByID(ctx, cmd.AccountID)
	if err != nil {
		return err
	}
	if err := account.Freeze(cmd.Reason); err != nil {
		return err
	}
	if err := h.repo.Save(ctx, account); err != nil {
		return fmt.Errorf("freeze account: save: %w", err)
	}
	evt := aggregate.EvtAccountFrozen{Reason: cmd.Reason, OccurredAt: account.UpdatedAt}
	_ = h.projection.OnAccountFrozen(ctx, evt, cmd.AccountID)
	return nil
}

// UnfreezeAccountCommand holds the input for unfreezing an account.
type UnfreezeAccountCommand struct {
	AccountID uuid.UUID `json:"-"`
}

// UnfreezeAccountHandler orchestrates the UnfreezeAccount command.
type UnfreezeAccountHandler struct {
	repo       *repository.AccountRepository
	projection *projections.AccountProjection
}

func NewUnfreezeAccountHandler(repo *repository.AccountRepository, proj *projections.AccountProjection) *UnfreezeAccountHandler {
	return &UnfreezeAccountHandler{repo: repo, projection: proj}
}

func (h *UnfreezeAccountHandler) Handle(ctx context.Context, cmd UnfreezeAccountCommand) error {
	account, err := h.repo.GetByID(ctx, cmd.AccountID)
	if err != nil {
		return err
	}
	if err := account.Unfreeze(); err != nil {
		return err
	}
	if err := h.repo.Save(ctx, account); err != nil {
		return fmt.Errorf("unfreeze account: save: %w", err)
	}
	evt := aggregate.EvtAccountUnfrozen{OccurredAt: account.UpdatedAt}
	_ = h.projection.OnAccountUnfrozen(ctx, evt, cmd.AccountID)
	return nil
}
