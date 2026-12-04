package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type checkResult struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail,omitempty"`
}

type summary struct {
	Pass   bool          `json:"pass"`
	Checks []checkResult `json:"checks"`
	At     time.Time     `json:"at"`
}

func main() {
	payoutDSN := getenv("PAYOUT_DATABASE_URL", "postgres://admin:admin@localhost:5432/payoutx?sslmode=disable")
	ledgerDSN := getenv("LEDGER_DATABASE_URL", "postgres://admin:admin@localhost:5432/payoutx_ledger?sslmode=disable")
	bankDSN := getenv("MOCKBANK_DATABASE_URL", "postgres://admin:admin@localhost:5432/mockbank?sslmode=disable")
	drainWindow := durationEnv("AUDITOR_DRAIN_WINDOW", 2*time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	payoutDB, err := pgxpool.New(ctx, payoutDSN)
	must(err)
	defer payoutDB.Close()
	ledgerDB, err := pgxpool.New(ctx, ledgerDSN)
	must(err)
	defer ledgerDB.Close()
	bankDB, err := pgxpool.New(ctx, bankDSN)
	must(err)
	defer bankDB.Close()

	checks := []checkResult{
		checkI1(ctx, ledgerDB),
		checkI2(ctx, ledgerDB),
		checkI3(ctx, ledgerDB),
		checkI4(ctx, bankDB),
		checkI5(ctx, payoutDB, drainWindow),
		checkI6(ctx, payoutDB, ledgerDB),
		checkI7(ctx, payoutDB, bankDB),
		checkI8(ctx, ledgerDB),
	}

	out := summary{Pass: true, Checks: checks, At: time.Now().UTC()}
	for _, c := range checks {
		if !c.Pass {
			out.Pass = false
			break
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)

	if !out.Pass {
		os.Exit(1)
	}
}

func checkI1(ctx context.Context, db *pgxpool.Pool) checkResult {
	var n int
	err := db.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT journal_id,
				SUM(CASE WHEN direction = 'DEBIT' THEN amount ELSE 0 END) -
				SUM(CASE WHEN direction = 'CREDIT' THEN amount ELSE 0 END) AS net
			FROM postings
			GROUP BY journal_id
			HAVING SUM(CASE WHEN direction = 'DEBIT' THEN amount ELSE 0 END) -
			       SUM(CASE WHEN direction = 'CREDIT' THEN amount ELSE 0 END) <> 0
		) bad
	`).Scan(&n)
	if err != nil {
		return fail("I1", "Balanced journals", err.Error())
	}
	if n != 0 {
		return fail("I1", "Balanced journals", fmt.Sprintf("%d unbalanced journals", n))
	}
	return pass("I1", "Balanced journals")
}

func checkI2(ctx context.Context, db *pgxpool.Pool) checkResult {
	var n int
	err := db.QueryRow(ctx, `
		SELECT COUNT(*) FROM accounts a
		LEFT JOIN (
			SELECT account_id,
				SUM(CASE WHEN direction = 'CREDIT' THEN amount ELSE -amount END) AS bal
			FROM postings
			GROUP BY account_id
		) p ON p.account_id = a.id
		WHERE a.balance <> COALESCE(p.bal, 0)
	`).Scan(&n)
	if err != nil {
		return fail("I2", "Account integrity", err.Error())
	}
	if n != 0 {
		return fail("I2", "Account integrity", fmt.Sprintf("%d accounts mismatch postings", n))
	}
	return pass("I2", "Account integrity")
}

func checkI3(ctx context.Context, db *pgxpool.Pool) checkResult {
	var n int
	err := db.QueryRow(ctx, `
		SELECT COUNT(*) FROM accounts
		WHERE id LIKE 'merchant:%' AND balance < 0
	`).Scan(&n)
	if err != nil {
		return fail("I3", "No negative wallets", err.Error())
	}
	if n != 0 {
		return fail("I3", "No negative wallets", fmt.Sprintf("%d negative merchant accounts", n))
	}
	return pass("I3", "No negative wallets")
}

func checkI4(ctx context.Context, db *pgxpool.Pool) checkResult {
	var n int
	err := db.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT payout_id FROM executions GROUP BY payout_id HAVING COUNT(*) > 1
		) d
	`).Scan(&n)
	if err != nil {
		return fail("I4", "Zero double payouts", err.Error())
	}
	if n != 0 {
		return fail("I4", "Zero double payouts", fmt.Sprintf("%d duplicated executions", n))
	}
	return pass("I4", "Zero double payouts")
}

func checkI5(ctx context.Context, db *pgxpool.Pool, drainWindow time.Duration) checkResult {
	var n int
	err := db.QueryRow(ctx, `
		SELECT COUNT(*) FROM payouts
		WHERE status IN ('INITIATED', 'QUEUED', 'PROCESSING', 'PENDING_CONFIRMATION')
		  AND updated_at < now() - ($1 * interval '1 second')
	`, int(drainWindow.Seconds())).Scan(&n)
	if err != nil {
		return fail("I5", "Zero stuck payouts", err.Error())
	}
	if n != 0 {
		return fail("I5", "Zero stuck payouts", fmt.Sprintf("%d stuck past drain window", n))
	}
	return pass("I5", "Zero stuck payouts")
}

func checkI6(ctx context.Context, payoutDB, ledgerDB *pgxpool.Pool) checkResult {
	rows, err := payoutDB.Query(ctx, `
		SELECT id, status FROM payouts
		WHERE status IN ('SUCCESS', 'FAILED', 'REJECTED', 'REVERSED')
	`)
	if err != nil {
		return fail("I6", "Ledger = Payout State", err.Error())
	}
	defer rows.Close()

	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			return fail("I6", "Ledger = Payout State", err.Error())
		}
		types, err := journalTypes(ctx, ledgerDB, id)
		if err != nil {
			return fail("I6", "Ledger = Payout State", err.Error())
		}
		ok := false
		switch status {
		case "SUCCESS":
			ok = types["RESERVE"] && types["SETTLE"] && !types["RELEASE"]
		case "FAILED":
			ok = types["RESERVE"] && types["RELEASE"] && !types["SETTLE"]
		case "REJECTED":
			ok = !types["RESERVE"] && !types["SETTLE"] && !types["RELEASE"] && !types["REVERSE"]
		case "REVERSED":
			ok = types["RESERVE"] && types["SETTLE"] && types["REVERSE"]
		}
		if !ok {
			return fail("I6", "Ledger = Payout State",
				fmt.Sprintf("payout %s status=%s journals=%v", id, status, types))
		}
	}
	if err := rows.Err(); err != nil {
		return fail("I6", "Ledger = Payout State", err.Error())
	}
	return pass("I6", "Ledger = Payout State")
}

func journalTypes(ctx context.Context, db *pgxpool.Pool, referenceID string) (map[string]bool, error) {
	rows, err := db.Query(ctx, `SELECT posting_type FROM journals WHERE reference_id = $1`, referenceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out[t] = true
	}
	return out, rows.Err()
}

func checkI7(ctx context.Context, payoutDB, bankDB *pgxpool.Pool) checkResult {
	type pair struct {
		ID     string
		Amount int64
	}
	want := map[pair]struct{}{}
	rows, err := payoutDB.Query(ctx, `
		SELECT id, amount FROM payouts WHERE status IN ('SUCCESS', 'REVERSED')
	`)
	if err != nil {
		return fail("I7", "Bank = PayoutX", err.Error())
	}
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.ID, &p.Amount); err != nil {
			rows.Close()
			return fail("I7", "Bank = PayoutX", err.Error())
		}
		want[p] = struct{}{}
	}
	rows.Close()

	got := map[pair]struct{}{}
	brows, err := bankDB.Query(ctx, `
		SELECT b.payout_id, COALESCE(b.amount, 0)
		FROM bank_payouts b
		INNER JOIN executions e ON e.payout_id = b.payout_id
		WHERE b.status IN ('SUCCESS', 'REVERSED')
	`)
	if err != nil {
		return fail("I7", "Bank = PayoutX", err.Error())
	}
	for brows.Next() {
		var p pair
		if err := brows.Scan(&p.ID, &p.Amount); err != nil {
			brows.Close()
			return fail("I7", "Bank = PayoutX", err.Error())
		}
		got[p] = struct{}{}
	}
	brows.Close()

	if len(want) != len(got) {
		return fail("I7", "Bank = PayoutX",
			fmt.Sprintf("payoutx=%d bank=%d", len(want), len(got)))
	}
	for p := range want {
		if _, ok := got[p]; !ok {
			return fail("I7", "Bank = PayoutX", fmt.Sprintf("missing at bank: %s/%d", p.ID, p.Amount))
		}
	}
	return pass("I7", "Bank = PayoutX")
}

func checkI8(ctx context.Context, db *pgxpool.Pool) checkResult {
	var opening, available, onHold, settled, reversed int64

	err := db.QueryRow(ctx, `
		SELECT COALESCE(SUM(p.amount), 0)
		FROM postings p
		JOIN journals j ON j.id = p.journal_id
		WHERE j.posting_type = 'FUND' AND p.direction = 'CREDIT'
	`).Scan(&opening)
	if err != nil {
		return fail("I8", "Money conservation", err.Error())
	}
	err = db.QueryRow(ctx, `
		SELECT COALESCE(SUM(balance), 0) FROM accounts WHERE id LIKE 'merchant:%:available'
	`).Scan(&available)
	if err != nil {
		return fail("I8", "Money conservation", err.Error())
	}
	err = db.QueryRow(ctx, `
		SELECT COALESCE(SUM(balance), 0) FROM accounts WHERE id LIKE 'merchant:%:on_hold'
	`).Scan(&onHold)
	if err != nil {
		return fail("I8", "Money conservation", err.Error())
	}
	err = db.QueryRow(ctx, `
		SELECT COALESCE(SUM(p.amount), 0)
		FROM postings p
		JOIN journals j ON j.id = p.journal_id
		WHERE j.posting_type = 'SETTLE' AND p.direction = 'CREDIT'
		  AND p.account_id = 'bank:mock:settlement'
	`).Scan(&settled)
	if err != nil {
		return fail("I8", "Money conservation", err.Error())
	}
	err = db.QueryRow(ctx, `
		SELECT COALESCE(SUM(p.amount), 0)
		FROM postings p
		JOIN journals j ON j.id = p.journal_id
		WHERE j.posting_type = 'REVERSE' AND p.direction = 'DEBIT'
		  AND p.account_id = 'bank:mock:settlement'
	`).Scan(&reversed)
	if err != nil {
		return fail("I8", "Money conservation", err.Error())
	}

	rhs := available + onHold + settled - reversed
	if opening != rhs {
		return fail("I8", "Money conservation",
			fmt.Sprintf("opening=%d rhs=%d (available=%d on_hold=%d settled=%d reversed=%d)",
				opening, rhs, available, onHold, settled, reversed))
	}
	return pass("I8", "Money conservation",
		fmt.Sprintf("opening=%d available=%d on_hold=%d settled=%d reversed=%d",
			opening, available, onHold, settled, reversed))
}

func pass(id, name string, detail ...string) checkResult {
	r := checkResult{ID: id, Name: name, Pass: true}
	if len(detail) > 0 {
		r.Detail = detail[0]
	}
	return r
}

func fail(id, name, detail string) checkResult {
	return checkResult{ID: id, Name: name, Pass: false, Detail: detail}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func durationEnv(k string, def time.Duration) time.Duration {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
