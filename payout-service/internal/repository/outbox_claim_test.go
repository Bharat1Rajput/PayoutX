package repository_test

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
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func startOutboxPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		return openOutboxPool(t, dsn)
	}
	pool, err := startOutboxContainer(t)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	return pool
}

func startOutboxContainer(t *testing.T) (pool *pgxpool.Pool, err error) {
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
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	dsn, dsnErr := container.ConnectionString(ctx, "sslmode=disable")
	if dsnErr != nil {
		return nil, dsnErr
	}
	return openOutboxPool(t, dsn), nil
}

func openOutboxPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	migrationsDir, err := filepath.Abs(filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations"))
	if err != nil {
		t.Fatalf("migrations path: %v", err)
	}
	p := filepath.ToSlash(migrationsDir)
	url := "file://" + p
	if runtime.GOOS == "windows" {
		url = "file:///" + p
	}
	if err := migration.Run(dsn, url); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `TRUNCATE outbox_events RESTART IDENTITY CASCADE`)
		pool.Close()
	})
	return pool
}

func TestGetPending_ConcurrentClaim_NoDoublePublish(t *testing.T) {
	pool := startOutboxPostgres(t)
	repo := repository.NewPostgresOutboxRepo(pool)
	ctx := context.Background()

	const n = 50
	for i := 0; i < n; i++ {
		id := uuid.NewString()
		err := repo.Create(ctx, &model.OutboxEvent{
			ID:          id,
			AggregateID: uuid.NewString(),
			Topic:       model.TopicPayoutRequested,
			Payload:     []byte(`{"payout_id":"` + id + `"}`),
			Status:      model.OutboxPending,
			CreatedAt:   time.Now().UTC(),
		})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	var claimed sync.Map
	var duplicates atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				events, err := repo.GetPending(ctx)
				if err != nil {
					t.Errorf("GetPending: %v", err)
					return
				}
				if len(events) == 0 {
					return
				}
				for _, e := range events {
					if _, loaded := claimed.LoadOrStore(e.ID, true); loaded {
						duplicates.Add(1)
					}
					_ = repo.MarkSent(ctx, e.ID)
				}
			}
		}()
	}
	wg.Wait()

	if d := duplicates.Load(); d != 0 {
		t.Fatalf("duplicate claims=%d want 0", d)
	}
	var count int
	claimed.Range(func(_, _ any) bool {
		count++
		return true
	})
	if count != n {
		t.Fatalf("claimed=%d want %d", count, n)
	}
}
