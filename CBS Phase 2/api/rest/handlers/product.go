package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/cbs/core/internal/products/commands"
	"github.com/cbs/core/internal/products/projections"
	"github.com/cbs/core/internal/products/repository"
)

// ProductHandler handles all product HTTP endpoints.
type ProductHandler struct {
	createHandler      *commands.CreateProductHandler
	activateHandler    *commands.ActivateProductHandler
	deactivateHandler  *commands.DeactivateProductHandler
	discontinueHandler *commands.DiscontinueProductHandler
	addInterestRule    *commands.AddInterestRuleHandler
	removeInterestRule *commands.RemoveInterestRuleHandler
	addFeeRule         *commands.AddFeeRuleHandler
	removeFeeRule      *commands.RemoveFeeRuleHandler
	projection         *projections.ProductProjection
	rules              *repository.RulesRepository
}

func NewProductHandler(
	create *commands.CreateProductHandler,
	activate *commands.ActivateProductHandler,
	deactivate *commands.DeactivateProductHandler,
	discontinue *commands.DiscontinueProductHandler,
	addInterestRule *commands.AddInterestRuleHandler,
	removeInterestRule *commands.RemoveInterestRuleHandler,
	addFeeRule *commands.AddFeeRuleHandler,
	removeFeeRule *commands.RemoveFeeRuleHandler,
	proj *projections.ProductProjection,
	rules *repository.RulesRepository,
) *ProductHandler {
	return &ProductHandler{
		createHandler:      create,
		activateHandler:    activate,
		deactivateHandler:  deactivate,
		discontinueHandler: discontinue,
		addInterestRule:    addInterestRule,
		removeInterestRule: removeInterestRule,
		addFeeRule:         addFeeRule,
		removeFeeRule:      removeFeeRule,
		projection:         proj,
		rules:              rules,
	}
}

// CreateProduct handles POST /api/v1/products
func (h *ProductHandler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var cmd commands.CreateProductCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	cmd.IdempotencyKey = r.Header.Get("X-Idempotency-Key")

	result, err := h.createHandler.Handle(r.Context(), cmd)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

// GetProduct handles GET /api/v1/products/{id}
func (h *ProductHandler) GetProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}

	product, err := h.projection.FindByID(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, product)
}

// ListProducts handles GET /api/v1/products
func (h *ProductHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	products, total, err := h.projection.List(r.Context(), projections.ListParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":   products,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// ActivateProduct handles POST /api/v1/products/{id}/activate
func (h *ProductHandler) ActivateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}
	if err := h.activateHandler.Handle(r.Context(), commands.ActivateProductCommand{ProductID: id}); err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "active"})
}

// DeactivateProduct handles POST /api/v1/products/{id}/deactivate
func (h *ProductHandler) DeactivateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}
	if err := h.deactivateHandler.Handle(r.Context(), commands.DeactivateProductCommand{ProductID: id}); err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "inactive"})
}

// DiscontinueProduct handles POST /api/v1/products/{id}/discontinue
func (h *ProductHandler) DiscontinueProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}
	if err := h.discontinueHandler.Handle(r.Context(), commands.DiscontinueProductCommand{ProductID: id}); err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "discontinued"})
}

// AddInterestRule handles POST /api/v1/products/{id}/interest-rules
func (h *ProductHandler) AddInterestRule(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}

	var cmd commands.AddInterestRuleCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	cmd.ProductID = id

	rule, err := h.addInterestRule.Handle(r.Context(), cmd)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

// ListInterestRules handles GET /api/v1/products/{id}/interest-rules
func (h *ProductHandler) ListInterestRules(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}

	rules, err := h.rules.ListInterestRules(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rules})
}

// RemoveInterestRule handles DELETE /api/v1/products/{id}/interest-rules/{ruleID}
func (h *ProductHandler) RemoveInterestRule(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}
	ruleID, err := parseUUID(r, "ruleID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "rule ID must be a valid UUID")
		return
	}

	if err := h.removeInterestRule.Handle(r.Context(), commands.RemoveInterestRuleCommand{ProductID: id, RuleID: ruleID}); err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

// AddFeeRule handles POST /api/v1/products/{id}/fee-rules
func (h *ProductHandler) AddFeeRule(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}

	var cmd commands.AddFeeRuleCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	cmd.ProductID = id

	rule, err := h.addFeeRule.Handle(r.Context(), cmd)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

// ListFeeRules handles GET /api/v1/products/{id}/fee-rules
func (h *ProductHandler) ListFeeRules(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}

	rules, err := h.rules.ListFeeRules(r.Context(), id)
	if err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rules})
}

// RemoveFeeRule handles DELETE /api/v1/products/{id}/fee-rules/{ruleID}
func (h *ProductHandler) RemoveFeeRule(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "product ID must be a valid UUID")
		return
	}
	ruleID, err := parseUUID(r, "ruleID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "rule ID must be a valid UUID")
		return
	}

	if err := h.removeFeeRule.Handle(r.Context(), commands.RemoveFeeRuleCommand{ProductID: id, RuleID: ruleID}); err != nil {
		writeErrorFromDomain(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}
