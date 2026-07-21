// Package commands contains Phase 6 transaction command handlers.
// These are wired directly to the partner's Phase 3/4/5 implementations.
package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	accountsprojections "github.com/cbs/core/internal/accounts/projections"
	approvalservice "github.com/cbs/core/internal/approvals/service"
	ledgercommands "github.com/cbs/core/internal/ledger/commands"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/cbs/core/internal/transactions/aggregate"
	"github.com/cbs/core/internal/transactions/projections"
	"github.com/cbs/core/internal/transactions/repository"
	"github.com/cbs/core/pkg/audit"
	"github.com/cbs/core/pkg/auth"
	"github.com/cbs/core/pkg/circuitbreaker"
	"github.com/cbs/core/pkg/outbox"
	"github.com/cbs/core/pkg/redis"
	"github.com/google/uuid"
)

// ── Transfer ─────────────────────────────────────────────────────────────────

// TransferCommand is the input for a transfer between two accounts.
type TransferCommand struct {
	IdempotencyKey    string
	DebitAccountID    uuid.UUID
	CreditAccountID   uuid.UUID
	AmountKobo        int64
	Currency          money.Currency
	Narration         string
	Reference         string
	InitiatedBy       uuid.UUID
	InitiatorRole     auth.Role  // caller's role — decides whether this posts immediately or needs approval
	InitiatorBranchID *uuid.UUID // caller's branch, carried onto the pending approval if one is created
	Channel           aggregate.Channel
	RequestID         string
}

// TransferResult is returned on successful transfer, or when the transfer is
// queued for maker-checker approval instead of posting immediately.
type TransferResult struct {
	TransactionID uuid.UUID  `json:"transaction_id,omitempty"`
	ApprovalID    *uuid.UUID `json:"approval_id,omitempty"` // set instead of transaction_id when Status is AWAITING_APPROVAL
	Status        string     `json:"status"`
	AmountKobo    int64      `json:"amount_kobo"`
	AmountNaira   float64    `json:"amount_naira"`
	Currency      string     `json:"currency"`
	DebitAccount  string     `json:"debit_account_id"`
	CreditAccount string     `json:"credit_account_id"`
	SettledAt     time.Time  `json:"settled_at,omitempty"`
}

// TransferHandler orchestrates the transfer flow using the partner's Phase 3/5 code.
type TransferHandler struct {
	repo         *repository.TransactionRepository
	projection   *projections.TransactionProjection
	accountProj  *accountsprojections.AccountProjection // Phase 3
	postEntry    *ledgercommands.PostEntryHandler        // Phase 5
	settleEntry  *ledgercommands.SettleEntryHandler       // Phase 5
	outboxWriter *outbox.Writer
	auditLogger  *audit.Logger
	redis        *redis.Client
	rbac         *auth.Registry
	approvals    *approvalservice.Service
	ledgerCB     *circuitbreaker.CircuitBreaker
}

func NewTransferHandler(
	repo *repository.TransactionRepository,
	proj *projections.TransactionProjection,
	accountProj *accountsprojections.AccountProjection,
	postEntry *ledgercommands.PostEntryHandler,
	settleEntry *ledgercommands.SettleEntryHandler,
	outboxWriter *outbox.Writer,
	auditLogger *audit.Logger,
	rdb *redis.Client,
	rbac *auth.Registry,
	approvals *approvalservice.Service,
) *TransferHandler {
	return &TransferHandler{
		repo:         repo,
		projection:   proj,
		accountProj:  accountProj,
		postEntry:    postEntry,
		settleEntry:  settleEntry,
		outboxWriter: outboxWriter,
		auditLogger:  auditLogger,
		redis:        rdb,
		rbac:         rbac,
		approvals:    approvals,
		ledgerCB: circuitbreaker.New(circuitbreaker.Config{
			Name:             "ledger-post-entry",
			FailureThreshold: 5,
			SuccessThreshold: 2,
			Timeout:          30 * time.Second,
		}),
	}
}

// Handle validates and either posts the transfer immediately (initiator's
// solo ceiling covers the amount) or queues it for maker-checker approval.
func (h *TransferHandler) Handle(ctx context.Context, cmd TransferCommand) (*TransferResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if err := sanitiseTransfer(&cmd); err != nil {
		return nil, err
	}

	if cached, ok, err := h.checkIdempotency(ctx, "transfer", cmd.IdempotencyKey); err != nil {
		return nil, err
	} else if ok {
		return cached.(*TransferResult), nil
	}

	if !h.rbac.WithinSoloLimit(cmd.InitiatorRole, cmd.AmountKobo) {
		return h.submitForApproval(ctx, cmd)
	}

	return h.processAndSettle(ctx, cmd)
}

// ExecuteApproved re-runs the transfer once a checker has signed off on a
// pending approval. Business rules (balance, account status, limits) are
// re-validated fresh — approval only waives the solo-ceiling gate, nothing
// else, since the account state may have changed while it was pending.
func (h *TransferHandler) ExecuteApproved(ctx context.Context, cmd TransferCommand) (*TransferResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return h.processAndSettle(ctx, cmd)
}

// processAndSettle runs the lock → validate → post → settle pipeline shared
// by the immediate (within-ceiling) path and the post-approval execution path.
func (h *TransferHandler) processAndSettle(ctx context.Context, cmd TransferCommand) (*TransferResult, error) {
	// Acquire distributed lock on sender FIRST.
	// The balance/limit check below must happen while holding this lock —
	// otherwise two concurrent transfers can both read a stale balance,
	// both pass the check, and both post entries, overdrawing the account
	// despite the lock nominally protecting it.
	lockToken := uuid.New().String()
	lockKey := fmt.Sprintf("account-debit:%s", cmd.DebitAccountID)
	acquired, err := h.redis.AcquireLock(ctx, lockKey, lockToken, 30*time.Second)
	if err != nil || !acquired {
		return nil, errors.New(errors.CodeOptimisticLock,
			"another transaction is in progress for this account — please retry")
	}
	defer h.redis.ReleaseLock(ctx, lockKey, lockToken) //nolint:errcheck

	// Load and validate accounts
	debitAcct, err := h.accountProj.FindByID(ctx, cmd.DebitAccountID)
	if err != nil {
		return nil, err
	}
	creditAcct, err := h.accountProj.FindByID(ctx, cmd.CreditAccountID)
	if err != nil {
		return nil, err
	}

	// Business rule enforcement — now protected by the lock
	if err := h.enforceTransferRules(ctx, cmd, debitAcct, creditAcct); err != nil {
		return nil, err
	}

	// Create and persist Transaction aggregate
	txnID := uuid.New()
	txn, err := aggregate.InitiateTransfer(aggregate.InitiateTransferParams{
		ID:              txnID,
		IdempotencyKey:  cmd.IdempotencyKey,
		DebitAccountID:  cmd.DebitAccountID,
		CreditAccountID: cmd.CreditAccountID,
		AmountKobo:      cmd.AmountKobo,
		Currency:        cmd.Currency,
		Narration:       cmd.Narration,
		Reference:       cmd.Reference,
		InitiatedBy:     cmd.InitiatedBy,
		Channel:         cmd.Channel,
	})
	if err != nil {
		return nil, err
	}

	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("transfer: save initiated: %w", err)
	}
	_ = h.projection.OnTransactionInitiated(ctx, txnID, aggregate.TransactionInitiated{
		IdempotencyKey: cmd.IdempotencyKey, Type: aggregate.TypeTransfer,
		Channel: cmd.Channel, AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		DebitAccountID: cmd.DebitAccountID, CreditAccountID: cmd.CreditAccountID,
		Narration: cmd.Narration, Reference: cmd.Reference,
		InitiatedBy: cmd.InitiatedBy, OccurredAt: txn.InitiatedAt,
	})

	// Mark PROCESSING
	if err := txn.MarkProcessing(); err != nil {
		return nil, fmt.Errorf("transfer: mark processing: %w", err)
	}
	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("transfer: save processing: %w", err)
	}

	// Post ledger entries through circuit breaker
	today := time.Now().UTC()
	var debitEntryID, creditEntryID uuid.UUID

	entryErr := h.ledgerCB.Execute(ctx, func(ctx context.Context) error {
		result, err := h.postEntry.Handle(ctx, ledgercommands.PostEntryCommand{
			TransactionID:   txnID,
			DebitAccountID:  cmd.DebitAccountID,
			CreditAccountID: cmd.CreditAccountID,
			AmountKobo:      cmd.AmountKobo,
			Currency:        string(cmd.Currency),
			ValueDate:       today,
			Description:     cmd.Narration,
			Reference:       cmd.Reference,
			EntryCode:       "TRANSFER",
			PostedBy:        cmd.InitiatedBy,
			IdempotencyKey:  txnID.String() + ":entries",
		})
		if err != nil {
			return err
		}
		debitEntryID = result.DebitEntryID
		creditEntryID = result.CreditEntryID
		return nil
	})

	if entryErr != nil {
		_ = txn.Fail(entryErr.Error(), "LEDGER_POST_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, entryErr.Error(), "LEDGER_POST_ERROR", time.Now().UTC())
		h.logAudit(ctx, cmd, txnID, "failure", entryErr.Error())
		return nil, errors.Wrap(errors.CodeInternal, "transfer failed during ledger posting", entryErr)
	}

	// Settle both ledger entries.
	// Fatal on failure: the entries stay PENDING (invisible to balance/trial
	// balance views) if settlement fails, so claiming SETTLED here would
	// misrepresent money that never actually moved.
	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: debitEntryID}); err != nil {
		_ = txn.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		h.logAudit(ctx, cmd, txnID, "failure", err.Error())
		return nil, errors.Wrap(errors.CodeInternal, "transfer failed while settling debit entry", err)
	}
	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: creditEntryID}); err != nil {
		_ = txn.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		h.logAudit(ctx, cmd, txnID, "failure", err.Error())
		return nil, errors.Wrap(errors.CodeInternal, "transfer failed while settling credit entry", err)
	}

	// Settle the transaction
	settledAt := time.Now().UTC()
	if err := txn.Settle(); err != nil {
		return nil, fmt.Errorf("transfer: settle transaction: %w", err)
	}
	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("transfer: save settled transaction: %w", err)
	}
	_ = h.projection.OnTransactionSettled(ctx, txnID, settledAt)

	// Write to outbox (guaranteed Kafka delivery)
	_ = h.outboxWriter.Write(ctx, txnID.String(), "TransactionSettled", "cbs.transactions.events",
		map[string]interface{}{
			"event_type": "TransactionSettled", "type": "TRANSFER",
			"transaction_id": txnID.String(), "amount_kobo": cmd.AmountKobo,
			"currency":          string(cmd.Currency),
			"debit_account_id":  cmd.DebitAccountID.String(),
			"credit_account_id": cmd.CreditAccountID.String(),
			"settled_at":        settledAt.Format(time.RFC3339),
		})

	// Store idempotency key
	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "transfer:"+cmd.IdempotencyKey, txnID.String())
	}

	// Audit log
	h.logAudit(ctx, cmd, txnID, "success", "")

	return &TransferResult{
		TransactionID: txnID,
		Status:        "SETTLED",
		AmountKobo:    cmd.AmountKobo,
		AmountNaira:   float64(cmd.AmountKobo) / 100,
		Currency:      string(cmd.Currency),
		DebitAccount:  cmd.DebitAccountID.String(),
		CreditAccount: cmd.CreditAccountID.String(),
		SettledAt:     settledAt,
	}, nil
}

// submitForApproval queues the transfer for maker-checker sign-off instead of
// posting it. No lock or balance check happens here — those are deferred to
// ExecuteApproved, once the transaction is actually cleared to post.
func (h *TransferHandler) submitForApproval(ctx context.Context, cmd TransferCommand) (*TransferResult, error) {
	payload, err := json.Marshal(cmd)
	if err != nil {
		return nil, fmt.Errorf("transfer: marshal command for approval: %w", err)
	}
	approval, err := h.approvals.Submit(ctx, approvalservice.SubmitRequest{
		TransactionType: "TRANSFER",
		AmountKobo:      cmd.AmountKobo,
		Currency:        string(cmd.Currency),
		CommandPayload:  payload,
		InitiatedBy:     cmd.InitiatedBy,
		InitiatorRole:   cmd.InitiatorRole,
		BranchID:        cmd.InitiatorBranchID,
		Narration:       cmd.Narration,
		Reference:       cmd.Reference,
	})
	if err != nil {
		return nil, err
	}
	return &TransferResult{
		ApprovalID:    &approval.ID,
		Status:        "AWAITING_APPROVAL",
		AmountKobo:    cmd.AmountKobo,
		AmountNaira:   float64(cmd.AmountKobo) / 100,
		Currency:      string(cmd.Currency),
		DebitAccount:  cmd.DebitAccountID.String(),
		CreditAccount: cmd.CreditAccountID.String(),
	}, nil
}

// enforceTransferRules checks all business rules before posting entries.
func (h *TransferHandler) enforceTransferRules(
	ctx context.Context,
	cmd TransferCommand,
	debit, credit *accountsprojections.AccountReadModel,
) error {
	// Account status checks
	if debit.Status != "ACTIVE" {
		return errors.New(errors.CodeAccountFrozen,
			fmt.Sprintf("sender account is %s and cannot be debited", debit.Status))
	}
	if credit.Status != "ACTIVE" {
		return errors.New(errors.CodeAccountFrozen,
			fmt.Sprintf("receiver account is %s and cannot be credited", credit.Status))
	}

	// Currency check
	if debit.Currency != string(cmd.Currency) {
		return errors.New(errors.CodeCurrencyMismatch,
			fmt.Sprintf("sender account currency %s does not match transfer currency %s",
				debit.Currency, cmd.Currency))
	}

	// Balance check — uses ledger.account_balances view
	balanceModel, err := h.accountProj.GetBalance(ctx, cmd.DebitAccountID)
	if err != nil {
		return fmt.Errorf("transfer: get balance: %w", err)
	}
	availableKobo := balanceModel.BalanceKobo - debit.BalanceFloor
	if availableKobo < cmd.AmountKobo {
		if availableKobo < 0 {
			availableKobo = 0
		}
		return errors.New(errors.CodeInsufficientFunds,
			fmt.Sprintf("insufficient balance: available ₦%.2f, required ₦%.2f",
				float64(availableKobo)/100, float64(cmd.AmountKobo)/100))
	}

	// Single transaction limit
	if debit.SingleTxnLimit != nil && cmd.AmountKobo > *debit.SingleTxnLimit {
		return errors.New(errors.CodeLimitExceeded,
			fmt.Sprintf("amount ₦%.2f exceeds single transaction limit of ₦%.2f",
				float64(cmd.AmountKobo)/100, float64(*debit.SingleTxnLimit)/100))
	}

	// Daily debit limit — check cumulative debits today
	if debit.DailyDebitLimit != nil {
		todayDebits, err := h.projection.SumTodayDebits(ctx, cmd.DebitAccountID)
		if err != nil {
			return fmt.Errorf("transfer: check daily limit: %w", err)
		}
		if todayDebits+cmd.AmountKobo > *debit.DailyDebitLimit {
			return errors.New(errors.CodeLimitExceeded,
				fmt.Sprintf("transfer would exceed daily debit limit of ₦%.2f (used ₦%.2f today)",
					float64(*debit.DailyDebitLimit)/100, float64(todayDebits)/100))
		}
	}

	// Balance ceiling on receiver
	if credit.BalanceCeiling != nil {
		receiverBalance, err := h.accountProj.GetBalance(ctx, cmd.CreditAccountID)
		if err != nil {
			return fmt.Errorf("transfer: get receiver balance: %w", err)
		}
		if receiverBalance.BalanceKobo+cmd.AmountKobo > *credit.BalanceCeiling {
			return errors.New(errors.CodeLimitExceeded,
				fmt.Sprintf("transfer would exceed receiver account ceiling of ₦%.2f",
					float64(*credit.BalanceCeiling)/100))
		}
	}

	return nil
}

func (h *TransferHandler) checkIdempotency(ctx context.Context, prefix, key string) (interface{}, bool, error) {
	if key == "" {
		return nil, false, nil
	}
	cached, err := h.redis.GetIdempotencyValue(ctx, prefix+":"+key)
	if err != nil || cached == "" {
		return nil, false, err
	}
	txnID, err := uuid.Parse(cached)
	if err != nil {
		return nil, false, nil
	}
	txn, err := h.projection.FindByID(ctx, txnID)
	if err != nil {
		return nil, false, nil
	}
	return &TransferResult{
		TransactionID: txn.ID,
		Status:        txn.Status,
		AmountKobo:    txn.AmountKobo,
		AmountNaira:   txn.AmountNaira,
		Currency:      txn.Currency,
		DebitAccount:  txn.DebitAccountID.String(),
		CreditAccount: txn.CreditAccountID.String(),
		SettledAt:     derefTime(txn.SettledAt),
	}, true, nil
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func (h *TransferHandler) logAudit(ctx context.Context, cmd TransferCommand, txnID uuid.UUID, outcome, errMsg string) {
	if h.auditLogger == nil {
		return
	}
	details := map[string]interface{}{
		"transaction_id":    txnID.String(),
		"debit_account_id":  cmd.DebitAccountID.String(),
		"credit_account_id": cmd.CreditAccountID.String(),
		"amount_kobo":       cmd.AmountKobo,
		"currency":          string(cmd.Currency),
	}
	if errMsg != "" {
		details["error"] = errMsg
	}
	h.auditLogger.Log(ctx, audit.Entry{
		CallerID:     cmd.InitiatedBy.String(),
		Action:       "PostTransfer",
		ResourceType: "transaction",
		ResourceID:   txnID.String(),
		RequestID:    cmd.RequestID,
		Outcome:      outcome,
		Details:      mustMarshal(details),
	})
}

func sanitiseTransfer(cmd *TransferCommand) error {
	if cmd.IdempotencyKey == "" {
		return errors.New(errors.CodeValidation, "idempotency_key is required for all transactions")
	}
	if len(cmd.IdempotencyKey) > 200 {
		return errors.New(errors.CodeValidation, "idempotency_key must be ≤ 200 characters")
	}
	if cmd.AmountKobo <= 0 {
		return errors.New(errors.CodeValidation, "amount_kobo must be greater than zero")
	}
	if cmd.AmountKobo > 100_000_000_00 { // ₦100,000,000 cap per transaction
		return errors.New(errors.CodeLimitExceeded, "amount exceeds maximum single transaction cap of ₦100,000,000")
	}
	if cmd.DebitAccountID == uuid.Nil || cmd.CreditAccountID == uuid.Nil {
		return errors.New(errors.CodeValidation, "debit_account_id and credit_account_id are required")
	}
	if cmd.DebitAccountID == cmd.CreditAccountID {
		return errors.New(errors.CodeValidation, "sender and receiver accounts must differ")
	}
	if len(cmd.Narration) > 500 {
		cmd.Narration = cmd.Narration[:500]
	}
	if len(cmd.Reference) > 200 {
		cmd.Reference = cmd.Reference[:200]
	}
	return nil
}

// ── Deposit ───────────────────────────────────────────────────────────────────

// DepositCommand holds the input for a customer deposit.
type DepositCommand struct {
	IdempotencyKey    string
	CreditAccountID   uuid.UUID
	SuspenseAccountID uuid.UUID
	AmountKobo        int64
	Currency          money.Currency
	Narration         string
	Reference         string
	InitiatedBy       uuid.UUID
	InitiatorRole     auth.Role
	InitiatorBranchID *uuid.UUID
	Channel           aggregate.Channel
	RequestID         string
}

// DepositResult is returned on successful deposit, or when queued for approval.
type DepositResult struct {
	TransactionID   uuid.UUID  `json:"transaction_id,omitempty"`
	ApprovalID      *uuid.UUID `json:"approval_id,omitempty"`
	Status          string     `json:"status"`
	AmountKobo      int64      `json:"amount_kobo"`
	AmountNaira     float64    `json:"amount_naira"`
	Currency        string     `json:"currency"`
	CreditAccountID string     `json:"credit_account_id"`
	SettledAt       time.Time  `json:"settled_at,omitempty"`
}

// DepositHandler orchestrates the deposit flow.
type DepositHandler struct {
	repo         *repository.TransactionRepository
	projection   *projections.TransactionProjection
	accountProj  *accountsprojections.AccountProjection
	postEntry    *ledgercommands.PostEntryHandler
	settleEntry  *ledgercommands.SettleEntryHandler
	outboxWriter *outbox.Writer
	auditLogger  *audit.Logger
	redis        *redis.Client
	rbac         *auth.Registry
	approvals    *approvalservice.Service
}

func NewDepositHandler(
	repo *repository.TransactionRepository,
	proj *projections.TransactionProjection,
	accountProj *accountsprojections.AccountProjection,
	postEntry *ledgercommands.PostEntryHandler,
	settleEntry *ledgercommands.SettleEntryHandler,
	outboxWriter *outbox.Writer,
	auditLogger *audit.Logger,
	rdb *redis.Client,
	rbac *auth.Registry,
	approvals *approvalservice.Service,
) *DepositHandler {
	return &DepositHandler{
		repo: repo, projection: proj, accountProj: accountProj,
		postEntry: postEntry, settleEntry: settleEntry,
		outboxWriter: outboxWriter, auditLogger: auditLogger, redis: rdb,
		rbac: rbac, approvals: approvals,
	}
}

// Handle executes the deposit command, or queues it for approval if the
// amount exceeds the initiator's solo ceiling.
func (h *DepositHandler) Handle(ctx context.Context, cmd DepositCommand) (*DepositResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if cmd.IdempotencyKey == "" {
		return nil, errors.New(errors.CodeValidation, "idempotency_key is required")
	}
	if cmd.AmountKobo <= 0 {
		return nil, errors.New(errors.CodeValidation, "amount_kobo must be greater than zero")
	}

	// Idempotency check
	if cached, err := h.redis.GetIdempotencyValue(ctx, "deposit:"+cmd.IdempotencyKey); err == nil && cached != "" {
		txnID, _ := uuid.Parse(cached)
		if txn, err := h.projection.FindByID(ctx, txnID); err == nil {
			return &DepositResult{
				TransactionID: txn.ID, Status: txn.Status,
				AmountKobo: txn.AmountKobo, AmountNaira: txn.AmountNaira,
				Currency: txn.Currency, CreditAccountID: txn.CreditAccountID.String(),
				SettledAt: derefTime(txn.SettledAt),
			}, nil
		}
	}

	if !h.rbac.WithinSoloLimit(cmd.InitiatorRole, cmd.AmountKobo) {
		return h.submitForApproval(ctx, cmd)
	}

	return h.processAndSettle(ctx, cmd)
}

// ExecuteApproved re-runs the deposit once a checker has signed off.
func (h *DepositHandler) ExecuteApproved(ctx context.Context, cmd DepositCommand) (*DepositResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return h.processAndSettle(ctx, cmd)
}

func (h *DepositHandler) processAndSettle(ctx context.Context, cmd DepositCommand) (*DepositResult, error) {
	// Validate account
	creditAcct, err := h.accountProj.FindByID(ctx, cmd.CreditAccountID)
	if err != nil {
		return nil, err
	}
	if creditAcct.Status != "ACTIVE" {
		return nil, errors.New(errors.CodeAccountFrozen,
			fmt.Sprintf("account is %s and cannot receive deposits", creditAcct.Status))
	}
	if creditAcct.Currency != string(cmd.Currency) {
		return nil, errors.New(errors.CodeCurrencyMismatch, "currency mismatch")
	}

	// Balance ceiling check
	if creditAcct.BalanceCeiling != nil {
		bal, err := h.accountProj.GetBalance(ctx, cmd.CreditAccountID)
		if err != nil {
			return nil, fmt.Errorf("deposit: get balance: %w", err)
		}
		if bal.BalanceKobo+cmd.AmountKobo > *creditAcct.BalanceCeiling {
			return nil, errors.New(errors.CodeLimitExceeded, "deposit would exceed account balance ceiling")
		}
	}

	// Create aggregate and persist
	txnID := uuid.New()
	txn, err := aggregate.InitiateDeposit(aggregate.InitiateDepositParams{
		ID: txnID, IdempotencyKey: cmd.IdempotencyKey,
		CreditAccountID: cmd.CreditAccountID, DebitAccountID: cmd.SuspenseAccountID,
		AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		Narration: cmd.Narration, Reference: cmd.Reference,
		InitiatedBy: cmd.InitiatedBy, Channel: cmd.Channel,
	})
	if err != nil {
		return nil, err
	}

	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("deposit: save initiated: %w", err)
	}
	_ = h.projection.OnTransactionInitiated(ctx, txnID, aggregate.TransactionInitiated{
		IdempotencyKey: cmd.IdempotencyKey, Type: aggregate.TypeDeposit, Channel: cmd.Channel,
		AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		DebitAccountID: cmd.SuspenseAccountID, CreditAccountID: cmd.CreditAccountID,
		Narration: cmd.Narration, Reference: cmd.Reference,
		InitiatedBy: cmd.InitiatedBy, OccurredAt: txn.InitiatedAt,
	})

	if err := txn.MarkProcessing(); err != nil {
		return nil, fmt.Errorf("deposit: mark processing: %w", err)
	}
	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("deposit: save processing: %w", err)
	}

	today := time.Now().UTC()
	result, entryErr := h.postEntry.Handle(ctx, ledgercommands.PostEntryCommand{
		TransactionID: txnID, DebitAccountID: cmd.SuspenseAccountID,
		CreditAccountID: cmd.CreditAccountID, AmountKobo: cmd.AmountKobo,
		Currency: string(cmd.Currency), ValueDate: today,
		Description: cmd.Narration, Reference: cmd.Reference,
		EntryCode: "DEPOSIT", PostedBy: cmd.InitiatedBy,
		IdempotencyKey: txnID.String() + ":entries",
	})
	if entryErr != nil {
		_ = txn.Fail(entryErr.Error(), "LEDGER_POST_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, entryErr.Error(), "LEDGER_POST_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "deposit failed during ledger posting", entryErr)
	}

	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: result.DebitEntryID}); err != nil {
		_ = txn.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "deposit failed while settling debit entry", err)
	}
	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: result.CreditEntryID}); err != nil {
		_ = txn.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "deposit failed while settling credit entry", err)
	}

	settledAt := time.Now().UTC()
	if err := txn.Settle(); err != nil {
		return nil, fmt.Errorf("deposit: settle transaction: %w", err)
	}
	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("deposit: save settled transaction: %w", err)
	}
	_ = h.projection.OnTransactionSettled(ctx, txnID, settledAt)

	_ = h.outboxWriter.Write(ctx, txnID.String(), "TransactionSettled", "cbs.transactions.events",
		map[string]interface{}{
			"event_type": "TransactionSettled", "type": "DEPOSIT",
			"transaction_id": txnID.String(), "amount_kobo": cmd.AmountKobo,
			"credit_account_id": cmd.CreditAccountID.String(), "settled_at": settledAt.Format(time.RFC3339),
		})

	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "deposit:"+cmd.IdempotencyKey, txnID.String())
	}

	return &DepositResult{
		TransactionID: txnID, Status: "SETTLED",
		AmountKobo: cmd.AmountKobo, AmountNaira: float64(cmd.AmountKobo) / 100,
		Currency: string(cmd.Currency), CreditAccountID: cmd.CreditAccountID.String(),
		SettledAt: settledAt,
	}, nil
}

func (h *DepositHandler) submitForApproval(ctx context.Context, cmd DepositCommand) (*DepositResult, error) {
	payload, err := json.Marshal(cmd)
	if err != nil {
		return nil, fmt.Errorf("deposit: marshal command for approval: %w", err)
	}
	approval, err := h.approvals.Submit(ctx, approvalservice.SubmitRequest{
		TransactionType: "DEPOSIT",
		AmountKobo:      cmd.AmountKobo,
		Currency:        string(cmd.Currency),
		CommandPayload:  payload,
		InitiatedBy:     cmd.InitiatedBy,
		InitiatorRole:   cmd.InitiatorRole,
		BranchID:        cmd.InitiatorBranchID,
		Narration:       cmd.Narration,
		Reference:       cmd.Reference,
	})
	if err != nil {
		return nil, err
	}
	return &DepositResult{
		ApprovalID: &approval.ID, Status: "AWAITING_APPROVAL",
		AmountKobo: cmd.AmountKobo, AmountNaira: float64(cmd.AmountKobo) / 100,
		Currency: string(cmd.Currency), CreditAccountID: cmd.CreditAccountID.String(),
	}, nil
}

// ── Withdrawal ────────────────────────────────────────────────────────────────

// WithdrawalCommand holds the input for a customer withdrawal.
type WithdrawalCommand struct {
	IdempotencyKey    string
	DebitAccountID    uuid.UUID
	SuspenseAccountID uuid.UUID
	AmountKobo        int64
	Currency          money.Currency
	Narration         string
	Reference         string
	InitiatedBy       uuid.UUID
	InitiatorRole     auth.Role
	InitiatorBranchID *uuid.UUID
	Channel           aggregate.Channel
	RequestID         string
}

// WithdrawalResult is returned on successful withdrawal, or when queued for approval.
type WithdrawalResult struct {
	TransactionID  uuid.UUID  `json:"transaction_id,omitempty"`
	ApprovalID     *uuid.UUID `json:"approval_id,omitempty"`
	Status         string     `json:"status"`
	AmountKobo     int64      `json:"amount_kobo"`
	AmountNaira    float64    `json:"amount_naira"`
	Currency       string     `json:"currency"`
	DebitAccountID string     `json:"debit_account_id"`
	SettledAt      time.Time  `json:"settled_at,omitempty"`
}

// WithdrawalHandler orchestrates the withdrawal flow.
type WithdrawalHandler struct {
	repo         *repository.TransactionRepository
	projection   *projections.TransactionProjection
	accountProj  *accountsprojections.AccountProjection
	postEntry    *ledgercommands.PostEntryHandler
	settleEntry  *ledgercommands.SettleEntryHandler
	outboxWriter *outbox.Writer
	auditLogger  *audit.Logger
	redis        *redis.Client
	rbac         *auth.Registry
	approvals    *approvalservice.Service
}

func NewWithdrawalHandler(
	repo *repository.TransactionRepository,
	proj *projections.TransactionProjection,
	accountProj *accountsprojections.AccountProjection,
	postEntry *ledgercommands.PostEntryHandler,
	settleEntry *ledgercommands.SettleEntryHandler,
	outboxWriter *outbox.Writer,
	auditLogger *audit.Logger,
	rdb *redis.Client,
	rbac *auth.Registry,
	approvals *approvalservice.Service,
) *WithdrawalHandler {
	return &WithdrawalHandler{
		repo: repo, projection: proj, accountProj: accountProj,
		postEntry: postEntry, settleEntry: settleEntry,
		outboxWriter: outboxWriter, auditLogger: auditLogger, redis: rdb,
		rbac: rbac, approvals: approvals,
	}
}

// Handle executes the withdrawal command, or queues it for approval if the
// amount exceeds the initiator's solo ceiling.
func (h *WithdrawalHandler) Handle(ctx context.Context, cmd WithdrawalCommand) (*WithdrawalResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if cmd.IdempotencyKey == "" {
		return nil, errors.New(errors.CodeValidation, "idempotency_key is required")
	}
	if cmd.AmountKobo <= 0 {
		return nil, errors.New(errors.CodeValidation, "amount_kobo must be greater than zero")
	}

	// Idempotency
	if cached, err := h.redis.GetIdempotencyValue(ctx, "withdrawal:"+cmd.IdempotencyKey); err == nil && cached != "" {
		txnID, _ := uuid.Parse(cached)
		if txn, err := h.projection.FindByID(ctx, txnID); err == nil {
			return &WithdrawalResult{
				TransactionID: txn.ID, Status: txn.Status,
				AmountKobo: txn.AmountKobo, AmountNaira: txn.AmountNaira,
				Currency: txn.Currency, DebitAccountID: txn.DebitAccountID.String(),
				SettledAt: derefTime(txn.SettledAt),
			}, nil
		}
	}

	if !h.rbac.WithinSoloLimit(cmd.InitiatorRole, cmd.AmountKobo) {
		return h.submitForApproval(ctx, cmd)
	}

	return h.processAndSettle(ctx, cmd)
}

// ExecuteApproved re-runs the withdrawal once a checker has signed off.
func (h *WithdrawalHandler) ExecuteApproved(ctx context.Context, cmd WithdrawalCommand) (*WithdrawalResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return h.processAndSettle(ctx, cmd)
}

func (h *WithdrawalHandler) processAndSettle(ctx context.Context, cmd WithdrawalCommand) (*WithdrawalResult, error) {
	// Distributed lock — acquired BEFORE the balance/limit checks below, so
	// they run against a consistent view. Checking balance before the lock
	// (the original ordering) lets two concurrent withdrawals both pass the
	// check and both post entries, overdrawing the account.
	lockToken := uuid.New().String()
	lockKey := fmt.Sprintf("account-debit:%s", cmd.DebitAccountID)
	acquired, err := h.redis.AcquireLock(ctx, lockKey, lockToken, 30*time.Second)
	if err != nil || !acquired {
		return nil, errors.New(errors.CodeOptimisticLock, "another transaction is in progress — retry")
	}
	defer h.redis.ReleaseLock(ctx, lockKey, lockToken) //nolint:errcheck

	// Validate account
	debitAcct, err := h.accountProj.FindByID(ctx, cmd.DebitAccountID)
	if err != nil {
		return nil, err
	}
	if debitAcct.Status != "ACTIVE" {
		return nil, errors.New(errors.CodeAccountFrozen,
			fmt.Sprintf("account is %s and cannot process withdrawals", debitAcct.Status))
	}

	// Balance check
	bal, err := h.accountProj.GetBalance(ctx, cmd.DebitAccountID)
	if err != nil {
		return nil, fmt.Errorf("withdrawal: get balance: %w", err)
	}
	available := bal.BalanceKobo - debitAcct.BalanceFloor
	if available < cmd.AmountKobo {
		if available < 0 {
			available = 0
		}
		return nil, errors.New(errors.CodeInsufficientFunds,
			fmt.Sprintf("insufficient balance: available ₦%.2f, required ₦%.2f",
				float64(available)/100, float64(cmd.AmountKobo)/100))
	}

	// Single txn limit
	if debitAcct.SingleTxnLimit != nil && cmd.AmountKobo > *debitAcct.SingleTxnLimit {
		return nil, errors.New(errors.CodeLimitExceeded,
			fmt.Sprintf("amount exceeds single transaction limit of ₦%.2f",
				float64(*debitAcct.SingleTxnLimit)/100))
	}

	// Daily limit
	if debitAcct.DailyDebitLimit != nil {
		todayDebits, err := h.projection.SumTodayDebits(ctx, cmd.DebitAccountID)
		if err != nil {
			return nil, fmt.Errorf("withdrawal: check daily limit: %w", err)
		}
		if todayDebits+cmd.AmountKobo > *debitAcct.DailyDebitLimit {
			return nil, errors.New(errors.CodeLimitExceeded,
				fmt.Sprintf("withdrawal would exceed daily limit of ₦%.2f",
					float64(*debitAcct.DailyDebitLimit)/100))
		}
	}

	txnID := uuid.New()
	txn, err := aggregate.InitiateWithdrawal(aggregate.InitiateWithdrawalParams{
		ID: txnID, IdempotencyKey: cmd.IdempotencyKey,
		DebitAccountID: cmd.DebitAccountID, CreditAccountID: cmd.SuspenseAccountID,
		AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		Narration: cmd.Narration, Reference: cmd.Reference,
		InitiatedBy: cmd.InitiatedBy, Channel: cmd.Channel,
	})
	if err != nil {
		return nil, err
	}

	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("withdrawal: save initiated: %w", err)
	}
	_ = h.projection.OnTransactionInitiated(ctx, txnID, aggregate.TransactionInitiated{
		IdempotencyKey: cmd.IdempotencyKey, Type: aggregate.TypeWithdrawal, Channel: cmd.Channel,
		AmountKobo: cmd.AmountKobo, Currency: cmd.Currency,
		DebitAccountID: cmd.DebitAccountID, CreditAccountID: cmd.SuspenseAccountID,
		Narration: cmd.Narration, Reference: cmd.Reference,
		InitiatedBy: cmd.InitiatedBy, OccurredAt: txn.InitiatedAt,
	})

	if err := txn.MarkProcessing(); err != nil {
		return nil, fmt.Errorf("withdrawal: mark processing: %w", err)
	}
	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("withdrawal: save processing: %w", err)
	}

	today := time.Now().UTC()
	result, entryErr := h.postEntry.Handle(ctx, ledgercommands.PostEntryCommand{
		TransactionID: txnID, DebitAccountID: cmd.DebitAccountID,
		CreditAccountID: cmd.SuspenseAccountID, AmountKobo: cmd.AmountKobo,
		Currency: string(cmd.Currency), ValueDate: today,
		Description: cmd.Narration, Reference: cmd.Reference,
		EntryCode: "WITHDRAWAL", PostedBy: cmd.InitiatedBy,
		IdempotencyKey: txnID.String() + ":entries",
	})
	if entryErr != nil {
		_ = txn.Fail(entryErr.Error(), "LEDGER_POST_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, entryErr.Error(), "LEDGER_POST_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "withdrawal failed during ledger posting", entryErr)
	}

	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: result.DebitEntryID}); err != nil {
		_ = txn.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "withdrawal failed while settling debit entry", err)
	}
	if err := h.settleEntry.Handle(ctx, ledgercommands.SettleEntryCommand{EntryID: result.CreditEntryID}); err != nil {
		_ = txn.Fail(err.Error(), "LEDGER_SETTLE_ERROR")
		_ = h.repo.Save(ctx, txn)
		_ = h.projection.OnTransactionFailed(ctx, txnID, err.Error(), "LEDGER_SETTLE_ERROR", time.Now().UTC())
		return nil, errors.Wrap(errors.CodeInternal, "withdrawal failed while settling credit entry", err)
	}

	settledAt := time.Now().UTC()
	if err := txn.Settle(); err != nil {
		return nil, fmt.Errorf("withdrawal: settle transaction: %w", err)
	}
	if err := h.repo.Save(ctx, txn); err != nil {
		return nil, fmt.Errorf("withdrawal: save settled transaction: %w", err)
	}
	_ = h.projection.OnTransactionSettled(ctx, txnID, settledAt)

	_ = h.outboxWriter.Write(ctx, txnID.String(), "TransactionSettled", "cbs.transactions.events",
		map[string]interface{}{
			"event_type": "TransactionSettled", "type": "WITHDRAWAL",
			"transaction_id": txnID.String(), "amount_kobo": cmd.AmountKobo,
			"debit_account_id": cmd.DebitAccountID.String(), "settled_at": settledAt.Format(time.RFC3339),
		})

	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "withdrawal:"+cmd.IdempotencyKey, txnID.String())
	}

	return &WithdrawalResult{
		TransactionID: txnID, Status: "SETTLED",
		AmountKobo: cmd.AmountKobo, AmountNaira: float64(cmd.AmountKobo) / 100,
		Currency: string(cmd.Currency), DebitAccountID: cmd.DebitAccountID.String(),
		SettledAt: settledAt,
	}, nil
}

func (h *WithdrawalHandler) submitForApproval(ctx context.Context, cmd WithdrawalCommand) (*WithdrawalResult, error) {
	payload, err := json.Marshal(cmd)
	if err != nil {
		return nil, fmt.Errorf("withdrawal: marshal command for approval: %w", err)
	}
	approval, err := h.approvals.Submit(ctx, approvalservice.SubmitRequest{
		TransactionType: "WITHDRAWAL",
		AmountKobo:      cmd.AmountKobo,
		Currency:        string(cmd.Currency),
		CommandPayload:  payload,
		InitiatedBy:     cmd.InitiatedBy,
		InitiatorRole:   cmd.InitiatorRole,
		BranchID:        cmd.InitiatorBranchID,
		Narration:       cmd.Narration,
		Reference:       cmd.Reference,
	})
	if err != nil {
		return nil, err
	}
	return &WithdrawalResult{
		ApprovalID: &approval.ID, Status: "AWAITING_APPROVAL",
		AmountKobo: cmd.AmountKobo, AmountNaira: float64(cmd.AmountKobo) / 100,
		Currency: string(cmd.Currency), DebitAccountID: cmd.DebitAccountID.String(),
	}, nil
}

func mustMarshal(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}
