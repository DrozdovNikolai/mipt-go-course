package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gateway/internal/api"
	"ledger"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	timeout := 2 * time.Second
	if value := os.Getenv("REQUEST_TIMEOUT"); value != "" {
		var err error
		timeout, err = time.ParseDuration(value)
		if err != nil || timeout <= 0 {
			log.Fatal("REQUEST_TIMEOUT must be a positive duration such as 2s or 50ms")
		}
	}

	svc, closeFn, err := ledger.New(context.Background())
	if err != nil {
		log.Fatalf("connect Ledger: %v", err)
	}
	defer closeFn()
	h := newHandlers(svc)

	http.HandleFunc("/ping", pingHandler)

	http.HandleFunc("POST /api/transactions", h.createTransactionHandler)
	http.HandleFunc("POST /api/transactions/bulk", h.importTransactionsHandler)
	http.HandleFunc("GET /api/transactions", h.listTransactionsHandler)

	http.HandleFunc("POST /api/budgets", h.createBudgetHandler)
	http.HandleFunc("GET /api/budgets", h.listBudgetsHandler)

	http.HandleFunc("GET /api/reports/summary", h.reportSummaryHandler)

	http.HandleFunc("/", notFoundHandler)

	fmt.Println("Gateway service started on :8080")

	err = http.ListenAndServe(":8080", loggingMiddleware(timeoutMiddleware(http.DefaultServeMux, timeout)))
	if err != nil {
		fmt.Println("server error:", err)
	}
}

type handlers struct {
	service ledger.Service
}

func newHandlers(service ledger.Service) *handlers {
	return &handlers{service: service}
}

func notFoundHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusNotFound, map[string]interface{}{"error": "not found"})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		timeStart := time.Now()

		next.ServeHTTP(w, r)

		log.Printf("Processed %s request for %s in %v\n", r.Method, r.URL.Path, time.Since(timeStart))
	})
}

func timeoutMiddleware(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		// A POST may still be reading JSON when its deadline expires.
		if r.Body != nil && r.Body != http.NoBody {
			deadline, _ := ctx.Deadline()
			controller := http.NewResponseController(w)
			if err := controller.SetReadDeadline(deadline); err == nil {
				defer controller.SetReadDeadline(time.Time{})
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, value any) {
	ctx := r.Context()
	deadline, hasDeadline := ctx.Deadline()
	if ctx.Err() != nil || (hasDeadline && !time.Now().Before(deadline)) {
		status = http.StatusGatewayTimeout
		value = map[string]string{"error": "request timed out or canceled"}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func (h *handlers) listTransactionsHandler(w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodGet {
		writeJSON(w, r, http.StatusMethodNotAllowed, map[string]interface{}{"error": "method not allowed"})
		return
	}

	transactions, err := h.service.ListTransactions(r.Context())
	if err != nil {
		writeJSON(w, r, http.StatusInternalServerError, map[string]interface{}{"error": err.Error()})
		return
	}

	transactionResponses := make([]api.TransactionResponse, len(transactions))
	for i, t := range transactions {
		transactionResponses[i] = api.TransactionToResponse(&t)
	}

	writeJSON(w, r, http.StatusOK, transactionResponses)
}

func (h *handlers) createTransactionHandler(w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodPost {
		writeJSON(w, r, http.StatusMethodNotAllowed, map[string]interface{}{"error": "method not allowed"})
		return
	}

	jsonDecoder := json.NewDecoder(r.Body)
	var req api.CreateTransactionRequest
	err := jsonDecoder.Decode(&req)
	if err != nil {
		writeJSON(w, r, http.StatusBadRequest, map[string]interface{}{"error": "invalid request body"})
		return
	}

	transaction := api.TransactionFromRequest(&req)

	transaction, err = h.service.AddTransaction(r.Context(), transaction)
	if err != nil {
		status := http.StatusInternalServerError
		var validationErr *ledger.ValidationError
		if errors.As(err, &validationErr) {
			status = http.StatusBadRequest
		} else if errors.Is(err, ledger.ErrBudgetExceeded) {
			status = http.StatusConflict
		}
		writeJSON(w, r, status, map[string]interface{}{"error": err.Error()})
		return
	}

	writeJSON(w, r, http.StatusCreated, api.TransactionToResponse(&transaction))

}

func (h *handlers) listBudgetsHandler(w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodGet {
		writeJSON(w, r, http.StatusMethodNotAllowed, map[string]interface{}{"error": "method not allowed"})
		return
	}

	budgets, err := h.service.ListBudgets(r.Context())
	if err != nil {
		writeJSON(w, r, http.StatusInternalServerError, map[string]interface{}{"error": err.Error()})
		return
	}
	budgetResponses := make([]api.BudgetResponse, len(budgets))
	for i, b := range budgets {
		budgetResponses[i] = api.BudgetToResponse(&b)
	}

	writeJSON(w, r, http.StatusOK, budgetResponses)
}

func (h *handlers) createBudgetHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, r, http.StatusMethodNotAllowed, map[string]interface{}{"error": "method not allowed"})
		return
	}

	jsonDecoder := json.NewDecoder(r.Body)
	var req api.CreateBudgetRequest
	err := jsonDecoder.Decode(&req)
	if err != nil {
		writeJSON(w, r, http.StatusBadRequest, map[string]interface{}{"error": "invalid request body"})
		return
	}

	budget := api.BudgetFromRequest(&req)

	if err := h.service.SetBudget(r.Context(), budget); err != nil {
		status := http.StatusInternalServerError
		var validationErr *ledger.ValidationError
		if errors.As(err, &validationErr) {
			status = http.StatusBadRequest
		}
		writeJSON(w, r, status, map[string]interface{}{"error": err.Error()})
		return
	}

	writeJSON(w, r, http.StatusCreated, api.BudgetToResponse(&budget))
}

func pingHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, r, http.StatusMethodNotAllowed, map[string]interface{}{"error": "method not allowed"})
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]interface{}{"message": "pong"})
}

func (h *handlers) reportSummaryHandler(w http.ResponseWriter, r *http.Request) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	start, fromErr := time.Parse(time.DateOnly, from)
	end, toErr := time.Parse(time.DateOnly, to)
	if fromErr != nil || toErr != nil || start.Year() < 1 || end.Year() < 1 {
		writeJSON(w, r, http.StatusBadRequest, map[string]string{"error": "from and to must be valid dates in YYYY-MM-DD format"})
		return
	}
	if start.After(end) {
		writeJSON(w, r, http.StatusBadRequest, map[string]string{"error": "from must be on or before to"})
		return
	}
	report, err := h.service.GetReportSummary(r.Context(), from, to)
	if err != nil {
		writeJSON(w, r, http.StatusInternalServerError, map[string]interface{}{"error": err.Error()})
		return
	}
	writeJSON(w, r, http.StatusOK, report)
}
