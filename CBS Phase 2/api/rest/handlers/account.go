package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/cbs/core/internal/accounts/commands"
	"github.com/cbs/core/internal/accounts/projections"
)

// AccountHandler handles all account HTTP endpoints.
type AccountHandler struct {
	openHandler     *commands.OpenAccountHandler
	freezeHandler   *commands.FreezeAccountHandler
	unfreezeHandler *commands.UnfreezeAccountHandler
	limitsHandler   *commands.UpdateLimitsHandler
	projection      *projections.AccountProjection
}

func NewAccountHandler(
	open *commands.OpenAccountHandler,
	freeze *commands.FreezeAccountHandler,
	unfreeze *commands.UnfreezeAccountHandler,
	limits *commands.UpdateLimitsHandler,
	proj *projections.AccountProjection,
) *AccountHandler {
	return &AccountHandler{
		openHandler:     open,
		freezeHandler:   freeze,
		unfreezeHandler: unfreeze,
		limitsHandler:   limits,
		projection:      proj,
	}
}

// OpenAccount handles POST /api/v1/accounts
func (h *AccountHandler) OpenAccount(w http.ResponseWriter, r *http.Request) {
	var cmd commands.OpenAccountCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	cmd.IdempotencyKey = r.Header.Get("X-Idempotency-Key")

	result, err := h.openHandler.Handle(r.Context(), cmd)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

// GetAccount handles GET /api/v1/accounts/{id}
func (h *AccountHandler) GetAccount(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "account ID must be a valid UUID")
		return
	}

	account, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

// ListAccounts handles GET /api/v1/accounts
func (h *AccountHandler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	accounts, total, err := h.projection.List(r.Context(), projections.ListParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":   accounts,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// ListCustomerAccounts handles GET /api/v1/customers/{id}/accounts
func (h *AccountHandler) ListCustomerAccounts(w http.ResponseWriter, r *http.Request) {
	customerID, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "customer ID must be a valid UUID")
		return
	}

	accounts, err := h.projection.ListByCustomer(r.Context(), customerID)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": accounts})
}

// FreezeAccount handles POST /api/v1/accounts/{id}/freeze
func (h *AccountHandler) FreezeAccount(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "account ID must be a valid UUID")
		return
	}

	var cmd commands.FreezeAccountCommand
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	cmd.AccountID = id

	if err := h.freezeHandler.Handle(r.Context(), cmd); err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "frozen"})
}

// UnfreezeAccount handles POST /api/v1/accounts/{id}/unfreeze
func (h *AccountHandler) UnfreezeAccount(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "account ID must be a valid UUID")
		return
	}

	if err := h.unfreezeHandler.Handle(r.Context(), commands.UnfreezeAccountCommand{AccountID: id}); err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "active"})
}

// UpdateLimits handles PATCH /api/v1/accounts/{id}/limits
func (h *AccountHandler) UpdateLimits(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "account ID must be a valid UUID")
		return
	}

	var cmd commands.UpdateLimitsCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	cmd.AccountID = id

	if err := h.limitsHandler.Handle(r.Context(), cmd); err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	account, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

// GetBalance handles GET /api/v1/accounts/{id}/balance
func (h *AccountHandler) GetBalance(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "account ID must be a valid UUID")
		return
	}

	balance, err := h.projection.GetBalance(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, balance)
}
