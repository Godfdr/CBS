package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	approvalservice "github.com/cbs/core/internal/approvals/service"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/auth"
	"github.com/google/uuid"
)

// ApprovalHandler handles the maker-checker pending approval queue.
type ApprovalHandler struct {
	svc *approvalservice.Service
}

func NewApprovalHandler(svc *approvalservice.Service) *ApprovalHandler {
	return &ApprovalHandler{svc: svc}
}

// ListPending handles GET /api/v1/approvals — the "Pending Approvals" queue.
// Branch-scoped roles (branch_manager, second_signatory, teller, staff) only
// see their own branch's queue; bank-wide roles see everything.
func (h *ApprovalHandler) ListPending(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeErrorFromDomain(w, errors.New(errors.CodeValidation, "no authenticated caller in request context"))
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	pending, total, err := h.svc.ListPending(r.Context(), claims.Role, claims.BranchID, limit, offset)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":   pending,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetApproval handles GET /api/v1/approvals/{id}
func (h *ApprovalHandler) GetApproval(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "approval ID must be a valid UUID")
		return
	}

	approval, signoffs, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"approval": approval,
		"signoffs": signoffs,
	})
}

type decisionRequest struct {
	Comment string `json:"comment"`
}

// Approve handles POST /api/v1/approvals/{id}/approve
func (h *ApprovalHandler) Approve(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "approval ID must be a valid UUID")
		return
	}

	var req decisionRequest
	_ = json.NewDecoder(r.Body).Decode(&req) // comment is optional

	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeErrorFromDomain(w, errors.New(errors.CodeValidation, "no authenticated caller in request context"))
		return
	}
	approverID, err := uuid.Parse(claims.Subject)
	if err != nil {
		writeErrorFromDomain(w, errors.New(errors.CodeValidation, "authenticated caller subject is not a valid UUID"))
		return
	}

	approval, err := h.svc.Approve(r.Context(), id, approverID, claims.Role, req.Comment)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approval)
}

// Reject handles POST /api/v1/approvals/{id}/reject
func (h *ApprovalHandler) Reject(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "approval ID must be a valid UUID")
		return
	}

	var req decisionRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeErrorFromDomain(w, errors.New(errors.CodeValidation, "no authenticated caller in request context"))
		return
	}
	approverID, err := uuid.Parse(claims.Subject)
	if err != nil {
		writeErrorFromDomain(w, errors.New(errors.CodeValidation, "authenticated caller subject is not a valid UUID"))
		return
	}

	approval, err := h.svc.Reject(r.Context(), id, approverID, claims.Role, req.Comment)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approval)
}
