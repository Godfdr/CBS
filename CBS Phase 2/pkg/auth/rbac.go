package auth

import (
	"context"
	"fmt"

	"github.com/cbs/core/pkg/postgres"
)

// RoleLimits is the maker/checker capability and solo-approval ceiling for
// a single role, mirroring one row of auth.role_limits.
type RoleLimits struct {
	Role                  Role
	CanInitiate           bool
	CanApprove            bool
	SoloApprovalLimitKobo *int64 // nil = unlimited; 0 = no solo posting rights at all
	ViewScope             string // "own_branch" | "all_branches"
	Description           string
}

// Registry is an in-memory, read-only snapshot of auth.role_limits, loaded
// once at server startup. Role capabilities rarely change and are consulted
// on every transaction/approval decision, so this avoids a DB round-trip per
// request. Changing a role_limits row takes effect on the next restart.
type Registry struct {
	limits map[Role]RoleLimits
}

// LoadRegistry reads all rows from auth.role_limits into memory.
func LoadRegistry(ctx context.Context, db *postgres.Pool) (*Registry, error) {
	rows, err := db.Query(ctx, `
		SELECT role, can_initiate, can_approve, solo_approval_limit_kobo, view_scope, description
		FROM auth.role_limits`)
	if err != nil {
		return nil, fmt.Errorf("rbac: load role_limits: %w", err)
	}
	defer rows.Close()

	limits := make(map[Role]RoleLimits)
	for rows.Next() {
		var rl RoleLimits
		var role string
		if err := rows.Scan(&role, &rl.CanInitiate, &rl.CanApprove, &rl.SoloApprovalLimitKobo, &rl.ViewScope, &rl.Description); err != nil {
			return nil, fmt.Errorf("rbac: scan role_limits row: %w", err)
		}
		rl.Role = Role(role)
		limits[rl.Role] = rl
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rbac: iterate role_limits: %w", err)
	}
	if len(limits) == 0 {
		return nil, fmt.Errorf("rbac: auth.role_limits is empty — has migration 005 been applied?")
	}
	return &Registry{limits: limits}, nil
}

// Get returns the RoleLimits for a role, or false if the role is unknown.
func (r *Registry) Get(role Role) (RoleLimits, bool) {
	rl, ok := r.limits[role]
	return rl, ok
}

// CanInitiate reports whether role may initiate (maker) a transaction at all.
func (r *Registry) CanInitiate(role Role) bool {
	rl, ok := r.limits[role]
	return ok && rl.CanInitiate
}

// CanApprove reports whether role may act as a checker at all.
func (r *Registry) CanApprove(role Role) bool {
	rl, ok := r.limits[role]
	return ok && rl.CanApprove
}

// SoloLimitKobo returns role's solo approval ceiling in kobo, and whether
// the role has one. A nil *int64 with ok=true means unlimited.
func (r *Registry) SoloLimitKobo(role Role) (limit *int64, ok bool) {
	rl, found := r.limits[role]
	if !found {
		return nil, false
	}
	return rl.SoloApprovalLimitKobo, true
}

// WithinSoloLimit reports whether amountKobo may be posted solo by role,
// i.e. role can initiate and amountKobo does not exceed its solo ceiling
// (nil ceiling means unlimited).
func (r *Registry) WithinSoloLimit(role Role, amountKobo int64) bool {
	rl, ok := r.limits[role]
	if !ok || !rl.CanInitiate {
		return false
	}
	if rl.SoloApprovalLimitKobo == nil {
		return true
	}
	return amountKobo <= *rl.SoloApprovalLimitKobo
}

// ViewScope returns role's data visibility scope ("own_branch" or
// "all_branches"), defaulting to "own_branch" for unknown roles.
func (r *Registry) ViewScope(role Role) string {
	rl, ok := r.limits[role]
	if !ok {
		return "own_branch"
	}
	return rl.ViewScope
}
