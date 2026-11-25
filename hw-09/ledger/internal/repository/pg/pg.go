package pg

import (
	"context"
	"database/sql"
	"ledger/internal/domain"
	"time"
)

type BudgetRepository struct {
	db *sql.DB
}

func NewBudgetRepository(db *sql.DB) *BudgetRepository {
	return &BudgetRepository{db: db}
}

func (r *BudgetRepository) SetBudget(ctx context.Context, budget domain.Budget) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO budgets(category, limit_amount, period) VALUES($1,$2,$3)
		ON CONFLICT(category) DO UPDATE SET limit_amount=EXCLUDED.limit_amount, period=EXCLUDED.period`,
		budget.Category, budget.Limit, budget.Period)
	return err
}

func (r *BudgetRepository) GetBudget(ctx context.Context, category string) (domain.Budget, bool, error) {
	budget := domain.Budget{Category: category}
	err := r.db.QueryRowContext(ctx, "SELECT limit_amount, period FROM budgets WHERE category=$1", category).Scan(&budget.Limit, &budget.Period)
	if err == sql.ErrNoRows {
		return domain.Budget{}, false, nil
	}
	if err != nil {
		return domain.Budget{}, false, err
	}
	return budget, true, nil
}

func (r *BudgetRepository) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT category, limit_amount, period FROM budgets ORDER BY category")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	budgets := make([]domain.Budget, 0)
	for rows.Next() {
		var budget domain.Budget
		if err := rows.Scan(&budget.Category, &budget.Limit, &budget.Period); err != nil {
			return nil, err
		}
		budgets = append(budgets, budget)
	}
	return budgets, rows.Err()
}

type TransactionRepository struct {
	db *sql.DB
}

func NewTransactionRepository(db *sql.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

func (r *TransactionRepository) AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	err := r.db.QueryRowContext(ctx, `INSERT INTO expenses(amount, category, description, date)
		VALUES($1,$2,$3,$4) RETURNING id`, tx.Amount, tx.Category, tx.Description, tx.Date).Scan(&tx.ID)
	if err != nil {
		return domain.Transaction{}, err
	}
	return tx, nil
}

func (r *TransactionRepository) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, amount, category, COALESCE(description,''), date
		FROM expenses ORDER BY date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	transactions := make([]domain.Transaction, 0)
	for rows.Next() {
		var tx domain.Transaction
		var date time.Time
		if err := rows.Scan(&tx.ID, &tx.Amount, &tx.Category, &tx.Description, &date); err != nil {
			return nil, err
		}
		tx.Date = date.Format("2006-01-02")
		transactions = append(transactions, tx)
	}
	return transactions, rows.Err()
}

func (r *TransactionRepository) SumByCategory(ctx context.Context, category, period, date string) (float64, error) {
	query := "SELECT COALESCE(SUM(amount),0) FROM expenses WHERE category=$1"
	args := []any{category}
	// Keep the monthly and yearly rules from homework 06.
	if period == "monthly" {
		query += " AND date_trunc('month', date) = date_trunc('month', $2::date)"
		args = append(args, date)
	} else if period == "yearly" {
		query += " AND date_trunc('year', date) = date_trunc('year', $2::date)"
		args = append(args, date)
	} else if period != "" {
		query += " AND FALSE"
	}
	var spent float64
	err := r.db.QueryRowContext(ctx, query, args...).Scan(&spent)
	return spent, err
}

func (r *TransactionRepository) ListReportCategories(ctx context.Context, from, to string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT DISTINCT category FROM expenses WHERE date BETWEEN $1 AND $2`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []string
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			return nil, err
		}
		categories = append(categories, category)
	}
	return categories, rows.Err()
}

func (r *TransactionRepository) SumForPeriod(ctx context.Context, category, from, to string) (float64, error) {
	var total float64
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM expenses
		WHERE category = $1 AND date BETWEEN $2 AND $3`, category, from, to).Scan(&total)
	return total, err
}
