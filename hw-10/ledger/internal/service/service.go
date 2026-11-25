package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"ledger/internal/domain"
	"log"
	"sync"
	"time"
)

type Service interface {
	SetBudget(ctx context.Context, b domain.Budget) error
	ListBudgets(ctx context.Context) ([]domain.Budget, error)
	AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error)
	ImportTransactions(ctx context.Context, txs []domain.Transaction, workers int) (ImportSummary, error)
	ListTransactions(ctx context.Context) ([]domain.Transaction, error)
	GetReportSummary(ctx context.Context, from, to string) (map[string]float64, error)
	LoadBudgets(ctx context.Context, r io.Reader) error
}

// ValidationError lets Gateway preserve its existing 400 responses.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type ledgerService struct {
	budgets          domain.BudgetRepository
	transactions     domain.TransactionRepository
	reports          domain.ReportCache
	activeCategories sync.Map // category -> channel closed when its writer finishes
}

func New(budgets domain.BudgetRepository, transactions domain.TransactionRepository, reports domain.ReportCache) Service {
	return &ledgerService{budgets: budgets, transactions: transactions, reports: reports}
}

// Hold the category across the budget check and insert, including single POSTs.
func (s *ledgerService) lockCategory(ctx context.Context, category string) (func(), error) {
	done := make(chan struct{})
	for ctx.Err() == nil {
		current, busy := s.activeCategories.LoadOrStore(category, done)
		if !busy {
			return func() {
				s.activeCategories.Delete(category)
				close(done)
			}, nil
		}
		select {
		case <-current.(chan struct{}):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, ctx.Err()
}

func (s *ledgerService) SetBudget(ctx context.Context, budget domain.Budget) error {
	if err := budget.Validate(); err != nil {
		return &ValidationError{Message: err.Error()}
	}
	unlock, err := s.lockCategory(ctx, budget.Category)
	if err != nil {
		return err
	}
	defer unlock()
	return s.budgets.SetBudget(ctx, budget)
}

func (s *ledgerService) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	return s.budgets.ListBudgets(ctx)
}

func (s *ledgerService) AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, &ValidationError{Message: err.Error()}
	}
	unlock, err := s.lockCategory(ctx, tx.Category)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer unlock()
	budget, exists, err := s.budgets.GetBudget(ctx, tx.Category)
	if err != nil {
		return domain.Transaction{}, err
	}
	if exists {
		spent, err := s.transactions.SumByCategory(ctx, tx.Category, budget.Period, tx.Date)
		if err != nil {
			return domain.Transaction{}, err
		}
		if spent+tx.Amount > budget.Limit {
			return domain.Transaction{}, domain.ErrBudgetExceeded
		}
	}
	return s.transactions.AddTransaction(ctx, tx)
}

func (s *ledgerService) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.transactions.ListTransactions(ctx)
}

func (s *ledgerService) GetReportSummary(ctx context.Context, from, to string) (map[string]float64, error) {
	report, found, err := s.reports.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, err
	}
	if found {
		log.Println("Report cache hit:", from, to)
		return report, nil
	}
	log.Println("Report cache miss:", from, to)
	report, err = s.calculateReport(ctx, from, to)
	if err != nil {
		return nil, err
	}
	if err := s.reports.SetReportSummary(ctx, from, to, report); err != nil {
		return nil, err
	}
	return report, nil
}

func (s *ledgerService) calculateReport(ctx context.Context, from, to string) (map[string]float64, error) {
	heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				log.Println("Calculating report")
			}
		}
	}()
	defer func() {
		stopHeartbeat()
		<-stopped
		if err := ctx.Err(); err != nil {
			log.Println("Report canceled; heartbeat stopped:", err)
		} else {
			log.Println("Report heartbeat stopped")
		}
	}()

	categories, err := s.transactions.ListReportCategories(ctx, from, to)
	if err != nil {
		return nil, err
	}
	type result struct {
		total float64
		err   error
	}
	results := make([]result, len(categories))
	var workers sync.WaitGroup
	for i, category := range categories {
		if ctx.Err() != nil {
			break
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			results[i].total, results[i].err = s.transactions.SumForPeriod(ctx, category, from, to)
		}()
	}
	workers.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	report := make(map[string]float64, len(categories))
	for i, category := range categories {
		if results[i].err != nil {
			return nil, results[i].err
		}
		report[category] = results[i].total
	}
	return report, nil
}

func (s *ledgerService) LoadBudgets(ctx context.Context, r io.Reader) error {
	fmt.Println("Loading budgets from JSON file")
	var b []domain.Budget
	err := json.NewDecoder(r).Decode(&b)
	if err != nil {
		return fmt.Errorf("failed to decode budgets JSON: %w", err)
	}
	for _, budget := range b {
		if err := budget.Validate(); err != nil {
			return fmt.Errorf("invalid budget: %w", err)
		}
		if err := s.SetBudget(ctx, budget); err != nil {
			return fmt.Errorf("failed to set budget: %w", err)
		}
	}
	return nil
}
