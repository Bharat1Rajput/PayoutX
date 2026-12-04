package service_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/migration"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/model"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/port"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/repository"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/service"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/transaction"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func startPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		return openMigratedPool(t, dsn)
	}

	pool, err := startTestcontainer(t)
	if err != nil {
		t.Skipf("postgres unavailable (set TEST_DATABASE_URL or enable Docker): %v", err)
	}
	return pool
}

func startTestcontainer(t *testing.T) (pool *pgxpool.Pool, err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			err = errors.New("testcontainers panic")
		}
	}()

	ctx := context.Background()
	container, runErr := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("payoutx"),
		postgres.WithUsername("admin"),
		postgres.WithPassword("admin"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if runErr != nil {
		return nil, runErr
	}
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	dsn, dsnErr := container.ConnectionString(ctx, "sslmode=disable")
	if dsnErr != nil {
		return nil, dsnErr
	}
	return openMigratedPool(t, dsn), nil
}

func openMigratedPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()

	_, thisFile, _, _ := runtime.Caller(0)
	migrationsDir, err := filepath.Abs(filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations"))
	if err != nil {
		t.Fatalf("migrations path: %v", err)
	}
	if err := migration.Run(dsn, fileURL(migrationsDir)); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(func() {
		// Keep shared TEST_DATABASE_URL DB usable across tests; truncate payout tables.
		_, _ = pool.Exec(context.Background(), `
			TRUNCATE payout_status_history, outbox_events, webhook_inbox, processed_events, payouts RESTART IDENTITY CASCADE
		`)
		pool.Close()
	})
	return pool
}

func fileURL(absPath string) string {
	p := filepath.ToSlash(absPath)
	if runtime.GOOS == "windows" {
		return "file:///" + p
	}
	return "file://" + p
}

func newTestService(t *testing.T) (*service.PayoutService, *repository.PostgresPayoutRepo) {
	t.Helper()
	pool := startPostgres(t)
	repo := repository.NewPostgresPayoutRepo(pool)
	outboxRepo := repository.NewPostgresOutboxRepo(pool)
	txManager := transaction.NewPostgresManager(pool)
	svc := service.NewPayoutService(repo, port.NoopLedger{}, txManager, outboxRepo)
	return svc, repo
}

func TestCreatePayout_EmptyKey(t *testing.T) {
	// Validation-only: no DB required.
	svc := service.NewPayoutService(nil, port.NoopLedger{}, nil, nil)
	_, _, err := svc.CreatePayout(context.Background(), model.CreatePayoutRequest{
		MerchantID:     model.DemoMerchantID,
		BeneficiaryID:  "ben-1",
		IdempotencyKey: "",
		Amount:         100,
		Currency:       "INR",
		Mode:           "IMPS",
	})
	if !errors.Is(err, model.ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestCreatePayout_KeyReuseDifferentAmount(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	key := "reuse-" + uuid.NewString()

	_, created, err := svc.CreatePayout(ctx, model.CreatePayoutRequest{
		MerchantID:     model.DemoMerchantID,
		BeneficiaryID:  "ben-1",
		IdempotencyKey: key,
		Amount:         100,
		Currency:       "INR",
		Mode:           "IMPS",
	})
	if err != nil || !created {
		t.Fatalf("first create failed: created=%v err=%v", created, err)
	}

	_, _, err = svc.CreatePayout(ctx, model.CreatePayoutRequest{
		MerchantID:     model.DemoMerchantID,
		BeneficiaryID:  "ben-1",
		IdempotencyKey: key,
		Amount:         200,
		Currency:       "INR",
		Mode:           "IMPS",
	})
	if !errors.Is(err, model.ErrIdempotencyKeyReused) {
		t.Fatalf("expected ErrIdempotencyKeyReused, got %v", err)
	}
}

func TestCreatePayout_200ConcurrentSameKey(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	key := "concurrent-" + uuid.NewString()

	var (
		wg       sync.WaitGroup
		createdN atomic.Int64
		replayN  atomic.Int64
		errN     atomic.Int64
	)

	const workers = 200
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_, created, err := svc.CreatePayout(ctx, model.CreatePayoutRequest{
				MerchantID:     model.DemoMerchantID,
				BeneficiaryID:  "ben-1",
				IdempotencyKey: key,
				Amount:         500,
				Currency:       "INR",
				Mode:           "IMPS",
			})
			if err != nil {
				errN.Add(1)
				return
			}
			if created {
				createdN.Add(1)
			} else {
				replayN.Add(1)
			}
		}()
	}
	wg.Wait()

	if errN.Load() != 0 {
		t.Fatalf("unexpected errors: %d", errN.Load())
	}
	if createdN.Load() != 1 {
		t.Fatalf("expected exactly 1 created, got %d (replays=%d)", createdN.Load(), replayN.Load())
	}

	count, err := repo.CountByMerchantIdempotencyKey(ctx, model.DemoMerchantID, key)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 db row, got %d", count)
	}
}

func TestTransition_ConcurrentCAS(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()

	res, _, err := svc.CreatePayout(ctx, model.CreatePayoutRequest{
		MerchantID:     model.DemoMerchantID,
		BeneficiaryID:  "ben-1",
		IdempotencyKey: "cas-" + uuid.NewString(),
		Amount:         100,
		Currency:       "INR",
		Mode:           "IMPS",
	})
	if err != nil {
		t.Fatal(err)
	}

	var (
		wg      sync.WaitGroup
		success atomic.Int64
		fail    atomic.Int64
	)
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			err := svc.Transition(
				ctx,
				nil,
				res.ID,
				model.PayoutQueued,
				model.PayoutProcessing,
				"test",
				"concurrent",
			)
			if err == nil {
				success.Add(1)
				return
			}
			if errors.Is(err, model.ErrTransitionConflict) {
				fail.Add(1)
				return
			}
			t.Errorf("unexpected err: %v", err)
		}()
	}
	wg.Wait()

	if success.Load() != 1 || fail.Load() != 1 {
		t.Fatalf("expected 1 success and 1 conflict, got success=%d fail=%d", success.Load(), fail.Load())
	}

	payout, err := repo.GetByID(ctx, res.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payout.Status != model.PayoutProcessing {
		t.Fatalf("status=%s", payout.Status)
	}
	if payout.Version != 2 {
		t.Fatalf("version=%d want 2", payout.Version)
	}
}

func TestUpdatePayoutStatus_RejectsIllegalTransition(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	res, _, err := svc.CreatePayout(ctx, model.CreatePayoutRequest{
		MerchantID:     model.DemoMerchantID,
		BeneficiaryID:  "ben-1",
		IdempotencyKey: "illegal-" + uuid.NewString(),
		Amount:         100,
		Currency:       "INR",
		Mode:           "IMPS",
	})
	if err != nil {
		t.Fatal(err)
	}

	err = svc.UpdatePayoutStatus(ctx, res.ID, model.PayoutSuccess, "test", "skip ahead")
	if !errors.Is(err, model.ErrInvalidTransition) {
		t.Fatalf("expected invalid transition, got %v", err)
	}
}
