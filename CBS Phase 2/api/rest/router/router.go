// Package router wires all HTTP routes and middleware for the CBS API.
package router

import (
	"net/http"

	"github.com/cbs/core/api/rest/handlers"
	"github.com/cbs/core/api/rest/middleware"
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
)

// New constructs the full HTTP router with all routes and middleware.
func New(health *handlers.HealthHandler, customer *handlers.CustomerHandler, account *handlers.AccountHandler, product *handlers.ProductHandler, ledger *handlers.LedgerHandler) http.Handler {
	r := chi.NewRouter()

	// ── Global middleware ─────────────────────────────────────────────────
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(chiMiddleware.RealIP)
	r.Use(chiMiddleware.CleanPath)
	r.Use(chiMiddleware.StripSlashes)

	// ── Public routes ─────────────────────────────────────────────────────
	r.Get("/health", health.ServeHTTP)
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"service":"CBS Core Banking System","version":"1.0.0","status":"running"}`)) //nolint:errcheck
	})

	// ── API v1 ────────────────────────────────────────────────────────────
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(middleware.ContentTypeJSON)

		// ── Identity (Phase 2 — LIVE) ─────────────────────────────────
		r.Route("/customers", func(r chi.Router) {
			r.Get("/", customer.ListCustomers)
			r.Post("/", customer.CreateCustomer)
			r.Get("/{id}", customer.GetCustomer)
			r.Patch("/{id}/kyc", customer.UpdateKYC)
			r.Post("/{id}/freeze", customer.FreezeCustomer)
			r.Post("/{id}/unfreeze", customer.UnfreezeCustomer)
			r.Get("/{id}/accounts", account.ListCustomerAccounts)
		})

		// ── Accounts (Phase 3 — LIVE) ──────────────────────────────────
		r.Route("/accounts", func(r chi.Router) {
			r.Post("/", account.OpenAccount)
			r.Get("/", account.ListAccounts)
			r.Get("/{id}", account.GetAccount)
			r.Get("/{id}/balance", account.GetBalance)
			r.Get("/{id}/entries", ledger.ListAccountEntries)
			r.Patch("/{id}/limits", account.UpdateLimits)
			r.Post("/{id}/freeze", account.FreezeAccount)
			r.Post("/{id}/unfreeze", account.UnfreezeAccount)
		})

		// ── Products (Phase 4 — LIVE) ──────────────────────────────────
		r.Route("/products", func(r chi.Router) {
			r.Post("/", product.CreateProduct)
			r.Get("/", product.ListProducts)
			r.Get("/{id}", product.GetProduct)
			r.Post("/{id}/activate", product.ActivateProduct)
			r.Post("/{id}/deactivate", product.DeactivateProduct)
			r.Post("/{id}/discontinue", product.DiscontinueProduct)
			r.Post("/{id}/interest-rules", product.AddInterestRule)
			r.Get("/{id}/interest-rules", product.ListInterestRules)
			r.Delete("/{id}/interest-rules/{ruleID}", product.RemoveInterestRule)
			r.Post("/{id}/fee-rules", product.AddFeeRule)
			r.Get("/{id}/fee-rules", product.ListFeeRules)
			r.Delete("/{id}/fee-rules/{ruleID}", product.RemoveFeeRule)
		})

		// ── Ledger (Phase 5 — LIVE) ────────────────────────────────────
		r.Route("/ledger", func(r chi.Router) {
			r.Get("/trial-balance", ledger.TrialBalance)
			r.Post("/entries", ledger.PostEntry)
			r.Get("/entries/{id}", ledger.GetEntry)
			r.Post("/entries/{id}/settle", ledger.SettleEntry)
			r.Post("/entries/{id}/reverse", ledger.ReverseEntry)
		})

		// ── Transactions (Phase 6) ────────────────────────────────────
		r.Route("/transactions", func(r chi.Router) {
			r.Post("/deposit", placeholder("deposit — Phase 6"))
			r.Post("/withdrawal", placeholder("withdrawal — Phase 6"))
			r.Post("/transfer", placeholder("transfer — Phase 6"))
			r.Get("/{id}", placeholder("get transaction — Phase 6"))
		})

		// ── Payments (Phase 7) ────────────────────────────────────────
		r.Route("/payments", func(r chi.Router) {
			r.Post("/send", placeholder("send payment — Phase 7"))
			r.Post("/receive", placeholder("receive payment — Phase 7"))
			r.Get("/{id}", placeholder("get payment — Phase 7"))
		})
	})

	return r
}

func placeholder(label string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		w.Write([]byte(`{"status":"not_implemented","endpoint":"` + label + `"}`)) //nolint:errcheck
	}
}

// Options holds the production middleware configuration for the router.
type Options struct {
	AuthConfig           auth.Config
	RateLimiter          *ratelimit.Limiter
	AuditLogger          *audit.Logger
	TransactionRateLimit ratelimit.Config
	GlobalRateLimit      ratelimit.Config
}
