// Package repository is the Postgres persistence layer for the maker-checker
// approval workflow. Unlike most CBS bounded contexts, approvals has no
// EventStoreDB aggregate — it's a workflow/queue, not a ledger-adjacent
// entity, so a direct Postgres CRUD layer (the same pattern used by
// pkg/reconciliation and pkg/audit) is enough.
package repository

import (
	"context"
	stderrors "errors"
	"fmt"

	"github.com/cbs/core/internal/approvals/service"
	cbserrors "github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/auth"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Repository struct {
	db *postgres.Pool
}

func NewRepository(db *postgres.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, a *service.PendingApproval) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO approvals.pending_approvals
			(id, transaction_type, amount_kobo, currency, command_payload, initiated_by,
			 initiator_role, branch_id, narration, reference, required_approvals, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		a.ID, a.TransactionType, a.AmountKobo, a.Currency, a.CommandPayload, a.InitiatedBy,
		string(a.InitiatorRole), a.BranchID, a.Narration, a.Reference, a.RequiredApprovals,
		string(a.Status), a.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("approvals repo: create: %w", err)
	}
	return nil
}

func (r *Repository) FindByID(ctx context.Context, id uuid.UUID) (*service.PendingApproval, error) {
	var a service.PendingApproval
	var role, status string
	err := r.db.QueryRow(ctx, `
		SELECT id, transaction_type, amount_kobo, currency, command_payload, initiated_by,
		       initiator_role, branch_id, COALESCE(narration, ''), COALESCE(reference, ''), required_approvals, status,
		       resulting_transaction_id, COALESCE(failure_reason, ''), created_at, decided_at
		FROM approvals.pending_approvals WHERE id = $1`, id,
	).Scan(&a.ID, &a.TransactionType, &a.AmountKobo, &a.Currency, &a.CommandPayload, &a.InitiatedBy,
		&role, &a.BranchID, &a.Narration, &a.Reference, &a.RequiredApprovals, &status,
		&a.ResultingTransactionID, &a.FailureReason, &a.CreatedAt, &a.DecidedAt)
	if stderrors.Is(err, pgx.ErrNoRows) {
		return nil, cbserrors.New(cbserrors.CodeNotFound, "pending approval not found")
	}
	if err != nil {
		return nil, fmt.Errorf("approvals repo: find by id: %w", err)
	}
	a.InitiatorRole = auth.Role(role)
	a.Status = service.Status(status)
	return &a, nil
}

func (r *Repository) ListPending(ctx context.Context, branchID *uuid.UUID, limit, offset int) ([]service.PendingApproval, int, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, transaction_type, amount_kobo, currency, command_payload, initiated_by,
		       initiator_role, branch_id, COALESCE(narration, ''), COALESCE(reference, ''), required_approvals, status,
		       resulting_transaction_id, COALESCE(failure_reason, ''), created_at, decided_at
		FROM approvals.pending_approvals
		WHERE status = 'PENDING' AND ($1::uuid IS NULL OR branch_id = $1)
		ORDER BY created_at ASC
		LIMIT $2 OFFSET $3`, branchID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("approvals repo: list pending: %w", err)
	}
	defer rows.Close()

	var out []service.PendingApproval
	for rows.Next() {
		var a service.PendingApproval
		var role, status string
		if err := rows.Scan(&a.ID, &a.TransactionType, &a.AmountKobo, &a.Currency, &a.CommandPayload, &a.InitiatedBy,
			&role, &a.BranchID, &a.Narration, &a.Reference, &a.RequiredApprovals, &status,
			&a.ResultingTransactionID, &a.FailureReason, &a.CreatedAt, &a.DecidedAt); err != nil {
			return nil, 0, fmt.Errorf("approvals repo: scan pending row: %w", err)
		}
		a.InitiatorRole = auth.Role(role)
		a.Status = service.Status(status)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("approvals repo: iterate pending: %w", err)
	}

	var total int
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM approvals.pending_approvals
		WHERE status = 'PENDING' AND ($1::uuid IS NULL OR branch_id = $1)`, branchID,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("approvals repo: count pending: %w", err)
	}

	return out, total, nil
}

func (r *Repository) ListSignoffs(ctx context.Context, approvalID uuid.UUID) ([]service.Signoff, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, approval_id, approver_id, approver_role, decision, comment, decided_at
		FROM approvals.approval_signoffs WHERE approval_id = $1 ORDER BY decided_at ASC`, approvalID)
	if err != nil {
		return nil, fmt.Errorf("approvals repo: list signoffs: %w", err)
	}
	defer rows.Close()

	var out []service.Signoff
	for rows.Next() {
		var s service.Signoff
		var role string
		var comment *string
		if err := rows.Scan(&s.ID, &s.ApprovalID, &s.ApproverID, &role, &s.Decision, &comment, &s.DecidedAt); err != nil {
			return nil, fmt.Errorf("approvals repo: scan signoff row: %w", err)
		}
		s.ApproverRole = auth.Role(role)
		if comment != nil {
			s.Comment = *comment
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) CountApprovalsFor(ctx context.Context, approvalID uuid.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM approvals.approval_signoffs
		WHERE approval_id = $1 AND decision = 'APPROVE'`, approvalID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("approvals repo: count approvals: %w", err)
	}
	return n, nil
}

func (r *Repository) HasDecision(ctx context.Context, approvalID, approverID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM approvals.approval_signoffs WHERE approval_id = $1 AND approver_id = $2)`,
		approvalID, approverID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("approvals repo: has decision: %w", err)
	}
	return exists, nil
}

func (r *Repository) AddSignoff(ctx context.Context, s *service.Signoff) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO approvals.approval_signoffs (id, approval_id, approver_id, approver_role, decision, comment, decided_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		s.ID, s.ApprovalID, s.ApproverID, string(s.ApproverRole), s.Decision, s.Comment, s.DecidedAt,
	)
	var pgErr *pgconn.PgError
	if stderrors.As(err, &pgErr) && pgErr.Code == "23505" {
		return cbserrors.New(cbserrors.CodeValidation, "you have already recorded a decision on this approval")
	}
	if err != nil {
		return fmt.Errorf("approvals repo: add signoff: %w", err)
	}
	return nil
}

func (r *Repository) MarkApproved(ctx context.Context, id, resultingTxnID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE approvals.pending_approvals SET status = 'APPROVED', resulting_transaction_id = $2, decided_at = NOW()
		WHERE id = $1`, id, resultingTxnID)
	if err != nil {
		return fmt.Errorf("approvals repo: mark approved: %w", err)
	}
	return nil
}

func (r *Repository) MarkRejected(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE approvals.pending_approvals SET status = 'REJECTED', decided_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("approvals repo: mark rejected: %w", err)
	}
	return nil
}

func (r *Repository) MarkFailed(ctx context.Context, id uuid.UUID, reason string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE approvals.pending_approvals SET status = 'FAILED', failure_reason = $2, decided_at = NOW()
		WHERE id = $1`, id, reason)
	if err != nil {
		return fmt.Errorf("approvals repo: mark failed: %w", err)
	}
	return nil
}
