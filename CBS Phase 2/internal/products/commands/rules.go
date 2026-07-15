package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/cbs/core/internal/products/projections"
	"github.com/cbs/core/internal/products/repository"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/google/uuid"
)

// ── Interest rules ──────────────────────────────────────────────────────────

// AddInterestRuleCommand holds the input for attaching an interest rule to a product.
type AddInterestRuleCommand struct {
	ProductID         uuid.UUID `json:"-"`
	RuleName          string    `json:"rule_name"`
	RateType          string    `json:"rate_type"`
	AnnualRateBps     int       `json:"annual_rate_bps"`
	CalculationMethod string    `json:"calculation_method"`
	AccrualFrequency  string    `json:"accrual_frequency"`
	CreditFrequency   string    `json:"credit_frequency"`
	AppliesTo         string    `json:"applies_to"`
	MinBalanceKobo    int64     `json:"min_balance_kobo"`
	EffectiveFrom     string    `json:"effective_from"` // YYYY-MM-DD, defaults to today
}

// AddInterestRuleHandler orchestrates the AddInterestRule command.
type AddInterestRuleHandler struct {
	productProjection *projections.ProductProjection
	rules             *repository.RulesRepository
}

func NewAddInterestRuleHandler(productProjection *projections.ProductProjection, rules *repository.RulesRepository) *AddInterestRuleHandler {
	return &AddInterestRuleHandler{productProjection: productProjection, rules: rules}
}

func (h *AddInterestRuleHandler) Handle(ctx context.Context, cmd AddInterestRuleCommand) (*repository.InterestRule, error) {
	if _, err := h.productProjection.FindByID(ctx, cmd.ProductID); err != nil {
		return nil, err
	}

	effectiveFrom, err := parseEffectiveFrom(cmd.EffectiveFrom)
	if err != nil {
		return nil, err
	}

	params := repository.CreateInterestRuleParams{
		ProductID:         cmd.ProductID,
		RuleName:          cmd.RuleName,
		RateType:          cmd.RateType,
		AnnualRateBps:     cmd.AnnualRateBps,
		CalculationMethod: cmd.CalculationMethod,
		AccrualFrequency:  cmd.AccrualFrequency,
		CreditFrequency:   cmd.CreditFrequency,
		AppliesTo:         cmd.AppliesTo,
		MinBalanceKobo:    cmd.MinBalanceKobo,
		EffectiveFrom:     effectiveFrom,
	}
	if err := repository.ValidateInterestRule(params); err != nil {
		return nil, err
	}

	return h.rules.CreateInterestRule(ctx, params)
}

// RemoveInterestRuleCommand holds the input for retiring an interest rule.
type RemoveInterestRuleCommand struct {
	ProductID uuid.UUID
	RuleID    uuid.UUID
}

// RemoveInterestRuleHandler orchestrates the RemoveInterestRule command.
type RemoveInterestRuleHandler struct {
	rules *repository.RulesRepository
}

func NewRemoveInterestRuleHandler(rules *repository.RulesRepository) *RemoveInterestRuleHandler {
	return &RemoveInterestRuleHandler{rules: rules}
}

func (h *RemoveInterestRuleHandler) Handle(ctx context.Context, cmd RemoveInterestRuleCommand) error {
	return h.rules.DeactivateInterestRule(ctx, cmd.ProductID, cmd.RuleID)
}

// ── Fee rules ────────────────────────────────────────────────────────────────

// AddFeeRuleCommand holds the input for attaching a fee rule to a product.
type AddFeeRuleCommand struct {
	ProductID        uuid.UUID `json:"-"`
	FeeName          string    `json:"fee_name"`
	FeeCode          string    `json:"fee_code"`
	FeeType          string    `json:"fee_type"`
	TriggerEvent     string    `json:"trigger_event"`
	AmountKobo       *int64    `json:"amount_kobo"`
	RateBps          *int      `json:"rate_bps"`
	MinFeeKobo       *int64    `json:"min_fee_kobo"`
	MaxFeeKobo       *int64    `json:"max_fee_kobo"`
	WaiverMinBalance *int64    `json:"waiver_min_balance"`
	IsVatable        bool      `json:"is_vatable"`
	EffectiveFrom    string    `json:"effective_from"` // YYYY-MM-DD, defaults to today
}

// AddFeeRuleHandler orchestrates the AddFeeRule command.
type AddFeeRuleHandler struct {
	productProjection *projections.ProductProjection
	rules             *repository.RulesRepository
}

func NewAddFeeRuleHandler(productProjection *projections.ProductProjection, rules *repository.RulesRepository) *AddFeeRuleHandler {
	return &AddFeeRuleHandler{productProjection: productProjection, rules: rules}
}

func (h *AddFeeRuleHandler) Handle(ctx context.Context, cmd AddFeeRuleCommand) (*repository.FeeRule, error) {
	if _, err := h.productProjection.FindByID(ctx, cmd.ProductID); err != nil {
		return nil, err
	}

	effectiveFrom, err := parseEffectiveFrom(cmd.EffectiveFrom)
	if err != nil {
		return nil, err
	}

	params := repository.CreateFeeRuleParams{
		ProductID:        cmd.ProductID,
		FeeName:          cmd.FeeName,
		FeeCode:          cmd.FeeCode,
		FeeType:          cmd.FeeType,
		TriggerEvent:     cmd.TriggerEvent,
		AmountKobo:       cmd.AmountKobo,
		RateBps:          cmd.RateBps,
		MinFeeKobo:       cmd.MinFeeKobo,
		MaxFeeKobo:       cmd.MaxFeeKobo,
		WaiverMinBalance: cmd.WaiverMinBalance,
		IsVatable:        cmd.IsVatable,
		EffectiveFrom:    effectiveFrom,
	}
	if err := repository.ValidateFeeRule(params); err != nil {
		return nil, err
	}

	return h.rules.CreateFeeRule(ctx, params)
}

// RemoveFeeRuleCommand holds the input for retiring a fee rule.
type RemoveFeeRuleCommand struct {
	ProductID uuid.UUID
	RuleID    uuid.UUID
}

// RemoveFeeRuleHandler orchestrates the RemoveFeeRule command.
type RemoveFeeRuleHandler struct {
	rules *repository.RulesRepository
}

func NewRemoveFeeRuleHandler(rules *repository.RulesRepository) *RemoveFeeRuleHandler {
	return &RemoveFeeRuleHandler{rules: rules}
}

func (h *RemoveFeeRuleHandler) Handle(ctx context.Context, cmd RemoveFeeRuleCommand) error {
	return h.rules.DeactivateFeeRule(ctx, cmd.ProductID, cmd.RuleID)
}

// ── Shared ───────────────────────────────────────────────────────────────────

func parseEffectiveFrom(s string) (time.Time, error) {
	if s == "" {
		return time.Now().UTC().Truncate(24 * time.Hour), nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, errors.New(errors.CodeValidation, fmt.Sprintf("effective_from must be YYYY-MM-DD: %s", s))
	}
	return t, nil
}
