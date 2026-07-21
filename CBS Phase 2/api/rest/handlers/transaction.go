package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/cbs/core/api/rest/middleware"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/cbs/core/internal/transactions/aggregate"
	"github.com/cbs/core/internal/transactions/commands"
	"github.com/cbs/core/internal/transactions/projections"
	"github.com/cbs/core/pkg/auth"
	"github.com/google/uuid"
)

// TransactionHandler handles all transaction (Phase 6) HTTP endpoints.
type TransactionHandler struct {
	transfer       *commands.TransferHandler
	deposit        *commands.DepositHandler
	withdrawal     *commands.WithdrawalHandler
	projection     *projections.TransactionProjection
	cashSuspenseID uuid.UUID
}

func NewTransactionHandler(
	transfer *commands.TransferHandler,
	deposit *commands.DepositHandler,
	withdrawal *commands.WithdrawalHandler,
	proj *projections.TransactionProjection,
	cashSuspenseID uuid.UUID,
) *TransactionHandler {
	return &TransactionHandler{
		transfer:       transfer,
		deposit:        deposit,
		withdrawal:     withdrawal,
		projection:     proj,
		cashSuspenseID: cashSuspenseID,
	}
}

type transferRequest struct {
	DebitAccountID  uuid.UUID `json:"debit_account_id"`
	CreditAccountID uuid.UUID `json:"credit_account_id"`
	AmountKobo      int64     `json:"amount_kobo"`
	AmountNaira     float64   `json:"amount_naira"`
	Currency        string    `json:"currency"`
	Narration       string    `json:"narration"`
	Reference       string    `json:"reference"`
}

// Transfer handles POST /api/v1/transactions/transfer
func (h *TransactionHandler) Transfer(w http.ResponseWriter, r *http.Request) {
	var req transferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	initiatedBy, role, branchID, err := initiatorFromContext(r)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	amountKobo := req.AmountKobo
	if amountKobo == 0 && req.AmountNaira > 0 {
		amountKobo = int64(req.AmountNaira * 100)
	}

	result, err := h.transfer.Handle(r.Context(), commands.TransferCommand{
		IdempotencyKey:    r.Header.Get("X-Idempotency-Key"),
		DebitAccountID:    req.DebitAccountID,
		CreditAccountID:   req.CreditAccountID,
		AmountKobo:        amountKobo,
		Currency:          money.Currency(req.Currency),
		Narration:         req.Narration,
		Reference:         req.Reference,
		InitiatedBy:       initiatedBy,
		InitiatorRole:     role,
		InitiatorBranchID: branchID,
		Channel:           aggregate.ChannelAPI,
		RequestID:         requestIDFromContext(r),
	})
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

type depositRequest struct {
	CreditAccountID uuid.UUID `json:"credit_account_id"`
	AmountKobo      int64     `json:"amount_kobo"`
	AmountNaira     float64   `json:"amount_naira"`
	Currency        string    `json:"currency"`
	Narration       string    `json:"narration"`
	Reference       string    `json:"reference"`
}

// Deposit handles POST /api/v1/transactions/deposit
func (h *TransactionHandler) Deposit(w http.ResponseWriter, r *http.Request) {
	var req depositRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	initiatedBy, role, branchID, err := initiatorFromContext(r)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	amountKobo := req.AmountKobo
	if amountKobo == 0 && req.AmountNaira > 0 {
		amountKobo = int64(req.AmountNaira * 100)
	}

	result, err := h.deposit.Handle(r.Context(), commands.DepositCommand{
		IdempotencyKey:    r.Header.Get("X-Idempotency-Key"),
		CreditAccountID:   req.CreditAccountID,
		SuspenseAccountID: h.cashSuspenseID,
		AmountKobo:        amountKobo,
		Currency:          money.Currency(req.Currency),
		Narration:         req.Narration,
		Reference:         req.Reference,
		InitiatedBy:       initiatedBy,
		InitiatorRole:     role,
		InitiatorBranchID: branchID,
		Channel:           aggregate.ChannelAPI,
		RequestID:         requestIDFromContext(r),
	})
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

type withdrawalRequest struct {
	DebitAccountID uuid.UUID `json:"debit_account_id"`
	AmountKobo     int64     `json:"amount_kobo"`
	AmountNaira    float64   `json:"amount_naira"`
	Currency       string    `json:"currency"`
	Narration      string    `json:"narration"`
	Reference      string    `json:"reference"`
}

// Withdrawal handles POST /api/v1/transactions/withdrawal
func (h *TransactionHandler) Withdrawal(w http.ResponseWriter, r *http.Request) {
	var req withdrawalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	initiatedBy, role, branchID, err := initiatorFromContext(r)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	amountKobo := req.AmountKobo
	if amountKobo == 0 && req.AmountNaira > 0 {
		amountKobo = int64(req.AmountNaira * 100)
	}

	result, err := h.withdrawal.Handle(r.Context(), commands.WithdrawalCommand{
		IdempotencyKey:    r.Header.Get("X-Idempotency-Key"),
		DebitAccountID:    req.DebitAccountID,
		SuspenseAccountID: h.cashSuspenseID,
		AmountKobo:        amountKobo,
		Currency:          money.Currency(req.Currency),
		Narration:         req.Narration,
		Reference:         req.Reference,
		InitiatedBy:       initiatedBy,
		InitiatorRole:     role,
		InitiatorBranchID: branchID,
		Channel:           aggregate.ChannelAPI,
		RequestID:         requestIDFromContext(r),
	})
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

// GetTransaction handles GET /api/v1/transactions/{id}
func (h *TransactionHandler) GetTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "transaction ID must be a valid UUID")
		return
	}

	txn, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, txn)
}

// ListAccountTransactions handles GET /api/v1/accounts/{id}/transactions
func (h *TransactionHandler) ListAccountTransactions(w http.ResponseWriter, r *http.Request) {
	accountID, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "account ID must be a valid UUID")
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	txns, total, err := h.projection.ListByAccount(r.Context(), accountID, limit, offset)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":   txns,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// ── Helpers ───────────────────────────────────────────────────────────────

// initiatorFromContext resolves the caller's UUID, role, and branch from the
// JWT claims injected by auth.Middleware — every mutating transaction is
// attributed to the authenticated caller (auth.api_clients.id), and the role
// decides whether it posts immediately or needs maker-checker approval.
func initiatorFromContext(r *http.Request) (uuid.UUID, auth.Role, *uuid.UUID, error) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		return uuid.Nil, "", nil, errors.New(errors.CodeValidation, "no authenticated caller in request context")
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, "", nil, errors.New(errors.CodeValidation, "authenticated caller subject is not a valid UUID")
	}
	return id, claims.Role, claims.BranchID, nil
}

func requestIDFromContext(r *http.Request) string {
	id, _ := r.Context().Value(middleware.RequestIDKey).(string)
	return id
}
