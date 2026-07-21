// Package commands contains Phase 7 payment command handlers.
// Simulates interbank settlement using nostro/vostro suspense accounts —
// the same mechanics a real NIP/RTGS integration uses, without live rails.
package commands

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	accountsprojections "github.com/cbs/core/internal/accounts/projections"
	approvalservice "github.com/cbs/core/internal/approvals/service"
	ledgercommands "github.com/cbs/core/internal/ledger/commands"
	"github.com/cbs/core/internal/payments/aggregate"
	"github.com/cbs/core/internal/payments/projections"
	"github.com/cbs/core/internal/payments/repository"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/cbs/core/pkg/audit"
	"github.com/cbs/core/pkg/auth"
	"github.com/cbs/core/pkg/outbox"
	"github.com/cbs/core/pkg/redis"
	"github.com/google/uuid"
)

// ── Outbound payment ─────────────────────────────────────────────────────────

// SendPaymentCommand holds the input for an outbound interbank payment.
type SendPaymentCommand struct {
	IdempotencyKey            string
	CustomerAccountID         uuid.UUID
	NostroAccountID           uuid.UUID // our nostro suspense account for this rail
	AmountKobo                int64
	Currency                  money.Currency
	CounterpartyAccountNumber string
	CounterpartyBankCode      string
	CounterpartyBankName      string
	CounterpartyName          string
	Narration                 string
	InitiatedBy               uuid.UUID
	InitiatorRole             auth.Role
	InitiatorBranchID         *uuid.UUID
	RequestID                 string
}

// SendPaymentResult is returned when an outbound payment is instructed, or
// queued for maker-checker approval instead.
type SendPaymentResult struct {
	PaymentID           uuid.UUID  `json:"payment_id,omitempty"`
	ApprovalID          *uuid.UUID `json:"approval_id,omitempty"`
	PaymentReference    string     `json:"payment_reference,omitempty"`
	Status              string     `json:"status"`
	SettlementReference string     `json:"settlement_reference,omitempty"`
	AmountKobo          int64      `json:"amount_kobo"`
	AmountNaira         float64    `json:"amount_naira"`
}

// SendPaymentHandler orchestrates outbound interbank payments.
type SendPaymentHandler struct {
	repo         *repository.PaymentRepository
	projection   *projections.PaymentProjection
	accountProj  *accountsprojections.AccountProjection
	postEntry    *ledgercommands.PostEntryHandler
	settleEntry  *ledgercommands.SettleEntryHandler
	outboxWriter *outbox.Writer
	auditLogger  *audit.Logger
	redis        *redis.Client
	rbac         *auth.Registry
	approvals    *approvalservice.Service
}

func NewSendPaymentHandler(
	repo *repository.PaymentRepository,
	proj *projections.PaymentProjection,
	accountProj *accountsprojections.AccountProjection,
	postEntry *ledgercommands.PostEntryHandler,
	settleEntry *ledgercommands.SettleEntryHandler,
	outboxWriter *outbox.Writer,
	auditLogger *audit.Logger,
	rdb *redis.Client,
	rbac *auth.Registry,
	approvals *approvalservice.Service,
) *SendPaymentHandler {
	return &SendPaymentHandler{
		repo: repo, projection: proj, accountProj: accountProj,
		postEntry: postEntry, settleEntry: settleEntry,
		outboxWriter: outboxWriter, auditLogger: auditLogger, redis: rdb,
		rbac: rbac, approvals: approvals,
	}
}

// Handle executes the outbound payment flow, or queues it for maker-checker
// approval if the amount exceeds the initiator's solo ceiling:
//
//	validate → debit customer / credit nostro (ledger) → mark processing →
//	simulate rail latency → settle with generated reference → outbox → audit
func (h *SendPaymentHandler) Handle(ctx context.Context, cmd SendPaymentCommand) (*SendPaymentResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if err := sanitiseSend(&cmd); err != nil {
		return nil, err
	}

	// Idempotency check
	if cached, err := h.redis.GetIdempotencyValue(ctx, "payment-send:"+cmd.IdempotencyKey); err == nil && cached != "" {
		paymentID, _ := uuid.Parse(cached)
		if p, err := h.projection.FindByID(ctx, paymentID); err == nil {
			return toSendResult(p), nil
		}
	}

	if !h.rbac.WithinSoloLimit(cmd.InitiatorRole, cmd.AmountKobo) {
		return h.submitForApproval(ctx, cmd)
	}

	return h.processAndSettle(ctx, cmd)
}

// ExecuteApproved re-runs the outbound payment once a checker has signed off.
func (h *SendPaymentHandler) ExecuteApproved(ctx context.Context, cmd SendPaymentCommand) (*SendPaymentResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return h.processAndSettle(ctx, cmd)
}

func (h *SendPaymentHandler) processAndSettle(ctx context.Context, cmd SendPaymentCommand) (*SendPaymentResult, error) {
	// Distributed lock on customer account — acquired BEFORE the balance/limit
	// checks below, so they run against a consistent view rather than one that
	// can go stale before the checked account is actually debited.
	lockToken := uuid.New().String()
	lockKey := fmt.Sprintf("account-debit:%s", cmd.CustomerAccountID)
	acquired, err := h.redis.AcquireLock(ctx, lockKey, lockToken, 30*time.Second)
	if err != nil || !acquired {
		return nil, errors.New(errors.CodeOptimisticLock, "another transaction is in progress — retry")
	}
	defer h.redis.ReleaseLock(ctx, lockKey, lockToken) //nolint:errcheck

	// Validate customer account
	custAcct, err := h.accountProj.FindByID(ctx, cmd.CustomerAccountID)
	if err != nil {
		return nil, err
	}
	if custAcct.Status != "ACTIVE" {
		return nil, errors.New(errors.CodeAccountFrozen,
			fmt.Sprintf("account is %s and cannot send payments", custAcct.Status))
	}
	if custAcct.Currency != string(cmd.Currency) {
		return nil, errors.New(errors.CodeCurrencyMismatch, "currency mismatch")
	}

	// Balance check
	bal, err := h.accountProj.GetBalance(ctx, cmd.CustomerAccountID)
	if err != nil {
		return nil, fmt.Errorf("send payment: get balance: %w", err)
	}
	available := bal.BalanceKobo - custAcct.BalanceFloor
	if available < cmd.AmountKobo {
		if available < 0 {
			available = 0
		}
		return nil, errors.New(errors.CodeInsufficientFunds,
			fmt.Sprintf("insufficient balance: available ₦%.2f, required ₦%.2f",
				float64(available)/100, float64(cmd.AmountKobo)/100))
	}

	// Single transaction limit
	if custAcct.SingleTxnLimit != nil && cmd.AmountKobo > *custAcct.SingleTxnLimit {
		return nil, errors.New(errors.CodeLimitExceeded,
			fmt.Sprintf("amount exceeds single transaction limit of ₦%.2f",
				float64(*custAcct.SingleTxnLimit)/100))
	}

	// Create Payment aggregate
	paymentID := uuid.New()
	paymentRef := fmt.Sprintf("PAY-OUT-%s", paymentID.String()[:8])

	pay, err := aggregate.InstructOutbound(aggregate.InstructOutboundParams{
		ID: paymentID, PaymentReference: paymentRef,
		CustomerAccountID: cmd.CustomerAccountID, SuspenseAccountID: cmd.NostroAccountID,
		AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		CounterpartyAccountNumber: cmd.CounterpartyAccountNumber,
		CounterpartyBankCode:      cmd.CounterpartyBankCode,
		CounterpartyBankName:      cmd.CounterpartyBankName,
		CounterpartyName:          cmd.CounterpartyName,
		RailType:                  aggregate.RailNIPSimulated,
	})
	if err != nil {
		return nil, err
	}

	if err := h.repo.Save(ctx, pay); err != nil {
		return nil, fmt.Errorf("send payment: save instructed: %w", err)
	}
	_ = h.projection.OnPaymentInstructed(ctx, paymentID, aggregate.PaymentInstructed{
		PaymentReference: paymentRef, Direction: aggregate.Outbound, RailType: aggregate.RailNIPSimulated,
		AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		CustomerAccountID: cmd.CustomerAccountID, SuspenseAccountID: cmd.NostroAccountID,
		CounterpartyAccountNumber: cmd.CounterpartyAccountNumber, CounterpartyBankCode: cmd.CounterpartyBankCode,
		CounterpartyBankName: cmd.CounterpartyBankName, CounterpartyName: cmd.CounterpartyName,
		OccurredAt: pay.InstructedAt,
	})

	// Mark processing
	if err := pay.MarkProcessing(); err != nil {
		return nil, fmt.Errorf("send payment: mark processing: %w", err)
	}
	if err := h.repo.Save(ctx, pay); err != nil {
		return nil, fmt.Errorf("send payment: save processing: %w", err)
	}
	_ = h.projection.OnPaymentProcessing(ctx, paymentID, time.Now().UTC())

	// Post ledger entries: DEBIT customer account, CREDIT nostro suspense
	// (money leaves the customer, we now owe it to the counterparty bank via nostro)
	today := time.Now().UTC()
	entryResult, entryErr := h.postEntry.Handle(ctx, ledgercommands.PostEntryCommand{
		TransactionID:   paymentID,
		DebitAccountID:  cmd.CustomerAccountID,
		CreditAccountID: cmd.NostroAccountID,
		AmountKobo:      cmd.AmountKobo,
		Currency:        string(cmd.Currency),
		ValueDate:       today,
		Description:     cmd.Narration,
		Reference:       paymentRef,
		EntryCode:       "PAYMENT_OUTBOUND",
		PostedBy:        cmd.InitiatedBy,
		IdempotencyKey:  paymentID.String() + ":entries",
	})
	if entryErr != nil {
		_ = pay.Fail(entryErr.Error(), "LEDGER_POST_ERROR")
		_ = h.repo.Save(ctx, pay)
		_ = h.projection.OnPaymentFailed(ctx, paymentID, entryErr.Error(), "LEDGER_POST_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "payment failed during ledger posting", entryErr)
	}
	// Fatal on failure: the entries stay PENDING (invisible to balance views) if
	// settlement fails, so claiming SETTLED here would misrepresent money that
	// never actually moved.
	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: entryResult.DebitEntryID}); err != nil {
		_ = pay.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, pay)
		_ = h.projection.OnPaymentFailed(ctx, paymentID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "payment failed while settling debit entry", err)
	}
	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: entryResult.CreditEntryID}); err != nil {
		_ = pay.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, pay)
		_ = h.projection.OnPaymentFailed(ctx, paymentID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "payment failed while settling credit entry", err)
	}

	// ── Simulate rail latency (real NIP typically takes 1-5 seconds) ──────
	simulateRailLatency()

	// Generate a settlement reference mimicking a real NIP session ID format
	settlementRef := generateSettlementReference()

	if err := pay.Settle(settlementRef); err != nil {
		return nil, fmt.Errorf("send payment: settle: %w", err)
	}
	settledAt := time.Now().UTC()
	if err := h.repo.Save(ctx, pay); err != nil {
		return nil, fmt.Errorf("send payment: save settled payment: %w", err)
	}
	_ = h.projection.OnPaymentSettled(ctx, paymentID, settlementRef, settledAt)

	// Outbox event
	_ = h.outboxWriter.Write(ctx, paymentID.String(), "PaymentSettled", "cbs.payments.events",
		map[string]interface{}{
			"event_type": "PaymentSettled", "direction": "OUTBOUND",
			"payment_id": paymentID.String(), "payment_reference": paymentRef,
			"settlement_reference": settlementRef, "amount_kobo": cmd.AmountKobo,
			"counterparty_bank": cmd.CounterpartyBankName, "settled_at": settledAt.Format(time.RFC3339),
		})

	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "payment-send:"+cmd.IdempotencyKey, paymentID.String())
	}

	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			CallerID: cmd.InitiatedBy.String(), Action: "SendPayment",
			ResourceType: "payment", ResourceID: paymentID.String(),
			RequestID: cmd.RequestID, Outcome: "success",
		})
	}

	return &SendPaymentResult{
		PaymentID: paymentID, PaymentReference: paymentRef,
		Status: "SETTLED", SettlementReference: settlementRef,
		AmountKobo: cmd.AmountKobo, AmountNaira: float64(cmd.AmountKobo) / 100,
	}, nil
}

func (h *SendPaymentHandler) submitForApproval(ctx context.Context, cmd SendPaymentCommand) (*SendPaymentResult, error) {
	payload, err := json.Marshal(cmd)
	if err != nil {
		return nil, fmt.Errorf("send payment: marshal command for approval: %w", err)
	}
	approval, err := h.approvals.Submit(ctx, approvalservice.SubmitRequest{
		TransactionType: "SEND_PAYMENT",
		AmountKobo:      cmd.AmountKobo,
		Currency:        string(cmd.Currency),
		CommandPayload:  payload,
		InitiatedBy:     cmd.InitiatedBy,
		InitiatorRole:   cmd.InitiatorRole,
		BranchID:        cmd.InitiatorBranchID,
		Narration:       cmd.Narration,
	})
	if err != nil {
		return nil, err
	}
	return &SendPaymentResult{
		ApprovalID: &approval.ID, Status: "AWAITING_APPROVAL",
		AmountKobo: cmd.AmountKobo, AmountNaira: float64(cmd.AmountKobo) / 100,
	}, nil
}

// ── Inbound payment (simulation trigger) ──────────────────────────────────────

// ReceivePaymentCommand holds the input for a simulated inbound interbank payment.
// In production this would be triggered by a webhook from the real rail;
// here it is exposed as a demo endpoint to simulate money arriving from another bank.
type ReceivePaymentCommand struct {
	IdempotencyKey            string
	CustomerAccountID         uuid.UUID // our customer receiving the funds
	VostroAccountID           uuid.UUID // our vostro account for the sending bank
	AmountKobo                int64
	Currency                  money.Currency
	CounterpartyAccountNumber string
	CounterpartyBankCode      string
	CounterpartyBankName      string
	CounterpartyName          string
	Narration                 string
	InitiatedBy               uuid.UUID
	InitiatorRole             auth.Role
	InitiatorBranchID         *uuid.UUID
	RequestID                 string
}

// ReceivePaymentResult is returned when an inbound payment is processed, or
// queued for maker-checker approval instead.
type ReceivePaymentResult struct {
	PaymentID           uuid.UUID  `json:"payment_id,omitempty"`
	ApprovalID          *uuid.UUID `json:"approval_id,omitempty"`
	PaymentReference    string     `json:"payment_reference,omitempty"`
	Status              string     `json:"status"`
	SettlementReference string     `json:"settlement_reference,omitempty"`
	AmountKobo          int64      `json:"amount_kobo"`
	AmountNaira         float64    `json:"amount_naira"`
}

// ReceivePaymentHandler orchestrates inbound interbank payments.
type ReceivePaymentHandler struct {
	repo         *repository.PaymentRepository
	projection   *projections.PaymentProjection
	accountProj  *accountsprojections.AccountProjection
	postEntry    *ledgercommands.PostEntryHandler
	settleEntry  *ledgercommands.SettleEntryHandler
	outboxWriter *outbox.Writer
	auditLogger  *audit.Logger
	redis        *redis.Client
	rbac         *auth.Registry
	approvals    *approvalservice.Service
}

func NewReceivePaymentHandler(
	repo *repository.PaymentRepository,
	proj *projections.PaymentProjection,
	accountProj *accountsprojections.AccountProjection,
	postEntry *ledgercommands.PostEntryHandler,
	settleEntry *ledgercommands.SettleEntryHandler,
	outboxWriter *outbox.Writer,
	auditLogger *audit.Logger,
	rdb *redis.Client,
	rbac *auth.Registry,
	approvals *approvalservice.Service,
) *ReceivePaymentHandler {
	return &ReceivePaymentHandler{
		repo: repo, projection: proj, accountProj: accountProj,
		postEntry: postEntry, settleEntry: settleEntry,
		outboxWriter: outboxWriter, auditLogger: auditLogger, redis: rdb,
		rbac: rbac, approvals: approvals,
	}
}

// Handle executes the inbound payment flow, or queues it for maker-checker
// approval if the amount exceeds the initiator's solo ceiling:
//
//	validate → debit vostro / credit customer (ledger) → settle → outbox → audit
func (h *ReceivePaymentHandler) Handle(ctx context.Context, cmd ReceivePaymentCommand) (*ReceivePaymentResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if cmd.IdempotencyKey == "" {
		return nil, errors.New(errors.CodeValidation, "idempotency_key is required")
	}
	if cmd.AmountKobo <= 0 {
		return nil, errors.New(errors.CodeValidation, "amount_kobo must be greater than zero")
	}

	if cached, err := h.redis.GetIdempotencyValue(ctx, "payment-receive:"+cmd.IdempotencyKey); err == nil && cached != "" {
		paymentID, _ := uuid.Parse(cached)
		if p, err := h.projection.FindByID(ctx, paymentID); err == nil {
			return &ReceivePaymentResult{
				PaymentID: p.ID, PaymentReference: p.PaymentReference, Status: p.Status,
				AmountKobo: p.AmountKobo, AmountNaira: p.AmountNaira,
			}, nil
		}
	}

	if !h.rbac.WithinSoloLimit(cmd.InitiatorRole, cmd.AmountKobo) {
		return h.submitForApproval(ctx, cmd)
	}

	return h.processAndSettle(ctx, cmd)
}

// ExecuteApproved re-runs the inbound payment once a checker has signed off.
func (h *ReceivePaymentHandler) ExecuteApproved(ctx context.Context, cmd ReceivePaymentCommand) (*ReceivePaymentResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return h.processAndSettle(ctx, cmd)
}

func (h *ReceivePaymentHandler) processAndSettle(ctx context.Context, cmd ReceivePaymentCommand) (*ReceivePaymentResult, error) {
	// Validate receiving customer account
	custAcct, err := h.accountProj.FindByID(ctx, cmd.CustomerAccountID)
	if err != nil {
		return nil, err
	}
	if custAcct.Status != "ACTIVE" {
		return nil, errors.New(errors.CodeAccountFrozen,
			fmt.Sprintf("account is %s and cannot receive payments", custAcct.Status))
	}

	// Balance ceiling check
	if custAcct.BalanceCeiling != nil {
		bal, err := h.accountProj.GetBalance(ctx, cmd.CustomerAccountID)
		if err != nil {
			return nil, fmt.Errorf("receive payment: get balance: %w", err)
		}
		if bal.BalanceKobo+cmd.AmountKobo > *custAcct.BalanceCeiling {
			return nil, errors.New(errors.CodeLimitExceeded, "inbound payment would exceed account balance ceiling")
		}
	}

	paymentID := uuid.New()
	paymentRef := fmt.Sprintf("PAY-IN-%s", paymentID.String()[:8])

	pay, err := aggregate.InstructInbound(aggregate.InstructInboundParams{
		ID: paymentID, PaymentReference: paymentRef,
		CustomerAccountID: cmd.CustomerAccountID, SuspenseAccountID: cmd.VostroAccountID,
		AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		CounterpartyAccountNumber: cmd.CounterpartyAccountNumber,
		CounterpartyBankCode:      cmd.CounterpartyBankCode,
		CounterpartyBankName:      cmd.CounterpartyBankName,
		CounterpartyName:          cmd.CounterpartyName,
		RailType:                  aggregate.RailNIPSimulated,
	})
	if err != nil {
		return nil, err
	}

	if err := h.repo.Save(ctx, pay); err != nil {
		return nil, fmt.Errorf("receive payment: save instructed: %w", err)
	}
	_ = h.projection.OnPaymentInstructed(ctx, paymentID, aggregate.PaymentInstructed{
		PaymentReference: paymentRef, Direction: aggregate.Inbound, RailType: aggregate.RailNIPSimulated,
		AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		CustomerAccountID: cmd.CustomerAccountID, SuspenseAccountID: cmd.VostroAccountID,
		CounterpartyAccountNumber: cmd.CounterpartyAccountNumber, CounterpartyBankCode: cmd.CounterpartyBankCode,
		CounterpartyBankName: cmd.CounterpartyBankName, CounterpartyName: cmd.CounterpartyName,
		OccurredAt: pay.InstructedAt,
	})

	if err := pay.MarkProcessing(); err != nil {
		return nil, fmt.Errorf("receive payment: mark processing: %w", err)
	}
	if err := h.repo.Save(ctx, pay); err != nil {
		return nil, fmt.Errorf("receive payment: save processing: %w", err)
	}
	_ = h.projection.OnPaymentProcessing(ctx, paymentID, time.Now().UTC())

	// Post ledger entries: DEBIT vostro suspense, CREDIT customer account
	// (the sending bank's funds held in vostro now move to the customer)
	today := time.Now().UTC()
	entryResult, entryErr := h.postEntry.Handle(ctx, ledgercommands.PostEntryCommand{
		TransactionID:   paymentID,
		DebitAccountID:  cmd.VostroAccountID,
		CreditAccountID: cmd.CustomerAccountID,
		AmountKobo:      cmd.AmountKobo,
		Currency:        string(cmd.Currency),
		ValueDate:       today,
		Description:     cmd.Narration,
		Reference:       paymentRef,
		EntryCode:       "PAYMENT_INBOUND",
		PostedBy:        cmd.InitiatedBy,
		IdempotencyKey:  paymentID.String() + ":entries",
	})
	if entryErr != nil {
		_ = pay.Fail(entryErr.Error(), "LEDGER_POST_ERROR")
		_ = h.repo.Save(ctx, pay)
		_ = h.projection.OnPaymentFailed(ctx, paymentID, entryErr.Error(), "LEDGER_POST_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "inbound payment failed during ledger posting", entryErr)
	}
	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: entryResult.DebitEntryID}); err != nil {
		_ = pay.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, pay)
		_ = h.projection.OnPaymentFailed(ctx, paymentID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "inbound payment failed while settling debit entry", err)
	}
	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: entryResult.CreditEntryID}); err != nil {
		_ = pay.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, pay)
		_ = h.projection.OnPaymentFailed(ctx, paymentID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "inbound payment failed while settling credit entry", err)
	}

	settlementRef := generateSettlementReference()
	if err := pay.Settle(settlementRef); err != nil {
		return nil, fmt.Errorf("receive payment: settle: %w", err)
	}
	settledAt := time.Now().UTC()
	if err := h.repo.Save(ctx, pay); err != nil {
		return nil, fmt.Errorf("receive payment: save settled payment: %w", err)
	}
	_ = h.projection.OnPaymentSettled(ctx, paymentID, settlementRef, settledAt)

	_ = h.outboxWriter.Write(ctx, paymentID.String(), "PaymentSettled", "cbs.payments.events",
		map[string]interface{}{
			"event_type": "PaymentSettled", "direction": "INBOUND",
			"payment_id": paymentID.String(), "payment_reference": paymentRef,
			"settlement_reference": settlementRef, "amount_kobo": cmd.AmountKobo,
			"customer_account_id": cmd.CustomerAccountID.String(), "settled_at": settledAt.Format(time.RFC3339),
		})

	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "payment-receive:"+cmd.IdempotencyKey, paymentID.String())
	}

	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			CallerID: cmd.InitiatedBy.String(), Action: "ReceivePayment",
			ResourceType: "payment", ResourceID: paymentID.String(),
			RequestID: cmd.RequestID, Outcome: "success",
		})
	}

	return &ReceivePaymentResult{
		PaymentID: paymentID, PaymentReference: paymentRef,
		Status: "SETTLED", SettlementReference: settlementRef,
		AmountKobo: cmd.AmountKobo, AmountNaira: float64(cmd.AmountKobo) / 100,
	}, nil
}

func (h *ReceivePaymentHandler) submitForApproval(ctx context.Context, cmd ReceivePaymentCommand) (*ReceivePaymentResult, error) {
	payload, err := json.Marshal(cmd)
	if err != nil {
		return nil, fmt.Errorf("receive payment: marshal command for approval: %w", err)
	}
	approval, err := h.approvals.Submit(ctx, approvalservice.SubmitRequest{
		TransactionType: "RECEIVE_PAYMENT",
		AmountKobo:      cmd.AmountKobo,
		Currency:        string(cmd.Currency),
		CommandPayload:  payload,
		InitiatedBy:     cmd.InitiatedBy,
		InitiatorRole:   cmd.InitiatorRole,
		BranchID:        cmd.InitiatorBranchID,
		Narration:       cmd.Narration,
	})
	if err != nil {
		return nil, err
	}
	return &ReceivePaymentResult{
		ApprovalID: &approval.ID, Status: "AWAITING_APPROVAL",
		AmountKobo: cmd.AmountKobo, AmountNaira: float64(cmd.AmountKobo) / 100,
	}, nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func sanitiseSend(cmd *SendPaymentCommand) error {
	if cmd.IdempotencyKey == "" {
		return errors.New(errors.CodeValidation, "idempotency_key is required")
	}
	if cmd.AmountKobo <= 0 {
		return errors.New(errors.CodeValidation, "amount_kobo must be greater than zero")
	}
	if cmd.AmountKobo > 100_000_000_00 {
		return errors.New(errors.CodeLimitExceeded, "amount exceeds maximum single payment cap of ₦100,000,000")
	}
	if cmd.CustomerAccountID == uuid.Nil {
		return errors.New(errors.CodeValidation, "customer_account_id is required")
	}
	if len(cmd.Narration) > 500 {
		cmd.Narration = cmd.Narration[:500]
	}
	return nil
}

// simulateRailLatency introduces a realistic delay mimicking real NIP processing time (1-3 seconds).
func simulateRailLatency() {
	n, _ := rand.Int(rand.Reader, big.NewInt(2000))
	delay := time.Duration(1000+n.Int64()) * time.Millisecond
	time.Sleep(delay)
}

// generateSettlementReference produces a mock settlement reference in a realistic
// NIP-style format: NIP + YYMMDD + 6 random digits.
func generateSettlementReference() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(999999))
	return fmt.Sprintf("NIP%s%06d", time.Now().UTC().Format("060102"), n.Int64())
}

func toSendResult(p *projections.PaymentReadModel) *SendPaymentResult {
	ref := ""
	if p.SettlementReference != nil {
		ref = *p.SettlementReference
	}
	return &SendPaymentResult{
		PaymentID: p.ID, PaymentReference: p.PaymentReference,
		Status: p.Status, SettlementReference: ref,
		AmountKobo: p.AmountKobo, AmountNaira: p.AmountNaira,
	}
}
