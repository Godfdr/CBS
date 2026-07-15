package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/cbs/core/internal/ledger/commands"
	"github.com/cbs/core/internal/ledger/projections"
)

// LedgerHandler handles all ledger HTTP endpoints.
type LedgerHandler struct {
	postEntry    *commands.PostEntryHandler
	settleEntry  *commands.SettleEntryHandler
	reverseEntry *commands.ReverseEntryHandler
	projection   *projections.EntryProjection
}

func NewLedgerHandler(
	postEntry *commands.PostEntryHandler,
	settleEntry *commands.SettleEntryHandler,
	reverseEntry *commands.ReverseEntryHandler,
	proj *projections.EntryProjection,
) *LedgerHandler {
	return &LedgerHandler{
		postEntry:    postEntry,
		settleEntry:  settleEntry,
		reverseEntry: reverseEntry,
		projection:   proj,
	}
}

// PostEntry handles POST /api/v1/ledger/entries
func (h *LedgerHandler) PostEntry(w http.ResponseWriter, r *http.Request) {
	var cmd commands.PostEntryCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	cmd.IdempotencyKey = r.Header.Get("X-Idempotency-Key")

	result, err := h.postEntry.Handle(r.Context(), cmd)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, result)
}

// SettleEntry handles POST /api/v1/ledger/entries/{id}/settle
func (h *LedgerHandler) SettleEntry(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "entry ID must be a valid UUID")
		return
	}

	if err := h.settleEntry.Handle(r.Context(), commands.SettleEntryCommand{EntryID: id}); err != nil {
		writeErrorFromDomain(w, err)
		return
	}

	entry, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

// ReverseEntry handles POST /api/v1/ledger/entries/{id}/reverse
func (h *LedgerHandler) ReverseEntry(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "entry ID must be a valid UUID")
		return
	}

	var cmd commands.ReverseEntryCommand
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	cmd.EntryID = id

	result, err := h.reverseEntry.Handle(r.Context(), cmd)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// GetEntry handles GET /api/v1/ledger/entries/{id}
func (h *LedgerHandler) GetEntry(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "entry ID must be a valid UUID")
		return
	}

	entry, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

// ListAccountEntries handles GET /api/v1/accounts/{id}/entries
func (h *LedgerHandler) ListAccountEntries(w http.ResponseWriter, r *http.Request) {
	accountID, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "account ID must be a valid UUID")
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	entries, err := h.projection.ListByAccount(r.Context(), accountID, limit, offset)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":   entries,
		"limit":  limit,
		"offset": offset,
	})
}

// TrialBalance handles GET /api/v1/ledger/trial-balance
func (h *LedgerHandler) TrialBalance(w http.ResponseWriter, r *http.Request) {
	rows, err := h.projection.TrialBalance(r.Context())
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	summary, err := h.projection.TrialBalanceCheck(r.Context())
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": rows, "summary": summary})
}
