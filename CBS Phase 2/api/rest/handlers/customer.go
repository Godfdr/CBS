package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/cbs/core/internal/identity/commands"
	"github.com/cbs/core/internal/identity/projections"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// CustomerHandler handles all customer HTTP endpoints.
type CustomerHandler struct {
	createHandler   *commands.CreateCustomerHandler
	updateKYC       *commands.UpdateKYCHandler
	freezeHandler   *commands.FreezeCustomerHandler
	projection      *projections.CustomerProjection
}

func NewCustomerHandler(
	create *commands.CreateCustomerHandler,
	kyc *commands.UpdateKYCHandler,
	freeze *commands.FreezeCustomerHandler,
	proj *projections.CustomerProjection,
) *CustomerHandler {
	return &CustomerHandler{
		createHandler: create,
		updateKYC:     kyc,
		freezeHandler: freeze,
		projection:    proj,
	}
}

// CreateCustomer handles POST /api/v1/customers
func (h *CustomerHandler) CreateCustomer(w http.ResponseWriter, r *http.Request) {
	var cmd commands.CreateCustomerCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	// Idempotency key from header (client must supply for safe retries)
	cmd.IdempotencyKey = r.Header.Get("X-Idempotency-Key")

	result, err := h.createHandler.Handle(r.Context(), cmd)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, result)
}

// GetCustomer handles GET /api/v1/customers/{id}
func (h *CustomerHandler) GetCustomer(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "customer ID must be a valid UUID")
		return
	}

	customer, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusOK, customer)
}

// ListCustomers handles GET /api/v1/customers
func (h *CustomerHandler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	customers, total, err := h.projection.List(r.Context(), projections.ListParams{
		Limit:  limit,
		Offset: offset,
		Search: r.URL.Query().Get("search"),
	})
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data":   customers,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// UpdateKYC handles PATCH /api/v1/customers/{id}/kyc
func (h *CustomerHandler) UpdateKYC(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "customer ID must be a valid UUID")
		return
	}

	var cmd commands.UpdateKYCCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	cmd.CustomerID = id

	if err := h.updateKYC.Handle(r.Context(), cmd); err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	// Return updated customer
	customer, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, customer)
}

// FreezeCustomer handles POST /api/v1/customers/{id}/freeze
func (h *CustomerHandler) FreezeCustomer(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "customer ID must be a valid UUID")
		return
	}

	var cmd commands.FreezeCustomerCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	cmd.CustomerID = id

	if err := h.freezeHandler.Handle(r.Context(), cmd); err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "frozen"})
}

// UnfreezeCustomer handles POST /api/v1/customers/{id}/unfreeze
func (h *CustomerHandler) UnfreezeCustomer(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{
		"status": "not_implemented",
		"note":   "Unfreeze command — wire in next iteration",
	})
}

// ── Helpers ───────────────────────────────────────────────────────────────

func parseUUID(r *http.Request, param string) (uuid.UUID, error) {
	return uuid.Parse(chi.URLParam(r, param))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{
		"error":   code,
		"message": message,
	})
}

func writeErrorFromDomain(w http.ResponseWriter, err error) {
	if de, ok := err.(*errors.DomainError); ok {
		switch de.Code {
		case errors.CodeNotFound:
			writeError(w, http.StatusNotFound, string(de.Code), de.Message)
		case errors.CodeAlreadyExists:
			writeError(w, http.StatusConflict, string(de.Code), de.Message)
		case errors.CodeValidation, errors.CodeKYCInsufficient,
			errors.CodeCurrencyMismatch, errors.CodeImbalancedEntries:
			writeError(w, http.StatusUnprocessableEntity, string(de.Code), de.Message)
		case errors.CodeInsufficientFunds, errors.CodeLimitExceeded:
			writeError(w, http.StatusUnprocessableEntity, string(de.Code), de.Message)
		case errors.CodeAccountFrozen, errors.CodeAccountClosed:
			writeError(w, http.StatusUnprocessableEntity, string(de.Code), de.Message)
		case errors.CodeOptimisticLock:
			writeError(w, http.StatusConflict, string(de.Code), de.Message)
		case errors.CodeIdempotencyConflict:
			writeError(w, http.StatusConflict, string(de.Code), de.Message)
		case errors.CodeForbidden:
			writeError(w, http.StatusForbidden, string(de.Code), de.Message)
		default:
			writeError(w, http.StatusInternalServerError, string(de.Code), de.Message)
		}
		return
	}
	writeError(w, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
}
