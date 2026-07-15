package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
)

// RulesRepository provides plain relational CRUD for a product's interest
// and fee rules. Unlike the Product aggregate itself, these child tables
// are not event-sourced (products.interest_rules / products.fee_rules carry
// no version or event_stream_id column) — they are managed directly.
type RulesRepository struct {
	db *postgres.Pool
}

func NewRulesRepository(db *postgres.Pool) *RulesRepository {
	return &RulesRepository{db: db}
}

// ── Interest rules ──────────────────────────────────────────────────────────

type InterestRule struct {
	ID                uuid.UUID  `json:"id"`
	ProductID         uuid.UUID  `json:"product_id"`
	RuleName          string     `json:"rule_name"`
	RateType          string     `json:"rate_type"`
	AnnualRateBps     int        `json:"annual_rate_bps"`
	CalculationMethod string     `json:"calculation_method"`
	AccrualFrequency  string     `json:"accrual_frequency"`
	CreditFrequency   string     `json:"credit_frequency"`
	AppliesTo         string     `json:"applies_to"`
	MinBalanceKobo    int64      `json:"min_balance_kobo"`
	EffectiveFrom     time.Time  `json:"effective_from"`
	EffectiveTo       *time.Time `json:"effective_to,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

type CreateInterestRuleParams struct {
	ProductID         uuid.UUID
	RuleName          string
	RateType          string
	AnnualRateBps     int
	CalculationMethod string
	AccrualFrequency  string
	CreditFrequency   string
	AppliesTo         string
	MinBalanceKobo    int64
	EffectiveFrom     time.Time
}

func (r *RulesRepository) CreateInterestRule(ctx context.Context, p CreateInterestRuleParams) (*InterestRule, error) {
	rule := &InterestRule{ID: uuid.New()}
	query := `
		INSERT INTO products.interest_rules (
			id, product_id, rule_name, rate_type, annual_rate_bps,
			calculation_method, accrual_frequency, credit_frequency, applies_to,
			min_balance_kobo, effective_from
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, product_id, rule_name, rate_type, annual_rate_bps,
			calculation_method, accrual_frequency, credit_frequency, applies_to,
			min_balance_kobo, effective_from, effective_to, created_at`

	err := r.db.QueryRow(ctx, query,
		rule.ID, p.ProductID, p.RuleName, p.RateType, p.AnnualRateBps,
		p.CalculationMethod, p.AccrualFrequency, p.CreditFrequency, p.AppliesTo,
		p.MinBalanceKobo, p.EffectiveFrom,
	).Scan(
		&rule.ID, &rule.ProductID, &rule.RuleName, &rule.RateType, &rule.AnnualRateBps,
		&rule.CalculationMethod, &rule.AccrualFrequency, &rule.CreditFrequency, &rule.AppliesTo,
		&rule.MinBalanceKobo, &rule.EffectiveFrom, &rule.EffectiveTo, &rule.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("rules repository: create interest rule: %w", err)
	}
	return rule, nil
}

func (r *RulesRepository) ListInterestRules(ctx context.Context, productID uuid.UUID) ([]*InterestRule, error) {
	query := `
		SELECT id, product_id, rule_name, rate_type, annual_rate_bps,
			calculation_method, accrual_frequency, credit_frequency, applies_to,
			min_balance_kobo, effective_from, effective_to, created_at
		FROM products.interest_rules
		WHERE product_id = $1
		ORDER BY effective_from DESC`

	rows, err := r.db.Query(ctx, query, productID)
	if err != nil {
		return nil, fmt.Errorf("rules repository: list interest rules: %w", err)
	}
	defer rows.Close()

	var rules []*InterestRule
	for rows.Next() {
		var rule InterestRule
		if err := rows.Scan(
			&rule.ID, &rule.ProductID, &rule.RuleName, &rule.RateType, &rule.AnnualRateBps,
			&rule.CalculationMethod, &rule.AccrualFrequency, &rule.CreditFrequency, &rule.AppliesTo,
			&rule.MinBalanceKobo, &rule.EffectiveFrom, &rule.EffectiveTo, &rule.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("rules repository: scan interest rule: %w", err)
		}
		rules = append(rules, &rule)
	}
	return rules, nil
}

// DeactivateInterestRule soft-deletes a rule by closing its effective range —
// preserving history rather than hard-deleting an audit record.
func (r *RulesRepository) DeactivateInterestRule(ctx context.Context, productID, ruleID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE products.interest_rules
		SET effective_to = CURRENT_DATE
		WHERE id = $1 AND product_id = $2 AND effective_to IS NULL`,
		ruleID, productID)
	if err != nil {
		return fmt.Errorf("rules repository: deactivate interest rule: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New(errors.CodeNotFound, fmt.Sprintf("active interest rule %s not found for product %s", ruleID, productID))
	}
	return nil
}

// ── Fee rules ────────────────────────────────────────────────────────────────

type FeeRule struct {
	ID               uuid.UUID  `json:"id"`
	ProductID        uuid.UUID  `json:"product_id"`
	FeeName          string     `json:"fee_name"`
	FeeCode          string     `json:"fee_code"`
	FeeType          string     `json:"fee_type"`
	TriggerEvent     string     `json:"trigger_event"`
	AmountKobo       *int64     `json:"amount_kobo,omitempty"`
	RateBps          *int       `json:"rate_bps,omitempty"`
	MinFeeKobo       *int64     `json:"min_fee_kobo,omitempty"`
	MaxFeeKobo       *int64     `json:"max_fee_kobo,omitempty"`
	WaiverMinBalance *int64     `json:"waiver_min_balance,omitempty"`
	IsVatable        bool       `json:"is_vatable"`
	EffectiveFrom    time.Time  `json:"effective_from"`
	EffectiveTo      *time.Time `json:"effective_to,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

type CreateFeeRuleParams struct {
	ProductID        uuid.UUID
	FeeName          string
	FeeCode          string
	FeeType          string
	TriggerEvent     string
	AmountKobo       *int64
	RateBps          *int
	MinFeeKobo       *int64
	MaxFeeKobo       *int64
	WaiverMinBalance *int64
	IsVatable        bool
	EffectiveFrom    time.Time
}

func (r *RulesRepository) CreateFeeRule(ctx context.Context, p CreateFeeRuleParams) (*FeeRule, error) {
	rule := &FeeRule{ID: uuid.New()}
	query := `
		INSERT INTO products.fee_rules (
			id, product_id, fee_name, fee_code, fee_type, trigger_event,
			amount_kobo, rate_bps, min_fee_kobo, max_fee_kobo, waiver_min_balance,
			is_vatable, effective_from
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, product_id, fee_name, fee_code, fee_type, trigger_event,
			amount_kobo, rate_bps, min_fee_kobo, max_fee_kobo, waiver_min_balance,
			is_vatable, effective_from, effective_to, created_at`

	err := r.db.QueryRow(ctx, query,
		rule.ID, p.ProductID, p.FeeName, p.FeeCode, p.FeeType, p.TriggerEvent,
		p.AmountKobo, p.RateBps, p.MinFeeKobo, p.MaxFeeKobo, p.WaiverMinBalance,
		p.IsVatable, p.EffectiveFrom,
	).Scan(
		&rule.ID, &rule.ProductID, &rule.FeeName, &rule.FeeCode, &rule.FeeType, &rule.TriggerEvent,
		&rule.AmountKobo, &rule.RateBps, &rule.MinFeeKobo, &rule.MaxFeeKobo, &rule.WaiverMinBalance,
		&rule.IsVatable, &rule.EffectiveFrom, &rule.EffectiveTo, &rule.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("rules repository: create fee rule: %w", err)
	}
	return rule, nil
}

func (r *RulesRepository) ListFeeRules(ctx context.Context, productID uuid.UUID) ([]*FeeRule, error) {
	query := `
		SELECT id, product_id, fee_name, fee_code, fee_type, trigger_event,
			amount_kobo, rate_bps, min_fee_kobo, max_fee_kobo, waiver_min_balance,
			is_vatable, effective_from, effective_to, created_at
		FROM products.fee_rules
		WHERE product_id = $1
		ORDER BY effective_from DESC`

	rows, err := r.db.Query(ctx, query, productID)
	if err != nil {
		return nil, fmt.Errorf("rules repository: list fee rules: %w", err)
	}
	defer rows.Close()

	var rules []*FeeRule
	for rows.Next() {
		var rule FeeRule
		if err := rows.Scan(
			&rule.ID, &rule.ProductID, &rule.FeeName, &rule.FeeCode, &rule.FeeType, &rule.TriggerEvent,
			&rule.AmountKobo, &rule.RateBps, &rule.MinFeeKobo, &rule.MaxFeeKobo, &rule.WaiverMinBalance,
			&rule.IsVatable, &rule.EffectiveFrom, &rule.EffectiveTo, &rule.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("rules repository: scan fee rule: %w", err)
		}
		rules = append(rules, &rule)
	}
	return rules, nil
}

// DeactivateFeeRule soft-deletes a rule by closing its effective range.
func (r *RulesRepository) DeactivateFeeRule(ctx context.Context, productID, ruleID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE products.fee_rules
		SET effective_to = CURRENT_DATE
		WHERE id = $1 AND product_id = $2 AND effective_to IS NULL`,
		ruleID, productID)
	if err != nil {
		return fmt.Errorf("rules repository: deactivate fee rule: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New(errors.CodeNotFound, fmt.Sprintf("active fee rule %s not found for product %s", ruleID, productID))
	}
	return nil
}

// ── Validation helpers (mirror CHECK constraints in 001_initial_schema.sql) ──

var validRateTypes = map[string]bool{"FIXED": true, "TIERED": true, "VARIABLE": true}
var validCalculationMethods = map[string]bool{"SIMPLE": true, "COMPOUND": true}
var validAccrualFrequencies = map[string]bool{"DAILY": true, "MONTHLY": true, "QUARTERLY": true, "ANNUALLY": true}
var validCreditFrequencies = map[string]bool{"MONTHLY": true, "QUARTERLY": true, "ANNUALLY": true, "AT_MATURITY": true}
var validAppliesTo = map[string]bool{"CREDIT": true, "DEBIT": true}
var validFeeTypes = map[string]bool{"FLAT": true, "PERCENTAGE": true, "TIERED": true}
var validTriggerEvents = map[string]bool{
	"MONTHLY": true, "PER_DEBIT": true, "PER_CREDIT": true, "PER_TRANSFER": true,
	"ON_OPEN": true, "ON_CLOSE": true, "ANNUAL": true,
}

// ValidateInterestRule checks an interest rule's enum fields against the schema's CHECK constraints.
func ValidateInterestRule(p CreateInterestRuleParams) error {
	if p.RuleName == "" {
		return errors.New(errors.CodeValidation, "rule name is required")
	}
	if !validRateTypes[p.RateType] {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid rate type: %s", p.RateType))
	}
	if !validCalculationMethods[p.CalculationMethod] {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid calculation method: %s", p.CalculationMethod))
	}
	if !validAccrualFrequencies[p.AccrualFrequency] {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid accrual frequency: %s", p.AccrualFrequency))
	}
	if !validCreditFrequencies[p.CreditFrequency] {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid credit frequency: %s", p.CreditFrequency))
	}
	if !validAppliesTo[p.AppliesTo] {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid applies_to: %s", p.AppliesTo))
	}
	if p.MinBalanceKobo < 0 {
		return errors.New(errors.CodeValidation, "min balance cannot be negative")
	}
	return nil
}

// ValidateFeeRule checks a fee rule's enum fields against the schema's CHECK constraints.
func ValidateFeeRule(p CreateFeeRuleParams) error {
	if p.FeeName == "" {
		return errors.New(errors.CodeValidation, "fee name is required")
	}
	if p.FeeCode == "" {
		return errors.New(errors.CodeValidation, "fee code is required")
	}
	if !validFeeTypes[p.FeeType] {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid fee type: %s", p.FeeType))
	}
	if !validTriggerEvents[p.TriggerEvent] {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid trigger event: %s", p.TriggerEvent))
	}
	return nil
}
