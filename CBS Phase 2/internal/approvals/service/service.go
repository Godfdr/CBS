package service

import (
	"context"
	"fmt"
	"time"

	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/auth"
	"github.com/google/uuid"
)

// Repository is the persistence port for pending approvals and sign-offs.
type Repository interface {
	Create(ctx context.Context, a *PendingApproval) error
	FindByID(ctx context.Context, id uuid.UUID) (*PendingApproval, error)
	ListPending(ctx context.Context, branchID *uuid.UUID, limit, offset int) ([]PendingApproval, int, error)
	ListSignoffs(ctx context.Context, approvalID uuid.UUID) ([]Signoff, error)
	CountApprovalsFor(ctx context.Context, approvalID uuid.UUID) (int, error)
	HasDecision(ctx context.Context, approvalID, approverID uuid.UUID) (bool, error)
	AddSignoff(ctx context.Context, s *Signoff) error
	MarkApproved(ctx context.Context, id, resultingTxnID uuid.UUID) error
	MarkRejected(ctx context.Context, id uuid.UUID) error
	MarkFailed(ctx context.Context, id uuid.UUID, reason string) error
}

// Service orchestrates the maker-checker workflow.
type Service struct {
	repo      Repository
	rbac      *auth.Registry
	executors map[string]Executor
}

func NewService(repo Repository, rbac *auth.Registry) *Service {
	return &Service{repo: repo, rbac: rbac, executors: make(map[string]Executor)}
}

// RegisterExecutor wires up how a transaction_type is re-run once approved.
// Called from cmd/server (the composition root) so this package never needs
// to import the transactions/payments packages.
func (s *Service) RegisterExecutor(transactionType string, exec Executor) {
	s.executors[transactionType] = exec
}

// Submit creates a pending approval for a transaction that exceeded its
// initiator's solo ceiling. required_approvals is 2 (dual control) once the
// amount exceeds the branch-level solo ceiling (branch_manager in
// auth.role_limits) — matching "branch manager can approve solo up to X;
// above that needs a second approver" — otherwise 1.
func (s *Service) Submit(ctx context.Context, req SubmitRequest) (*PendingApproval, error) {
	required := 1
	if dualThreshold, ok := s.rbac.SoloLimitKobo(auth.RoleBranchManager); ok && dualThreshold != nil && req.AmountKobo > *dualThreshold {
		required = 2
	}

	a := &PendingApproval{
		ID:                uuid.New(),
		TransactionType:   req.TransactionType,
		AmountKobo:        req.AmountKobo,
		Currency:          req.Currency,
		CommandPayload:    req.CommandPayload,
		InitiatedBy:       req.InitiatedBy,
		InitiatorRole:     req.InitiatorRole,
		BranchID:          req.BranchID,
		Narration:         req.Narration,
		Reference:         req.Reference,
		RequiredApprovals: required,
		Status:            StatusPending,
		CreatedAt:         time.Now().UTC(),
	}
	if err := s.repo.Create(ctx, a); err != nil {
		return nil, fmt.Errorf("approvals: submit: %w", err)
	}
	return a, nil
}

// ListPending returns pending approvals visible to the viewer. Roles scoped
// to "own_branch" (auth.role_limits.view_scope) only see their own branch's
// queue; "all_branches" roles (head_of_operations, executive, system) see
// everything.
func (s *Service) ListPending(ctx context.Context, viewerRole auth.Role, viewerBranch *uuid.UUID, limit, offset int) ([]PendingApproval, int, error) {
	var branchFilter *uuid.UUID
	if s.rbac.ViewScope(viewerRole) == "own_branch" {
		branchFilter = viewerBranch
	}
	return s.repo.ListPending(ctx, branchFilter, limit, offset)
}

// Get returns a single pending approval by ID, with its recorded sign-offs.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*PendingApproval, []Signoff, error) {
	a, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	signoffs, err := s.repo.ListSignoffs(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return a, signoffs, nil
}

// Approve records a checker's sign-off. Once enough sign-offs are collected
// (required_approvals), the original command is executed via the registered
// Executor and the approval is marked APPROVED (or FAILED, if execution
// fails — e.g. the balance moved while this was pending).
func (s *Service) Approve(ctx context.Context, approvalID, approverID uuid.UUID, approverRole auth.Role, comment string) (*PendingApproval, error) {
	a, err := s.repo.FindByID(ctx, approvalID)
	if err != nil {
		return nil, err
	}
	if a.Status != StatusPending {
		return nil, errors.New(errors.CodeValidation, fmt.Sprintf("approval is already %s", a.Status))
	}
	if a.InitiatedBy == approverID {
		return nil, errors.New(errors.CodeForbidden, "you cannot approve a transaction you initiated yourself")
	}
	if !s.rbac.CanApprove(approverRole) {
		return nil, errors.New(errors.CodeForbidden, fmt.Sprintf("role %s is not permitted to approve transactions", approverRole))
	}
	// Only enforced for single-approval requests — a dual-control sign-off is
	// one of two required checks, not a solo clearance, so an individual
	// approver's own ceiling doesn't have to cover the full amount there.
	if a.RequiredApprovals == 1 {
		if limit, ok := s.rbac.SoloLimitKobo(approverRole); ok && limit != nil && a.AmountKobo > *limit {
			return nil, errors.New(errors.CodeLimitExceeded, "amount exceeds your approval ceiling")
		}
	}
	already, err := s.repo.HasDecision(ctx, approvalID, approverID)
	if err != nil {
		return nil, err
	}
	if already {
		return nil, errors.New(errors.CodeValidation, "you have already recorded a decision on this approval")
	}

	if err := s.repo.AddSignoff(ctx, &Signoff{
		ID: uuid.New(), ApprovalID: approvalID, ApproverID: approverID,
		ApproverRole: approverRole, Decision: "APPROVE", Comment: comment, DecidedAt: time.Now().UTC(),
	}); err != nil {
		return nil, fmt.Errorf("approvals: record signoff: %w", err)
	}

	count, err := s.repo.CountApprovalsFor(ctx, approvalID)
	if err != nil {
		return nil, err
	}
	if count < a.RequiredApprovals {
		return s.repo.FindByID(ctx, approvalID)
	}

	exec, ok := s.executors[a.TransactionType]
	if !ok {
		return nil, fmt.Errorf("approvals: no executor registered for transaction type %s", a.TransactionType)
	}
	resultingID, execErr := exec(ctx, a.CommandPayload)
	if execErr != nil {
		_ = s.repo.MarkFailed(ctx, approvalID, execErr.Error())
		return nil, fmt.Errorf("approval cleared but execution failed: %w", execErr)
	}
	if err := s.repo.MarkApproved(ctx, approvalID, resultingID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, approvalID)
}

// Reject records a checker's rejection. A single rejection is final — it
// does not require the other required sign-off to also decide.
func (s *Service) Reject(ctx context.Context, approvalID, approverID uuid.UUID, approverRole auth.Role, comment string) (*PendingApproval, error) {
	a, err := s.repo.FindByID(ctx, approvalID)
	if err != nil {
		return nil, err
	}
	if a.Status != StatusPending {
		return nil, errors.New(errors.CodeValidation, fmt.Sprintf("approval is already %s", a.Status))
	}
	if !s.rbac.CanApprove(approverRole) {
		return nil, errors.New(errors.CodeForbidden, fmt.Sprintf("role %s is not permitted to reject transactions", approverRole))
	}
	if err := s.repo.AddSignoff(ctx, &Signoff{
		ID: uuid.New(), ApprovalID: approvalID, ApproverID: approverID,
		ApproverRole: approverRole, Decision: "REJECT", Comment: comment, DecidedAt: time.Now().UTC(),
	}); err != nil {
		return nil, fmt.Errorf("approvals: record signoff: %w", err)
	}
	if err := s.repo.MarkRejected(ctx, approvalID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, approvalID)
}
