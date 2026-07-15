package commands

import (
	"context"
	"fmt"

	"github.com/cbs/core/internal/products/aggregate"
	"github.com/cbs/core/internal/products/projections"
	"github.com/cbs/core/internal/products/repository"
	"github.com/google/uuid"
)

// ActivateProductCommand holds the input for reactivating a product.
type ActivateProductCommand struct {
	ProductID uuid.UUID `json:"-"`
}

// ActivateProductHandler orchestrates the ActivateProduct command.
type ActivateProductHandler struct {
	repo       *repository.ProductRepository
	projection *projections.ProductProjection
}

func NewActivateProductHandler(repo *repository.ProductRepository, proj *projections.ProductProjection) *ActivateProductHandler {
	return &ActivateProductHandler{repo: repo, projection: proj}
}

func (h *ActivateProductHandler) Handle(ctx context.Context, cmd ActivateProductCommand) error {
	product, err := h.repo.GetByID(ctx, cmd.ProductID)
	if err != nil {
		return err
	}
	if err := product.Activate(); err != nil {
		return err
	}
	if err := h.repo.Save(ctx, product); err != nil {
		return fmt.Errorf("activate product: save: %w", err)
	}
	evt := aggregate.ProductActivated{OccurredAt: product.UpdatedAt}
	_ = h.projection.OnProductActivated(ctx, evt, cmd.ProductID)
	return nil
}

// DeactivateProductCommand holds the input for deactivating a product.
type DeactivateProductCommand struct {
	ProductID uuid.UUID `json:"-"`
}

// DeactivateProductHandler orchestrates the DeactivateProduct command.
type DeactivateProductHandler struct {
	repo       *repository.ProductRepository
	projection *projections.ProductProjection
}

func NewDeactivateProductHandler(repo *repository.ProductRepository, proj *projections.ProductProjection) *DeactivateProductHandler {
	return &DeactivateProductHandler{repo: repo, projection: proj}
}

func (h *DeactivateProductHandler) Handle(ctx context.Context, cmd DeactivateProductCommand) error {
	product, err := h.repo.GetByID(ctx, cmd.ProductID)
	if err != nil {
		return err
	}
	if err := product.Deactivate(); err != nil {
		return err
	}
	if err := h.repo.Save(ctx, product); err != nil {
		return fmt.Errorf("deactivate product: save: %w", err)
	}
	evt := aggregate.ProductDeactivated{OccurredAt: product.UpdatedAt}
	_ = h.projection.OnProductDeactivated(ctx, evt, cmd.ProductID)
	return nil
}

// DiscontinueProductCommand holds the input for permanently retiring a product.
type DiscontinueProductCommand struct {
	ProductID uuid.UUID `json:"-"`
}

// DiscontinueProductHandler orchestrates the DiscontinueProduct command.
type DiscontinueProductHandler struct {
	repo       *repository.ProductRepository
	projection *projections.ProductProjection
}

func NewDiscontinueProductHandler(repo *repository.ProductRepository, proj *projections.ProductProjection) *DiscontinueProductHandler {
	return &DiscontinueProductHandler{repo: repo, projection: proj}
}

func (h *DiscontinueProductHandler) Handle(ctx context.Context, cmd DiscontinueProductCommand) error {
	product, err := h.repo.GetByID(ctx, cmd.ProductID)
	if err != nil {
		return err
	}
	if err := product.Discontinue(); err != nil {
		return err
	}
	if err := h.repo.Save(ctx, product); err != nil {
		return fmt.Errorf("discontinue product: save: %w", err)
	}
	evt := aggregate.EvtProductDiscontinued{OccurredAt: product.UpdatedAt}
	_ = h.projection.OnProductDiscontinued(ctx, evt, cmd.ProductID)
	return nil
}
