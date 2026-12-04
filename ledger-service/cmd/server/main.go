package main

import (
	"context"
	"log"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	pb "github.com/Bharat1Rajput/payoutX/proto/ledger"

	grpcHandler "github.com/Bharat1Rajput/payoutX/ledger-service/internal/grpc"
	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/database"
	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/migration"
	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/repository"
	"github.com/Bharat1Rajput/payoutX/ledger-service/internal/service"

	"google.golang.org/grpc"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	migrationsPath := os.Getenv("MIGRATIONS_PATH")
	if migrationsPath == "" {
		migrationsPath = "file:///app/migrations"
	}
	if err := migration.Run(cfg.PostgresURL, migrationsPath); err != nil {
		log.Fatal(err)
	}

	db := database.NewPostgres(cfg.PostgresURL)
	repo := repository.NewPostgresLedgerRepo(db)
	ledgerService := service.NewLedgerService(repo)
	handler := grpcHandler.NewLedgerGRPCHandler(ledgerService)

	lis, err := net.Listen("tcp", cfg.LedgerServiceAddr)
	if err != nil {
		log.Fatal(err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterLedgerServiceServer(grpcServer, handler)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("ledger grpc server running", "addr", cfg.LedgerServiceAddr)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down ledger-service")
	grpcServer.GracefulStop()
	db.Close()
}
