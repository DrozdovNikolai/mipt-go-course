package main

import (
	"context"
	"encoding/json"
	"errors"
	"gateway/internal/api"
	"io"
	"ledger"
	"net/http"
	"strconv"
)

func (h *handlers) importTransactionsHandler(w http.ResponseWriter, r *http.Request) {
	workers := 4
	if r.URL.Query().Has("workers") {
		n, err := strconv.Atoi(r.URL.Query().Get("workers"))
		if err != nil || n < 1 || n > 32 {
			writeJSON(w, r, http.StatusBadRequest, map[string]string{"error": "workers must be an integer from 1 to 32"})
			return
		}
		workers = n
	}

	var requests []api.CreateTransactionRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&requests); err != nil || requests == nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		writeJSON(w, r, http.StatusBadRequest, map[string]string{"error": "expected a JSON array of transactions"})
		return
	}
	txs := make([]ledger.Transaction, len(requests))
	for i := range requests {
		txs[i] = api.TransactionFromRequest(&requests[i])
	}

	summary, err := h.service.ImportTransactions(r.Context(), txs, workers)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		writeJSON(w, r, http.StatusGatewayTimeout, map[string]string{"error": "request timed out or canceled"})
		return
	}
	if err != nil {
		writeJSON(w, r, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, r, http.StatusOK, summary)
}
