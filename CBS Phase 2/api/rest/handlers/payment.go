package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/cbs/core/internal/payments/commands"
	"github.com/cbs/core/internal/payments/projections"
	"github.com/cbs/core/internal/shared/money"
	"github.com/google/uuid"
)

// PaymentHandler handles all payment HTTP endpoints.
type PaymentHandler struct {
	sendHandler    *commands.SendPaymentHandler
	receiveHandler *commands.ReceivePaymentHandler
	projection     *projections.PaymentProjection
	nostroAcctID   uuid.UUID // default nostro account for outbound payments
	vostroAcctID   uuid.UUID // default vostro account for inbound simulation
}

func NewPaymentHandler(
	send *commands.SendPaymentHandler,
	receive *commands.ReceivePaymentHandler,
	proj *projections.PaymentProjection,
	nostroAcctID, vostroAcctID uuid.UUID,
) *PaymentHandler {
	return &PaymentHandler{
		sendHandler: send, receiveHandler: receive, projection: proj,
		nostroAcctID: nostroAcctID, vostroAcctID: vostroAcctID,
	}
}

type sendPaymentRequest struct {
	CustomerAccountID         string  `json:"customer_account_id"`
	AmountKobo                int64   `json:"amount_kobo"`
	AmountNaira               float64 `json:"amount_naira"`
	Currency                  string  `json:"currency"`
	CounterpartyAccountNumber string  `json:"counterparty_account_number"`
	CounterpartyBankCode      string  `json:"counterparty_bank_code"`
	CounterpartyBankName      string  `json:"counterparty_bank_name"`
	CounterpartyName          string  `json:"counterparty_name"`
	Narration                 string  `json:"narration"`
}

// Send handles POST /api/v1/payments/send — outbound interbank payment.
func (h *PaymentHandler) Send(w http.ResponseWriter, r *http.Request) {
	var req sendPaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	acctID, err := uuid.Parse(req.CustomerAccountID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_customer_account_id", "must be a valid UUID")
		return
	}

	amountKobo := req.AmountKobo
	if amountKobo == 0 && req.AmountNaira > 0 {
		amountKobo = int64(req.AmountNaira * 100)
	}

	currency := money.NGN
	if req.Currency != "" {
		currency = money.Currency(req.Currency)
	}

	idempotencyKey := r.Header.Get("X-Idempotency-Key")
	if idempotencyKey == "" {
		writeError(w, http.StatusBadRequest, "missing_idempotency_key", "X-Idempotency-Key header is required")
		return
	}

	initiatedBy, role, branchID, err := initiatorFromContext(r)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	result, err := h.sendHandler.Handle(r.Context(), commands.SendPaymentCommand{
		IdempotencyKey:            idempotencyKey,
		CustomerAccountID:         acctID,
		NostroAccountID:           h.nostroAcctID,
		AmountKobo:                amountKobo,
		Currency:                  currency,
		CounterpartyAccountNumber: req.CounterpartyAccountNumber,
		CounterpartyBankCode:      req.CounterpartyBankCode,
		CounterpartyBankName:      req.CounterpartyBankName,
		CounterpartyName:          req.CounterpartyName,
		Narration:                 req.Narration,
		InitiatedBy:               initiatedBy,
		InitiatorRole:             role,
		InitiatorBranchID:         branchID,
		RequestID:                 r.Header.Get("X-Request-ID"),
	})
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

type receivePaymentRequest struct {
	CustomerAccountID         string  `json:"customer_account_id"`
	AmountKobo                int64   `json:"amount_kobo"`
	AmountNaira               float64 `json:"amount_naira"`
	Currency                  string  `json:"currency"`
	CounterpartyAccountNumber string  `json:"counterparty_account_number"`
	CounterpartyBankCode      string  `json:"counterparty_bank_code"`
	CounterpartyBankName      string  `json:"counterparty_bank_name"`
	CounterpartyName          string  `json:"counterparty_name"`
	Narration                 string  `json:"narration"`
}

// Receive handles POST /api/v1/payments/receive — simulated inbound interbank payment.
// In production this endpoint would be a webhook called by the real payment rail.
func (h *PaymentHandler) Receive(w http.ResponseWriter, r *http.Request) {
	var req receivePaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	acctID, err := uuid.Parse(req.CustomerAccountID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_customer_account_id", "must be a valid UUID")
		return
	}

	amountKobo := req.AmountKobo
	if amountKobo == 0 && req.AmountNaira > 0 {
		amountKobo = int64(req.AmountNaira * 100)
	}

	currency := money.NGN
	if req.Currency != "" {
		currency = money.Currency(req.Currency)
	}

	idempotencyKey := r.Header.Get("X-Idempotency-Key")
	if idempotencyKey == "" {
		writeError(w, http.StatusBadRequest, "missing_idempotency_key", "X-Idempotency-Key header is required")
		return
	}

	initiatedBy, role, branchID, err := initiatorFromContext(r)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	result, err := h.receiveHandler.Handle(r.Context(), commands.ReceivePaymentCommand{
		IdempotencyKey:            idempotencyKey,
		CustomerAccountID:         acctID,
		VostroAccountID:           h.vostroAcctID,
		AmountKobo:                amountKobo,
		Currency:                  currency,
		CounterpartyAccountNumber: req.CounterpartyAccountNumber,
		CounterpartyBankCode:      req.CounterpartyBankCode,
		CounterpartyBankName:      req.CounterpartyBankName,
		CounterpartyName:          req.CounterpartyName,
		Narration:                 req.Narration,
		InitiatedBy:               initiatedBy,
		InitiatorRole:             role,
		InitiatorBranchID:         branchID,
		RequestID:                 r.Header.Get("X-Request-ID"),
	})
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// GetPayment handles GET /api/v1/payments/{id}
func (h *PaymentHandler) GetPayment(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "payment ID must be a valid UUID")
		return
	}

	payment, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusOK, payment)
}

// ListPayments handles GET /api/v1/payments
func (h *PaymentHandler) ListPayments(w http.ResponseWriter, r *http.Request) {
	direction := r.URL.Query().Get("direction")
	status := r.URL.Query().Get("status")

	payments, total, err := h.projection.List(r.Context(), direction, status, 20, 0)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data":  payments,
		"total": total,
	})
}
