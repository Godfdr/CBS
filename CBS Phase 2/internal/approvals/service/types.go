// Package service implements the maker-checker approval workflow: when a
// transaction exceeds its initiator's solo approval ceiling (auth.Registry),
// it is queued here instead of posting immediately, and executes only once
// enough checkers have signed off.
package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/cbs/core/pkg/auth"
	"github.com/google/uuid"
)

// Status is the lifecycle state of a pending approval.
type Status string

const (
	StatusPending  Status = "PENDING"
	StatusApproved Status = "APPROVED"
	StatusRejected Status = "REJECTED"
	StatusFailed   Status = "FAILED" // approved, but execution failed (e.g. balance moved in the interim)
)

// PendingApproval is a transaction that exceeded its initiator's solo
// ceiling and is waiting on one or more checkers to sign off.
type PendingApproval struct {
	ID                     uuid.UUID       `json:"id"`
	TransactionType        string          `json:"transaction_type"` // TRANSFER | DEPOSIT | WITHDRAWAL | SEND_PAYMENT | RECEIVE_PAYMENT
	AmountKobo             int64           `json:"amount_kobo"`
	Currency               string          `json:"currency"`
	CommandPayload         json.RawMessage `json:"command_payload"`
	InitiatedBy            uuid.UUID       `json:"initiated_by"`
	InitiatorRole          auth.Role       `json:"initiator_role"`
	BranchID               *uuid.UUID      `json:"branch_id,omitempty"`
	Narration              string          `json:"narration,omitempty"`
	Reference              string          `json:"reference,omitempty"`
	RequiredApprovals      int             `json:"required_approvals"`
	Status                 Status          `json:"status"`
	ResultingTransactionID *uuid.UUID      `json:"resulting_transaction_id,omitempty"`
	FailureReason          string          `json:"failure_reason,omitempty"`
	CreatedAt              time.Time       `json:"created_at"`
	DecidedAt              *time.Time      `json:"decided_at,omitempty"`
}

// Signoff is a single checker's decision on a PendingApproval.
type Signoff struct {
	ID           uuid.UUID `json:"id"`
	ApprovalID   uuid.UUID `json:"approval_id"`
	ApproverID   uuid.UUID `json:"approver_id"`
	ApproverRole auth.Role `json:"approver_role"`
	Decision     string    `json:"decision"` // APPROVE | REJECT
	Comment      string    `json:"comment,omitempty"`
	DecidedAt    time.Time `json:"decided_at"`
}

// SubmitRequest is what a transaction/payment handler passes when an amount
// exceeds the initiator's solo approval ceiling.
type SubmitRequest struct {
	TransactionType string
	AmountKobo      int64
	Currency        string
	CommandPayload  json.RawMessage
	InitiatedBy     uuid.UUID
	InitiatorRole   auth.Role
	BranchID        *uuid.UUID
	Narration       string
	Reference       string
}

// Executor re-runs the original command once an approval clears (all
// required sign-offs collected), returning the resulting transaction/payment
// ID. Registered per transaction type by the composition root (cmd/server)
// to avoid this package importing the transactions/payments packages.
type Executor func(ctx context.Context, payload json.RawMessage) (resultingID uuid.UUID, err error)
