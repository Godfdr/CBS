package main

import (
	"context"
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
	"github.com/cbs/core/pkg/eventstore"
	"github.com/cbs/core/pkg/logger"
	"github.com/cbs/core/pkg/postgres"
	"github.com/cbs/core/pkg/redis"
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

	// ── Infrastructure ────────────────────────────────────────────────────
	log.Info().Msg("connecting to PostgreSQL")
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

	log.Info().Msg("connecting to Redis")
	rdb, err := redis.Connect(ctx, redis.Config{
		Host: cfg.Redis.Host, Port: cfg.Redis.Port,
		Password: cfg.Redis.Password, DB: cfg.Redis.DB,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("Redis connection failed")
	}
	log.Info().Msg("Redis connected")

	log.Info().Str("dsn", cfg.EventStore.ConnectionString).Msg("connecting to EventStoreDB")
	es, err := eventstore.Connect(eventstore.Config{
		ConnectionString: cfg.EventStore.ConnectionString,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("EventStoreDB connection failed")
	}
	log.Info().Msg("EventStoreDB connected")

	// ── Identity bounded context (Phase 2) ────────────────────────────────
	customerRepo   := repository.NewCustomerRepository(es, db)
	cifGenerator   := repository.NewCIFGenerator(db)
	customerProj   := projections.NewCustomerProjection(db)

	createCustomer := commands.NewCreateCustomerHandler(customerRepo, customerProj, cifGenerator, rdb)
	updateKYC      := commands.NewUpdateKYCHandler(customerRepo, customerProj)
	freezeCustomer := commands.NewFreezeCustomerHandler(customerRepo, customerProj)

	// ── Accounts bounded context (Phase 3) ────────────────────────────────
	accountRepo    := accountsrepository.NewAccountRepository(es)
	accountNumGen  := accountsrepository.NewAccountNumberGenerator(db)
	eligibility    := accountsrepository.NewEligibilityChecker(db)
	accountProj    := accountsprojections.NewAccountProjection(db)

	openAccount     := accountscommands.NewOpenAccountHandler(accountRepo, accountProj, accountNumGen, eligibility, rdb)
	freezeAccount   := accountscommands.NewFreezeAccountHandler(accountRepo, accountProj)
	unfreezeAccount := accountscommands.NewUnfreezeAccountHandler(accountRepo, accountProj)
	updateLimits    := accountscommands.NewUpdateLimitsHandler(accountRepo, accountProj)

	// ── Products bounded context (Phase 4) ────────────────────────────────
	productRepo := productsrepository.NewProductRepository(es)
	rulesRepo   := productsrepository.NewRulesRepository(db)
	productProj := productsprojections.NewProductProjection(db)

	createProduct      := productscommands.NewCreateProductHandler(productRepo, productProj, rdb)
	activateProduct    := productscommands.NewActivateProductHandler(productRepo, productProj)
	deactivateProduct  := productscommands.NewDeactivateProductHandler(productRepo, productProj)
	discontinueProduct := productscommands.NewDiscontinueProductHandler(productRepo, productProj)
	addInterestRule    := productscommands.NewAddInterestRuleHandler(productProj, rulesRepo)
	removeInterestRule := productscommands.NewRemoveInterestRuleHandler(rulesRepo)
	addFeeRule         := productscommands.NewAddFeeRuleHandler(productProj, rulesRepo)
	removeFeeRule      := productscommands.NewRemoveFeeRuleHandler(rulesRepo)

	// ── Ledger bounded context (Phase 5) ──────────────────────────────────
	entryRepo := ledgerrepository.NewEntryRepository(es)
	entryProj := ledgerprojections.NewEntryProjection(db)

	postEntry    := ledgercommands.NewPostEntryHandler(entryRepo, entryProj, rdb)
	settleEntry  := ledgercommands.NewSettleEntryHandler(entryRepo, entryProj)
	reverseEntry := ledgercommands.NewReverseEntryHandler(entryRepo, entryProj)

	// ── HTTP handlers ─────────────────────────────────────────────────────
	healthCheckers := map[string]handlers.HealthChecker{
		"postgres":   db,
		"redis":      rdb,
		"eventstore": es,
	}
	healthHandler   := handlers.NewHealthHandler(healthCheckers)
	customerHandler := handlers.NewCustomerHandler(createCustomer, updateKYC, freezeCustomer, customerProj)
	accountHandler  := handlers.NewAccountHandler(openAccount, freezeAccount, unfreezeAccount, updateLimits, accountProj)
	productHandler  := handlers.NewProductHandler(
		createProduct, activateProduct, deactivateProduct, discontinueProduct,
		addInterestRule, removeInterestRule, addFeeRule, removeFeeRule,
		productProj, rulesRepo,
	)
	ledgerHandler   := handlers.NewLedgerHandler(postEntry, settleEntry, reverseEntry, entryProj)

	// ── Router ────────────────────────────────────────────────────────────
	httpRouter := router.New(healthHandler, customerHandler, accountHandler, productHandler, ledgerHandler)

	// ── HTTP Server ───────────────────────────────────────────────────────
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      httpRouter,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeout) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeout) * time.Second,
		IdleTimeout:  120 * time.Second,
	}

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
		log.Error().Err(err).Msg("shutdown error")
	}
	log.Info().Msg("CBS stopped cleanly")
}
