package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"agenteval-platform/internal/api"
	"agenteval-platform/internal/config"
	"agenteval-platform/internal/evaluator"
	"agenteval-platform/internal/runner"
	"agenteval-platform/internal/seed"
	"agenteval-platform/internal/storage/sqlite"
)

func main() {
	cfg := config.Load()

	log.Printf("[AgentEval Hub] Starting in %s storage mode (SQLite: %s)", cfg.StorageMode, cfg.SQLitePath)
	store, err := sqlite.NewStore(cfg.SQLitePath)
	if err != nil {
		log.Fatalf("failed to initialize storage: %v", err)
	}
	defer store.Close()

	engine := evaluator.NewEngine()
	expRunner := runner.NewExperimentRunner(store, engine)

	if cfg.SeedDemoData {
		if err := seed.SeedDemoData(context.Background(), store, expRunner); err != nil {
			log.Printf("[AgentEval Hub] warning: seed demo data failed: %v", err)
		} else {
			log.Printf("[AgentEval Hub] Demo datasets, multi-trial experiments & traces ready!")
		}
	}

	staticDir := os.Getenv("STATIC_DIR")
	srv := api.NewServer(store, engine, expRunner, staticDir)
	httpSrv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: srv.Router(),
	}

	go func() {
		log.Printf("[AgentEval Hub] Listening on http://0.0.0.0:%s (OTLP: POST /v1/traces)", cfg.Port)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	log.Println("[AgentEval Hub] Shutdown complete.")
}
