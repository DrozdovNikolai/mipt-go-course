package main

import (
	"context"
	"io"
	"ledger"
	"testing"
)

// This stub controls service responses so HTTP tests can check status codes and DTOs.
// The real budget rule is checked by Ledger's tests.
type stubService struct {
	budget             *ledger.Budget
	transactions       []ledger.Transaction
	setBudgetErr       error
	addTransactionErr  error
	importTransactions func(context.Context, []ledger.Transaction, int) (ledger.ImportSummary, error)
}

func setup(t *testing.T) (*handlers, *stubService) {
	t.Helper()
	svc := &stubService{}
	return newHandlers(svc), svc
}

func (s *stubService) SetBudget(ctx context.Context, b ledger.Budget) error {
	if s.setBudgetErr != nil {
		return s.setBudgetErr
	}
	s.budget = &b
	return nil
}

func (s *stubService) ListBudgets(ctx context.Context) ([]ledger.Budget, error) {
	if s.budget == nil {
		return []ledger.Budget{}, nil
	}
	return []ledger.Budget{*s.budget}, nil
}

func (s *stubService) AddTransaction(ctx context.Context, tx ledger.Transaction) (ledger.Transaction, error) {
	if s.addTransactionErr != nil {
		return ledger.Transaction{}, s.addTransactionErr
	}
	tx.ID = len(s.transactions) + 1
	s.transactions = append(s.transactions, tx)
	return tx, nil
}

func (s *stubService) ListTransactions(ctx context.Context) ([]ledger.Transaction, error) {
	return s.transactions, nil
}

func (s *stubService) GetReportSummary(context.Context, string, string) (map[string]float64, error) {
	return map[string]float64{}, nil
}

func (s *stubService) LoadBudgets(ctx context.Context, r io.Reader) error {
	return nil
}

func (s *stubService) ImportTransactions(ctx context.Context, txs []ledger.Transaction, workers int) (ledger.ImportSummary, error) {
	return s.importTransactions(ctx, txs, workers)
}
