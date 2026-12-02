//go:build integration

package ledger

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
)

func setup(t *testing.T) Service {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("set TEST_DATABASE_URL to a migrated database with a name ending in _test")
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var name string
	if err := conn.QueryRowContext(t.Context(), "SELECT current_database()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, "_test") {
		t.Fatal("integration tests only clear databases with names ending in _test")
	}
	if _, err := conn.ExecContext(t.Context(), "TRUNCATE expenses, budgets RESTART IDENTITY"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", dsn)
	svc, _, closeFn, err := New(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeFn)
	return svc
}

func TestAddTransaction(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		svc := setup(t)

		if err := svc.SetBudget(t.Context(), Budget{Limit: 200, Category: "Food"}); err != nil {
			t.Fatalf("cannot set budget: %v", err)
		}

		tx := Transaction{Amount: 150, Category: "Food", Date: "2026-11-02"}
		if _, err := svc.AddTransaction(t.Context(), tx); err != nil {
			t.Fatalf("unexpected error when adding transaction within budget: %v", err)
		}
	})

	t.Run("exceeded", func(t *testing.T) {
		svc := setup(t)

		if err := svc.SetBudget(t.Context(), Budget{Limit: 100, Category: "Food"}); err != nil {
			t.Fatalf("cannot set budget: %v", err)
		}

		before, err := svc.ListTransactions(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		tx := Transaction{Amount: 150, Category: "Food", Date: "2026-11-02"}
		_, err = svc.AddTransaction(t.Context(), tx)

		if !errors.Is(err, ErrBudgetExceeded) {
			t.Errorf("want error %v, got %v", ErrBudgetExceeded, err)
		}
		after, err := svc.ListTransactions(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != len(before) {
			t.Errorf("want %d transactions after rejection, got %d", len(before), len(after))
		}
	})
}

func TestBulkBudget(t *testing.T) {
	svc := setup(t)
	ctx := t.Context()
	if err := svc.SetBudget(ctx, Budget{Category: "food", Limit: 50}); err != nil {
		t.Fatal(err)
	}
	txs := make([]Transaction, 8)
	for i := range txs {
		txs[i] = Transaction{Category: "food", Amount: 25, Date: "2026-11-25"}
	}
	summary, err := svc.ImportTransactions(ctx, txs, 4)
	if err != nil || summary.Accepted != 2 || summary.Rejected != 6 || len(summary.Errors) != 6 {
		t.Fatalf("unexpected summary: %+v, %v", summary, err)
	}
	seen := make(map[int]bool)
	for _, failure := range summary.Errors {
		if failure.Index < 0 || failure.Index >= len(txs) || seen[failure.Index] || failure.Error != ErrBudgetExceeded.Error() {
			t.Fatalf("unexpected error entry: %+v", failure)
		}
		seen[failure.Index] = true
	}
	saved, err := svc.ListTransactions(ctx)
	if err != nil || len(saved) != 2 {
		t.Fatalf("expected two saved transactions, got %v, %v", saved, err)
	}
}
