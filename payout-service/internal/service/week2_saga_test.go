package service_test

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/service"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/transaction"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// sqlLedger is a test double that speaks the Week 2 journal rules against TEST_LEDGER_DATABASE_URL.
type sqlLedger struct {
	db *pgxpool.Pool
}

func (l *sqlLedger) ensureMerchant(ctx context.Context, merchantID string) error {
	_, err := l.db.Exec(ctx, `
		INSERT INTO accounts (id, type, balance, allow_negative) VALUES
			($1, 'AVAILABLE', 0, false),
			($2, 'ON_HOLD', 0, false)
		ON CONFLICT (id) DO NOTHING
	`, "merchant:"+merchantID+":available", "merchant:"+merchantID+":on_hold")
	return err
}

func (l *sqlLedger) post(ctx context.Context, referenceID, postingType, debitAcct, creditAcct string, amount int64) error {
	tx, err := l.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	journalID := uuid.NewString()
	var inserted string
	err = tx.QueryRow(ctx, `
		INSERT INTO journals (id, reference_id, posting_type, created_at)
		VALUES ($1,$2,$3,now())
		ON CONFLICT (reference_id, posting_type) DO NOTHING
		RETURNING id
	`, journalID, referenceID, postingType).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO postings (journal_id, account_id, direction, amount) VALUES
		($1,$2,'DEBIT',$3), ($1,$4,'CREDIT',$3)
	`, inserted, debitAcct, amount, creditAcct); err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE accounts SET balance = balance - $1
		WHERE id = $2 AND (allow_negative OR balance >= $1)
	`, amount, debitAcct)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return status.Error(codes.FailedPrecondition, "insufficient funds")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE accounts SET balance = balance + $1 WHERE id = $2
	`, amount, creditAcct); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (l *sqlLedger) Reserve(ctx context.Context, referenceID, merchantID string, amount int64) error {
	if err := l.ensureMerchant(ctx, merchantID); err != nil {
		return err
	}
	return l.post(ctx, referenceID, "RESERVE",
		"merchant:"+merchantID+":available",
		"merchant:"+merchantID+":on_hold",
		amount,
	)
}

func (l *sqlLedger) Settle(ctx context.Context, referenceID, merchantID string, amount int64) error {
	if err := l.ensureMerchant(ctx, merchantID); err != nil {
		return err
	}
	return l.post(ctx, referenceID, "SETTLE",
		"merchant:"+merchantID+":on_hold",
		"bank:mock:settlement",
		amount,
	)
}

func (l *sqlLedger) Release(ctx context.Context, referenceID, merchantID string, amount int64) error {
	if err := l.ensureMerchant(ctx, merchantID); err != nil {
		return err
	}
	return l.post(ctx, referenceID, "RELEASE",
		"merchant:"+merchantID+":on_hold",
		"merchant:"+merchantID+":available",
		amount,
	)
}

func (l *sqlLedger) Reverse(ctx context.Context, referenceID, merchantID string, amount int64) error {
	if err := l.ensureMerchant(ctx, merchantID); err != nil {
		return err
	}
	return l.post(ctx, referenceID, "REVERSE",
		"bank:mock:settlement",
		"merchant:"+merchantID+":available",
		amount,
	)
}

func (l *sqlLedger) GetBalance(ctx context.Context, accountID string) (int64, error) {
	var bal int64
	err := l.db.QueryRow(ctx, `SELECT balance FROM accounts WHERE id=$1`, accountID).Scan(&bal)
	return bal, err
}

func (l *sqlLedger) CreditAvailable(ctx context.Context, merchantID, referenceID string, amount int64) error {
	if err := l.ensureMerchant(ctx, merchantID); err != nil {
		return err
	}
	return l.post(ctx, referenceID, "FUND",
		"bank:mock:settlement",
		"merchant:"+merchantID+":available",
		amount,
	)
}

func (l *sqlLedger) countJournals(ctx context.Context, referenceID, postingType string) (int, error) {
	var n int
	err := l.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM journals WHERE reference_id=$1 AND posting_type=$2
	`, referenceID, postingType).Scan(&n)
	return n, err
}

func openPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func fileURLAbs(absPath string) string {
	p := filepath.ToSlash(absPath)
	if runtime.GOOS == "windows" {
		return "file:///" + p
	}
	return "file://" + p
}

func migratePayout(t *testing.T, dsn string) {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	dir, err := filepath.Abs(filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if err := migration.Run(dsn, fileURLAbs(dir)); err != nil {
		t.Fatalf("payout migrate: %v", err)
	}
}

func migrateLedger(t *testing.T, dsn string) {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	dir, err := filepath.Abs(filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "ledger-service", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	// Use golang-migrate via payout migration helper pattern — duplicate migrate call
	if err := migration.Run(dsn, fileURLAbs(dir)); err != nil {
		t.Fatalf("ledger migrate: %v", err)
	}
}

func newSagaHarness(t *testing.T) (*service.PayoutService, *repository.PostgresPayoutRepo, *repository.PostgresOutboxRepo, *sqlLedger) {
	t.Helper()

	payoutDSN := os.Getenv("TEST_DATABASE_URL")
	ledgerDSN := os.Getenv("TEST_LEDGER_DATABASE_URL")
	if payoutDSN == "" || ledgerDSN == "" {
		t.Skip("set TEST_DATABASE_URL and TEST_LEDGER_DATABASE_URL")
	}

	migratePayout(t, payoutDSN)
	migrateLedger(t, ledgerDSN)

	payoutPool := openPool(t, payoutDSN)
	ledgerPool := openPool(t, ledgerDSN)

	t.Cleanup(func() {
		_, _ = payoutPool.Exec(context.Background(), `
			TRUNCATE payout_status_history, outbox_events, webhook_inbox, processed_events, payouts RESTART IDENTITY CASCADE
		`)
		_, _ = ledgerPool.Exec(context.Background(), `
			TRUNCATE postings, journals RESTART IDENTITY CASCADE;
			UPDATE accounts SET balance = 0;
		`)
	})

	repo := repository.NewPostgresPayoutRepo(payoutPool)
	outboxRepo := repository.NewPostgresOutboxRepo(payoutPool)
	txManager := transaction.NewPostgresManager(payoutPool)
	ledger := &sqlLedger{db: ledgerPool}
	svc := service.NewPayoutService(repo, ledger, txManager, outboxRepo)
	return svc, repo, outboxRepo, ledger
}

func TestCreatePayout_200SameKey_SingleReserve(t *testing.T) {
	svc, repo, _, ledger := newSagaHarness(t)
	ctx := context.Background()
	merchant := model.DemoMerchantID
	_ = ledger.CreditAvailable(ctx, merchant, "fund-"+uuid.NewString(), 10_000)

	key := "same-key-" + uuid.NewString()
	var (
		wg       sync.WaitGroup
		createdN atomic.Int64
		errN     atomic.Int64
	)
	const workers = 200
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_, created, err := svc.CreatePayout(ctx, model.CreatePayoutRequest{
				MerchantID:     merchant,
				BeneficiaryID:  "ben",
				IdempotencyKey: key,
				Amount:         100,
				Currency:       "INR",
				Mode:           "IMPS",
			})
			if err != nil {
				errN.Add(1)
				return
			}
			if created {
				createdN.Add(1)
			}
		}()
	}
	wg.Wait()

	if errN.Load() != 0 {
		t.Fatalf("errors=%d", errN.Load())
	}
	if createdN.Load() != 1 {
		t.Fatalf("created=%d", createdN.Load())
	}
	count, err := repo.CountByMerchantIdempotencyKey(ctx, merchant, key)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("payout rows=%d", count)
	}

	payout, err := repo.GetByMerchantIdempotencyKey(ctx, merchant, key)
	if err != nil {
		t.Fatal(err)
	}
	n, err := ledger.countJournals(ctx, payout.ID, "RESERVE")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("reserve journals=%d", n)
	}
}

func TestWallet_1000ParallelPayouts_500Funded(t *testing.T) {
	svc, _, _, ledger := newSagaHarness(t)
	ctx := context.Background()
	merchant := model.DemoMerchantID
	unit := int64(100)
	_ = ledger.CreditAvailable(ctx, merchant, "fund-wallet-"+uuid.NewString(), 500*unit)

	var (
		wg       sync.WaitGroup
		queued   atomic.Int64
		rejected atomic.Int64
	)
	const total = 1000
	wg.Add(total)
	for i := 0; i < total; i++ {
		i := i
		go func() {
			defer wg.Done()
			res, _, err := svc.CreatePayout(ctx, model.CreatePayoutRequest{
				MerchantID:     merchant,
				BeneficiaryID:  "ben",
				IdempotencyKey: fmt.Sprintf("w-%d-%s", i, uuid.NewString()),
				Amount:         unit,
				Currency:       "INR",
				Mode:           "IMPS",
			})
			if errors.Is(err, model.ErrInsufficientFunds) {
				rejected.Add(1)
				return
			}
			if err != nil {
				t.Errorf("unexpected err: %v", err)
				return
			}
			if res.Status == model.PayoutQueued {
				queued.Add(1)
			}
		}()
	}
	wg.Wait()

	if queued.Load() != 500 || rejected.Load() != 500 {
		t.Fatalf("queued=%d rejected=%d", queued.Load(), rejected.Load())
	}

	bal, err := ledger.GetBalance(ctx, "merchant:"+merchant+":available")
	if err != nil {
		t.Fatal(err)
	}
	if bal != 0 {
		t.Fatalf("available balance=%d", bal)
	}
}

func TestSaga_CrashAfterReserve_SweeperRecovers(t *testing.T) {
	svc, repo, outboxRepo, ledger := newSagaHarness(t)
	ctx := context.Background()
	merchant := model.DemoMerchantID
	_ = ledger.CreditAvailable(ctx, merchant, "fund-crash-"+uuid.NewString(), 5_000)

	now := time.Now().UTC().Add(-30 * time.Second)
	payoutID := uuid.NewString()
	pool := openPool(t, os.Getenv("TEST_DATABASE_URL"))
	_, err := pool.Exec(ctx, `
		INSERT INTO payouts (
			id, merchant_id, beneficiary_id, idempotency_key, request_hash,
			amount, currency, mode, status, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,0,$10,$11)
	`, payoutID, merchant, "ben", "crash-"+uuid.NewString(), "hash",
		int64(250), "INR", "IMPS", model.PayoutInitiated, now, now)
	if err != nil {
		t.Fatal(err)
	}

	if err := ledger.Reserve(ctx, payoutID, merchant, 250); err != nil {
		t.Fatal(err)
	}

	n, err := svc.SweepStaleInitiated(ctx, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("sweeper recovered %d", n)
	}

	got, err := repo.GetByID(ctx, payoutID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.PayoutQueued {
		t.Fatalf("status=%s", got.Status)
	}

	outCount, err := outboxRepo.CountByAggregate(ctx, payoutID)
	if err != nil {
		t.Fatal(err)
	}
	if outCount != 1 {
		t.Fatalf("outbox rows=%d", outCount)
	}

	reserves, err := ledger.countJournals(ctx, payoutID, "RESERVE")
	if err != nil {
		t.Fatal(err)
	}
	if reserves != 1 {
		t.Fatalf("reserves=%d", reserves)
	}
}
