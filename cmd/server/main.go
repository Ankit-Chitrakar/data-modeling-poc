package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/application/repository"
	"github.com/fortii-ai/data-modeling-poc/internal/application/service"
	"github.com/fortii-ai/data-modeling-poc/internal/connector"
	"github.com/fortii-ai/data-modeling-poc/internal/http/router"
	"github.com/fortii-ai/data-modeling-poc/pkg/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg := config.LoadConfig()

	// Register data-source / gold connectors (no OAuth — plain config).
	connector.Init(cfg.CSV.BaseDir)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := pgxpool.New(ctx, cfg.Database.GetDSN())
	if err != nil {
		log.Fatalf("failed to create db pool: %v", err)
	}
	defer db.Close()

	if err := waitForDB(ctx, db); err != nil {
		log.Fatalf("database unreachable: %v", err)
	}
	log.Println("connected to control-plane database")

	// Repositories (control plane).
	connRepo := repository.NewConnectionRepository(db)
	assetRepo := repository.NewConnectionAssetRepository(db)
	relRepo := repository.NewAssetRelationshipRepository(db)
	modelRepo := repository.NewModelRepository(db)
	mappingRepo := repository.NewFieldAttributeMappingRepository(db)
	syncTargetRepo := repository.NewModelSyncTargetRepository(db)
	scheduleRepo := repository.NewModelScheduleRepository(db)

	// Services.
	connService := service.NewConnectionService(connRepo)
	assetService := service.NewConnectionAssetService(connRepo, assetRepo, relRepo, cfg.CSV.BaseDir)
	modelService := service.NewModelService(modelRepo)
	mappingService := service.NewFieldAttributeMappingService(mappingRepo, modelRepo, assetRepo)
	matService := service.NewMaterializationService(connRepo, modelRepo, mappingRepo, syncTargetRepo, assetRepo, relRepo)
	schedulerSvc := service.NewSchedulerService(scheduleRepo, syncTargetRepo, matService)

	r := router.NewRouter(connService, assetService, modelService, mappingService, matService, schedulerSvc, cfg.BigQuery, connRepo)

	// Background context cancelled on SIGTERM/SIGINT — used by long-running goroutines.
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()

	// Start the auto-refresh scheduler in the background.
	go schedulerSvc.Start(bgCtx)

	addr := fmt.Sprintf("%s:%s", cfg.Server.Host, cfg.Server.Port)
	go func() {
		log.Printf("starting server on %s", addr)
		if err := r.Start(addr); err != nil {
			log.Printf("server stopped: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	bgCancel()
	log.Println("shutting down")
}

// waitForDB pings until the database is reachable or the context expires.
func waitForDB(ctx context.Context, db *pgxpool.Pool) error {
	for {
		if err := db.Ping(ctx); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
