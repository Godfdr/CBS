package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cbs/core/api/rest/handlers"
	"github.com/cbs/core/api/rest/router"
	accountscommands "github.com/cbs/core/internal/accounts/commands"
	accountsprojections "github.com/cbs/core/internal/accounts/projections"
	accountsrepository "github.com/cbs/core/internal/accounts/repository"
	approvalsrepository "github.com/cbs/core/internal/approvals/repository"
	approvalsservice "github.com/cbs/core/internal/approvals/service"
	"github.com/cbs/core/config"
	"github.com/cbs/core/internal/identity/commands"
	"github.com/cbs/core/internal/identity/projections"
	"github.com/cbs/core/internal/identity/repository"
	ledgercommands "github.com/cbs/core/internal/ledger/commands"
	ledgerprojections "github.com/cbs/core/internal/ledger/projections"
	ledgerrepository "github.com/cbs/core/internal/ledger/repository"
	productscommands "github.com/cbs/core/internal/products/commands"
	productsprojections "github.com/cbs/core/internal/products/projections"
	productsrepository "github.com/cbs/core/internal/products/repository"
	paymentscommands "github.com/cbs/core/internal/payments/commands"
	paymentsprojections "github.com/cbs/core/internal/payments/projections"
	paymentsrepository "github.com/cbs/core/internal/payments/repository"
	txncommands "github.com/cbs/core/internal/transactions/commands"
	txnprojections "github.com/cbs/core/internal/transactions/projections"
	txnrepository "github.com/cbs/core/internal/transactions/repository"
	"github.com/cbs/core/pkg/audit"
	"github.com/cbs/core/pkg/auth"
	"github.com/cbs/core/pkg/eventstore"
	"github.com/cbs/core/pkg/kafka"
	"github.com/cbs/core/pkg/ledgerfeed"
	"github.com/cbs/core/pkg/logger"
	"github.com/cbs/core/pkg/outbox"
	"github.com/cbs/core/pkg/postgres"
	"github.com/cbs/core/pkg/ratelimit"
	"github.com/cbs/core/pkg/reconciliation"
	"github.com/cbs/core/pkg/redis"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger.Init(logger.Config{Level: cfg.Logger.Level, Pretty: cfg.Logger.Pretty})
	log.Info().Msg("CBS Core Banking System starting")

	ctx := context.Background()

	// ── PostgreSQL ────────────────────────────────────────────────────────
	db, err := postgres.Connect(ctx, postgres.Config{
		Host: cfg.Postgres.Host, Port: cfg.Postgres.Port,
		Database: cfg.Postgres.Database, User: cfg.Postgres.User,
		Password: cfg.Postgres.Password, SSLMode: cfg.Postgres.SSLMode,
		MaxConns: cfg.Postgres.MaxConns, MinConns: cfg.Postgres.MinConns,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("PostgreSQL connection failed")
	}
	defer db.Close()
	log.Info().Msg("PostgreSQL connected")

	// ── RBAC — staff role capabilities and approval ceilings ──────────────
	rbacRegistry, err := auth.LoadRegistry(ctx, db)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load auth.role_limits — has migration 005 been applied?")
	}
	log.Info().Msg("RBAC registry loaded")

	// ── Redis ─────────────────────────────────────────────────────────────
	rdb, err := redis.Connect(ctx, redis.Config{
		Host: cfg.Redis.Host, Port: cfg.Redis.Port,
		Password: cfg.Redis.Password, DB: cfg.Redis.DB,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("Redis connection failed")
	}
	log.Info().Msg("Redis connected")

	// ── EventStoreDB ──────────────────────────────────────────────────────
	es, err := eventstore.Connect(eventstore.Config{
		ConnectionString: cfg.EventStore.ConnectionString,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("EventStoreDB connection failed")
	}
	log.Info().Msg("EventStoreDB connected")

	// ── Kafka producer ────────────────────────────────────────────────────
	kafkaProducer := kafka.NewProducer(kafka.Config{Brokers: cfg.Kafka.Brokers})
	defer kafkaProducer.Close()
	log.Info().Strs("brokers", cfg.Kafka.Brokers).Msg("Kafka producer ready")

	// ── Cross-cutting infrastructure ──────────────────────────────────────
	outboxWriter := outbox.NewWriter(db)
	outboxWorker := outbox.NewWorker(db, kafkaProducer, 1*time.Second, 50)
	auditLogger  := audit.NewLogger(db)
	rateLimiter  := ratelimit.NewLimiter(rdb.UnderlyingClient())

	authSecret := cfg.Auth.Secret
	if authSecret == "" {
		log.Fatal().Msg("CBS_AUTH_SECRET is required — minimum 32 characters")
	}
	authCfg := auth.Config{
		Secret:      authSecret,
		TokenExpiry: 8 * time.Hour,
		// /api/v1/ledger/stream verifies its own token from a query param
		// (browsers can't set an Authorization header on a WebSocket
		// handshake) — it must skip the header-based middleware entirely.
		SkipPaths: []string{"/health", "/", "/auth/token", "/api/v1/ledger/stream"},
	}

	// ── Identity (Phase 2) ────────────────────────────────────────────────
	customerRepo   := repository.NewCustomerRepository(es, db)
	cifGenerator   := repository.NewCIFGenerator(db)
	customerProj   := projections.NewCustomerProjection(db)
	createCustomer := commands.NewCreateCustomerHandler(customerRepo, customerProj, cifGenerator, rdb)
	updateKYC      := commands.NewUpdateKYCHandler(customerRepo, customerProj)
	freezeCustomer := commands.NewFreezeCustomerHandler(customerRepo, customerProj)

	// ── Accounts (Phase 3) ────────────────────────────────────────────────
	accountRepo     := accountsrepository.NewAccountRepository(es)
	accountNumGen   := accountsrepository.NewAccountNumberGenerator(db)
	eligibility     := accountsrepository.NewEligibilityChecker(db)
	accountProj     := accountsprojections.NewAccountProjection(db)
	openAccount     := accountscommands.NewOpenAccountHandler(accountRepo, accountProj, accountNumGen, eligibility, rdb)
	freezeAccount   := accountscommands.NewFreezeAccountHandler(accountRepo, accountProj)
	unfreezeAccount := accountscommands.NewUnfreezeAccountHandler(accountRepo, accountProj)
	updateLimits    := accountscommands.NewUpdateLimitsHandler(accountRepo, accountProj)

	// ── Products (Phase 4) ────────────────────────────────────────────────
	productRepo        := productsrepository.NewProductRepository(es)
	rulesRepo          := productsrepository.NewRulesRepository(db)
	productProj        := productsprojections.NewProductProjection(db)
	createProduct      := productscommands.NewCreateProductHandler(productRepo, productProj, rdb)
	activateProduct    := productscommands.NewActivateProductHandler(productRepo, productProj)
	deactivateProduct  := productscommands.NewDeactivateProductHandler(productRepo, productProj)
	discontinueProduct := productscommands.NewDiscontinueProductHandler(productRepo, productProj)
	addInterestRule    := productscommands.NewAddInterestRuleHandler(productProj, rulesRepo)
	removeInterestRule := productscommands.NewRemoveInterestRuleHandler(rulesRepo)
	addFeeRule         := productscommands.NewAddFeeRuleHandler(productProj, rulesRepo)
	removeFeeRule      := productscommands.NewRemoveFeeRuleHandler(rulesRepo)

	// ── Ledger (Phase 5) ──────────────────────────────────────────────────
	ledgerFeed   := ledgerfeed.NewHub()
	entryRepo    := ledgerrepository.NewEntryRepository(es)
	entryProj    := ledgerprojections.NewEntryProjection(db)
	postEntry    := ledgercommands.NewPostEntryHandler(entryRepo, entryProj, rdb)
	settleEntry  := ledgercommands.NewSettleEntryHandler(entryRepo, entryProj, ledgerFeed)
	reverseEntry := ledgercommands.NewReverseEntryHandler(entryRepo, entryProj)

	// ── Approvals — maker-checker workflow ────────────────────────────────
	approvalsRepo := approvalsrepository.NewRepository(db)
	approvalsSvc := approvalsservice.NewService(approvalsRepo, rbacRegistry)

	// ── Transactions (Phase 6) ────────────────────────────────────────────
	cashSuspenseID := mustParseUUID(cfg.System.CashSuspenseAccountID, "CBS_SYSTEM_CASH_SUSPENSE_ACCOUNT_ID")
	txnRepo        := txnrepository.NewTransactionRepository(es)
	txnProj        := txnprojections.NewTransactionProjection(db)

	transferHandler := txncommands.NewTransferHandler(
		txnRepo, txnProj, accountProj, postEntry, settleEntry,
		outboxWriter, auditLogger, rdb, rbacRegistry, approvalsSvc,
	)
	depositHandler := txncommands.NewDepositHandler(
		txnRepo, txnProj, accountProj, postEntry, settleEntry,
		outboxWriter, auditLogger, rdb, rbacRegistry, approvalsSvc,
	)
	withdrawalHandler := txncommands.NewWithdrawalHandler(
		txnRepo, txnProj, accountProj, postEntry, settleEntry,
		outboxWriter, auditLogger, rdb, rbacRegistry, approvalsSvc,
	)

	// ── Payments (Phase 7) ─────────────────────────────────────────────────
	nostroID := mustParseUUID(cfg.System.NostroNGNAccountID, "CBS_SYSTEM_NOSTRO_NGN_ACCOUNT_ID")
	vostroID := mustParseUUID(cfg.System.VostroFirstBankAccountID, "CBS_SYSTEM_VOSTRO_FIRSTBANK_ACCOUNT_ID")
	paymentRepo := paymentsrepository.NewPaymentRepository(es)
	paymentProj := paymentsprojections.NewPaymentProjection(db)

	sendPaymentHandler := paymentscommands.NewSendPaymentHandler(
		paymentRepo, paymentProj, accountProj, postEntry, settleEntry,
		outboxWriter, auditLogger, rdb, rbacRegistry, approvalsSvc,
	)
	receivePaymentHandler := paymentscommands.NewReceivePaymentHandler(
		paymentRepo, paymentProj, accountProj, postEntry, settleEntry,
		outboxWriter, auditLogger, rdb, rbacRegistry, approvalsSvc,
	)

	// Register how each transaction type is re-executed once an approval
	// clears. Wired here (not inside the approvals package) so approvals
	// never needs to import the transactions/payments packages.
	approvalsSvc.RegisterExecutor("TRANSFER", func(ctx context.Context, payload json.RawMessage) (uuid.UUID, error) {
		var cmd txncommands.TransferCommand
		if err := json.Unmarshal(payload, &cmd); err != nil {
			return uuid.Nil, fmt.Errorf("unmarshal TRANSFER command: %w", err)
		}
		result, err := transferHandler.ExecuteApproved(ctx, cmd)
		if err != nil {
			return uuid.Nil, err
		}
		return result.TransactionID, nil
	})
	approvalsSvc.RegisterExecutor("DEPOSIT", func(ctx context.Context, payload json.RawMessage) (uuid.UUID, error) {
		var cmd txncommands.DepositCommand
		if err := json.Unmarshal(payload, &cmd); err != nil {
			return uuid.Nil, fmt.Errorf("unmarshal DEPOSIT command: %w", err)
		}
		result, err := depositHandler.ExecuteApproved(ctx, cmd)
		if err != nil {
			return uuid.Nil, err
		}
		return result.TransactionID, nil
	})
	approvalsSvc.RegisterExecutor("WITHDRAWAL", func(ctx context.Context, payload json.RawMessage) (uuid.UUID, error) {
		var cmd txncommands.WithdrawalCommand
		if err := json.Unmarshal(payload, &cmd); err != nil {
			return uuid.Nil, fmt.Errorf("unmarshal WITHDRAWAL command: %w", err)
		}
		result, err := withdrawalHandler.ExecuteApproved(ctx, cmd)
		if err != nil {
			return uuid.Nil, err
		}
		return result.TransactionID, nil
	})
	approvalsSvc.RegisterExecutor("SEND_PAYMENT", func(ctx context.Context, payload json.RawMessage) (uuid.UUID, error) {
		var cmd paymentscommands.SendPaymentCommand
		if err := json.Unmarshal(payload, &cmd); err != nil {
			return uuid.Nil, fmt.Errorf("unmarshal SEND_PAYMENT command: %w", err)
		}
		result, err := sendPaymentHandler.ExecuteApproved(ctx, cmd)
		if err != nil {
			return uuid.Nil, err
		}
		return result.PaymentID, nil
	})
	approvalsSvc.RegisterExecutor("RECEIVE_PAYMENT", func(ctx context.Context, payload json.RawMessage) (uuid.UUID, error) {
		var cmd paymentscommands.ReceivePaymentCommand
		if err := json.Unmarshal(payload, &cmd); err != nil {
			return uuid.Nil, fmt.Errorf("unmarshal RECEIVE_PAYMENT command: %w", err)
		}
		result, err := receivePaymentHandler.ExecuteApproved(ctx, cmd)
		if err != nil {
			return uuid.Nil, err
		}
		return result.PaymentID, nil
	})

	// ── Reconciliation read API (Phase 8) ─────────────────────────────────
	reconReader := reconciliation.NewReader(db)
	reconHandler := reconciliation.NewHandler(reconReader)

	// ── HTTP handlers ─────────────────────────────────────────────────────
	healthCheckers := map[string]handlers.HealthChecker{
		"postgres":   db,
		"redis":      rdb,
		"eventstore": es,
		"kafka":      kafkaProducer,
	}

	healthHandler      := handlers.NewHealthHandler(healthCheckers)
	tokenHandler       := auth.NewTokenHandler(db, authSecret, 8*time.Hour)
	customerHandler    := handlers.NewCustomerHandler(createCustomer, updateKYC, freezeCustomer, customerProj)
	accountHandler     := handlers.NewAccountHandler(openAccount, freezeAccount, unfreezeAccount, updateLimits, accountProj)
	productHandler     := handlers.NewProductHandler(
		createProduct, activateProduct, deactivateProduct, discontinueProduct,
		addInterestRule, removeInterestRule, addFeeRule, removeFeeRule,
		productProj, rulesRepo,
	)
	ledgerHandler      := handlers.NewLedgerHandler(postEntry, settleEntry, reverseEntry, entryProj)
	transactionHandler := handlers.NewTransactionHandler(
		transferHandler, depositHandler, withdrawalHandler, txnProj, cashSuspenseID,
	)
	paymentHandler := handlers.NewPaymentHandler(
		sendPaymentHandler, receivePaymentHandler, paymentProj, nostroID, vostroID,
	)
	feedHandler := ledgerfeed.NewHandler(ledgerFeed, authSecret)
	approvalHandler := handlers.NewApprovalHandler(approvalsSvc)

	// ── Router with auth + rate limiting + audit ──────────────────────────
	httpRouter := router.New(
		healthHandler,
		tokenHandler,
		customerHandler,
		accountHandler,
		productHandler,
		ledgerHandler,
		transactionHandler,
		paymentHandler,
		reconHandler,
		feedHandler,
		approvalHandler,
		router.Options{
			AuthConfig:  authCfg,
			RBAC:        rbacRegistry,
			RateLimiter: rateLimiter,
			AuditLogger: auditLogger,
			TransactionRateLimit: ratelimit.Config{
				Limit: 100, Window: time.Minute, KeyPrefix: "transactions",
			},
			GlobalRateLimit: ratelimit.Config{
				Limit: 500, Window: time.Minute, KeyPrefix: "global",
			},
		},
	)

	// ── HTTP server ───────────────────────────────────────────────────────
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      httpRouter,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeout) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeout) * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// ── Background workers ────────────────────────────────────────────────
	workerCtx, stopWorkers := context.WithCancel(ctx)

	go outboxWorker.Run(workerCtx)
	log.Info().Msg("outbox worker started")

	reconJob := reconciliation.NewJob(db, 5*time.Minute)
	go reconJob.Run(workerCtx)
	log.Info().Msg("reconciliation job started")

	// ── Start serving ─────────────────────────────────────────────────────
	shutdownCh := make(chan os.Signal, 1)
	signal.Notify(shutdownCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Info().Str("addr", addr).Msg("CBS API listening")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("server error")
		}
	}()

	<-shutdownCh
	log.Info().Msg("shutdown signal received — draining")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("HTTP shutdown error")
	}

	stopWorkers()
	log.Info().Msg("CBS stopped cleanly")
}

func mustParseUUID(s, envVar string) uuid.UUID {
	if s == "" {
		log.Fatal().Str("env_var", envVar).Msg("required system account UUID is not configured")
	}
	id, err := uuid.Parse(s)
	if err != nil {
		log.Fatal().Str("env_var", envVar).Str("value", s).Msg("invalid UUID")
	}
	return id
}
