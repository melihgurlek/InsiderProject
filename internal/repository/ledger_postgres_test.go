package repository

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/melihgurlek/backend-path/internal/domain"
)

const ledgerA, ledgerB = 6661, 6662

func newLedger(t *testing.T) (*pgxpool.Pool, *LedgerPostgresRepository) {
	t.Helper()
	pool := getTestConn(t)
	ctx := context.Background()
	clean := func() {
		for _, q := range []string{
			"DELETE FROM transactions WHERE from_user_id IN ($1,$2) OR to_user_id IN ($1,$2)",
			"DELETE FROM balances WHERE user_id IN ($1,$2)",
			"DELETE FROM users WHERE id IN ($1,$2)",
		} {
			if _, err := pool.Exec(ctx, q, ledgerA, ledgerB); err != nil {
				t.Errorf("clean up: %v", err)
			}
		}
	}
	clean()
	t.Cleanup(func() { clean(); pool.Close() })
	_, err := pool.Exec(ctx, `INSERT INTO users (id, username, email, password_hash, role)
		VALUES ($1, 'ledger_a', 'ledger_a@example.com', 'hash', 'user'), ($2, 'ledger_b', 'ledger_b@example.com', 'hash', 'user')`, ledgerA, ledgerB)
	if err != nil {
		t.Fatal(err)
	}
	return pool, NewLedgerPostgresRepository(pool)
}

func post(l *LedgerPostgresRepository, from, to int, amount domain.Money) error {
	tx := &domain.Transaction{Amount: amount, Type: "transfer", Status: "completed"}
	if from != 0 {
		tx.FromUserID = &from
	} else {
		tx.Type = "credit"
	}
	if to != 0 {
		tx.ToUserID = &to
	} else {
		tx.Type = "debit"
	}
	return l.Post(tx)
}

// checkBalances compares stored balances with what was expected and with the recorded transactions.
func checkBalances(t *testing.T, pool *pgxpool.Pool, wantA, wantB domain.Money) {
	t.Helper()
	for id, want := range map[int]domain.Money{ledgerA: wantA, ledgerB: wantB} {
		var stored, recorded domain.Money
		err := pool.QueryRow(context.Background(), `SELECT
			COALESCE((SELECT amount FROM balances WHERE user_id = $1), 0),
			COALESCE((SELECT SUM(CASE WHEN to_user_id = $1 THEN amount ELSE -amount END)
				FROM transactions WHERE to_user_id = $1 OR from_user_id = $1), 0)`, id).Scan(&stored, &recorded)
		if err != nil {
			t.Fatal(err)
		}
		if stored != want || recorded != want {
			t.Errorf("user %d: balance %s, transactions add up to %s, want %s", id, stored, recorded, want)
		}
	}
}

// together runs f n times at once and returns how many succeeded.
func together(t *testing.T, n int, f func(i int) error) int {
	t.Helper()
	var ok atomic.Int64
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch err := f(i); {
			case err == nil:
				ok.Add(1)
			case !errors.Is(err, domain.ErrInsufficientBalance):
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	return int(ok.Load())
}

func TestLedger_ConcurrentCreditsAreNotLost(t *testing.T) {
	pool, l := newLedger(t)
	together(t, 200, func(int) error { return post(l, 0, ledgerA, 1*domain.Unit) })
	checkBalances(t, pool, 200*domain.Unit, 0)
}

func TestLedger_BalanceIsSpentOnce(t *testing.T) {
	pool, l := newLedger(t)
	if err := post(l, 0, ledgerA, 100*domain.Unit); err != nil {
		t.Fatal(err)
	}
	if ok := together(t, 200, func(int) error { return post(l, ledgerA, 0, 100*domain.Unit) }); ok != 1 {
		t.Errorf("%d debits of the whole balance succeeded, want 1", ok)
	}
	checkBalances(t, pool, 0, 0)
}

// Transfers in both directions at once deadlock if rows are not locked in a fixed order.
func TestLedger_OpposingTransfers(t *testing.T) {
	pool, l := newLedger(t)
	for _, id := range []int{ledgerA, ledgerB} {
		if err := post(l, 0, id, 1000*domain.Unit); err != nil {
			t.Fatal(err)
		}
	}
	ok := together(t, 300, func(i int) error {
		if i%3 == 0 {
			return post(l, ledgerB, ledgerA, 10) // 0.10
		}
		return post(l, ledgerA, ledgerB, 10)
	})
	if ok != 300 {
		t.Errorf("%d of 300 transfers succeeded", ok)
	}
	checkBalances(t, pool, 990*domain.Unit, 1010*domain.Unit)
}

func TestLedger_FailureChangesNothing(t *testing.T) {
	pool, l := newLedger(t)
	if err := post(l, 0, ledgerA, 50*domain.Unit); err != nil {
		t.Fatal(err)
	}
	if err := post(l, ledgerA, ledgerB, 50*domain.Unit+1); !errors.Is(err, domain.ErrInsufficientBalance) {
		t.Errorf("got %v, want ErrInsufficientBalance", err)
	}
	if err := post(l, ledgerA, 666999, 10*domain.Unit); err == nil {
		t.Error("a transfer to a user who does not exist should fail")
	}

	// The last write fails, after both balances have been updated.
	from, to := ledgerA, ledgerB
	err := l.Post(&domain.Transaction{FromUserID: &from, ToUserID: &to, Amount: 10 * domain.Unit, Type: "transfer", Status: "longer than the column's 20 characters"})
	if err == nil {
		t.Error("expected the transaction row to be refused")
	}
	checkBalances(t, pool, 50*domain.Unit, 0)
}
