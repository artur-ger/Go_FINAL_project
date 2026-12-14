package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	authv1 "spendwise/gen/auth/v1"
	ledgerv1 "spendwise/gen/ledger/v1"
	"spendwise/internal/domain"
	"spendwise/internal/platform/jwtx"
)

type Server struct {
	Router *chi.Mux
	auth   authv1.AuthServiceClient
	ledger ledgerv1.LedgerServiceClient
	secret []byte
}

func New(auth authv1.AuthServiceClient, ledger ledgerv1.LedgerServiceClient, secret string) *Server {
	s := &Server{auth: auth, ledger: ledger, secret: []byte(secret), Router: chi.NewRouter()}
	s.Router.Use(middleware.RequestID)
	s.Router.Use(middleware.RealIP)
	s.Router.Use(middleware.Logger)
	s.Router.Use(middleware.Recoverer)
	s.Router.Use(middleware.Timeout(30 * time.Second))

	s.Router.Get("/ping", s.ping)
	s.Router.Get("/openapi.yaml", s.openapi)
	s.Router.Get("/docs", s.docs)

	s.Router.Post("/api/auth/register", s.register)
	s.Router.Post("/api/auth/login", s.login)

	s.Router.Group(func(r chi.Router) {
		r.Use(s.jwtAuth)
		r.Post("/api/budgets", s.upsertBudget)
		r.Get("/api/budgets", s.listBudgets)
		r.Post("/api/transactions", s.createTransaction)
		r.Get("/api/transactions", s.listTransactions)
		r.Get("/api/transactions/export.csv", s.exportCSV)
		r.Post("/api/transactions/import.csv", s.importCSV)
		r.Post("/api/transactions/bulk", s.bulk)
		r.Get("/api/reports/summary", s.summary)
	})
	return s
}

func (s *Server) ping(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) jwtAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
			return
		}
		claims, err := jwtx.Parse(s.secret, strings.TrimPrefix(h, "Bearer "))
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token")
			return
		}
		ctx := withUserID(r.Context(), claims.Subject)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type authReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var req authReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid json")
		return
	}
	resp, err := s.auth.Register(r.Context(), &authv1.RegisterRequest{Email: req.Email, Password: req.Password})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, authJSON(resp))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req authReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid json")
		return
	}
	resp, err := s.auth.Login(r.Context(), &authv1.LoginRequest{Email: req.Email, Password: req.Password})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, authJSON(resp))
}

func authJSON(resp *authv1.AuthResponse) map[string]any {
	return map[string]any{
		"access_token": resp.GetAccessToken(),
		"token_type":   resp.GetTokenType(),
		"expires_in":   resp.GetExpiresIn(),
		"user_id":      resp.GetUserId(),
		"email":        resp.GetEmail(),
	}
}

type budgetReq struct {
	Category string `json:"category"`
	Limit    any    `json:"limit"`
}

func (s *Server) upsertBudget(w http.ResponseWriter, r *http.Request) {
	var req budgetReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid json")
		return
	}
	cents, err := domain.ParseNonNegativeAmountToCents(req.Limit)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	resp, err := s.ledger.UpsertBudget(r.Context(), &ledgerv1.UpsertBudgetRequest{
		UserId:     userID(r),
		Category:   req.Category,
		LimitCents: cents,
	})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, budgetJSON(resp))
}

func (s *Server) listBudgets(w http.ResponseWriter, r *http.Request) {
	resp, err := s.ledger.ListBudgets(r.Context(), &ledgerv1.ListBudgetsRequest{UserId: userID(r)})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	items := make([]any, 0, len(resp.GetItems()))
	for _, b := range resp.GetItems() {
		items = append(items, budgetJSON(b))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

type txReq struct {
	Amount      any    `json:"amount"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Date        string `json:"date"`
}

func (s *Server) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req txReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid json")
		return
	}
	cents, err := domain.ParseAmountToCents(req.Amount)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	resp, err := s.ledger.CreateTransaction(r.Context(), &ledgerv1.CreateTransactionRequest{
		UserId:      userID(r),
		AmountCents: cents,
		Category:    req.Category,
		Description: req.Description,
		OccurredOn:  req.Date,
	})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, txJSON(resp))
}

func (s *Server) listTransactions(w http.ResponseWriter, r *http.Request) {
	resp, err := s.ledger.ListTransactions(r.Context(), &ledgerv1.ListTransactionsRequest{UserId: userID(r)})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	items := make([]any, 0, len(resp.GetItems()))
	for _, tx := range resp.GetItems() {
		items = append(items, txJSON(tx))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "from and to query params are required (YYYY-MM-DD)")
		return
	}
	resp, err := s.ledger.GetSummary(r.Context(), &ledgerv1.GetSummaryRequest{
		UserId: userID(r),
		From:   from,
		To:     to,
	})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	cats := make([]any, 0, len(resp.GetByCategory()))
	for _, c := range resp.GetByCategory() {
		cats = append(cats, map[string]any{
			"category":             c.GetCategory(),
			"spent":                domain.CentsToDecimal(c.GetSpentCents()),
			"budget":               domain.CentsToDecimal(c.GetBudgetCents()),
			"budget_used_percent":  c.GetBudgetUsedPercent(),
			"spent_cents":          c.GetSpentCents(),
			"budget_cents":         c.GetBudgetCents(),
		})
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"from":              resp.GetFrom(),
		"to":                resp.GetTo(),
		"total_spent":       domain.CentsToDecimal(resp.GetTotalSpentCents()),
		"total_spent_cents": resp.GetTotalSpentCents(),
		"by_category":       cats,
		"cache_hit":         resp.GetCacheHit(),
	})
}

func (s *Server) exportCSV(w http.ResponseWriter, r *http.Request) {
	resp, err := s.ledger.ExportTransactionsCSV(r.Context(), &ledgerv1.ExportCSVRequest{UserId: userID(r)})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=transactions.csv")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(resp.GetContent())
}

func (s *Server) importCSV(w http.ResponseWriter, r *http.Request) {
	var content []byte
	if strings.Contains(r.Header.Get("Content-Type"), "multipart/form-data") {
		f, _, err := r.FormFile("file")
		if err != nil {
			WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "multipart field 'file' is required")
			return
		}
		defer f.Close()
		content, err = io.ReadAll(f)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "cannot read file")
			return
		}
	} else {
		var err error
		content, err = io.ReadAll(r.Body)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "cannot read body")
			return
		}
	}
	resp, err := s.ledger.ImportTransactionsCSV(r.Context(), &ledgerv1.ImportCSVRequest{
		UserId:  userID(r),
		Content: content,
	})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, importJSON(resp))
}

func (s *Server) bulk(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []txReq `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid json")
		return
	}
	items := make([]*ledgerv1.BulkItem, 0, len(req.Items))
	for _, it := range req.Items {
		cents, err := domain.ParseAmountToCents(it.Amount)
		if err != nil {
			cents = 0
		}
		items = append(items, &ledgerv1.BulkItem{
			AmountCents: cents,
			Category:    it.Category,
			Description: it.Description,
			OccurredOn:  it.Date,
		})
	}
	resp, err := s.ledger.BulkCreateTransactions(r.Context(), &ledgerv1.BulkCreateRequest{
		UserId: userID(r),
		Items:  items,
	})
	if err != nil {
		MapGRPC(w, err)
		return
	}
	errs := make([]any, 0, len(resp.GetErrors()))
	for _, e := range resp.GetErrors() {
		errs = append(errs, map[string]any{"index": e.GetIndex(), "message": e.GetMessage()})
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"created": resp.GetCreated(),
		"failed":  resp.GetFailed(),
		"errors":  errs,
	})
}

func txJSON(tx *ledgerv1.Transaction) map[string]any {
	return map[string]any{
		"id":           tx.GetId(),
		"user_id":      tx.GetUserId(),
		"amount":       domain.CentsToDecimal(tx.GetAmountCents()),
		"amount_cents": tx.GetAmountCents(),
		"category":     tx.GetCategory(),
		"description":  tx.GetDescription(),
		"date":         tx.GetOccurredOn(),
		"created_at":   tx.GetCreatedAt(),
	}
}

func budgetJSON(b *ledgerv1.Budget) map[string]any {
	return map[string]any{
		"id":          b.GetId(),
		"user_id":     b.GetUserId(),
		"category":    b.GetCategory(),
		"limit":       domain.CentsToDecimal(b.GetLimitCents()),
		"limit_cents": b.GetLimitCents(),
		"updated_at":  b.GetUpdatedAt(),
	}
}

func importJSON(resp *ledgerv1.ImportResult) map[string]any {
	errs := make([]any, 0, len(resp.GetErrors()))
	for _, e := range resp.GetErrors() {
		errs = append(errs, map[string]any{"line": e.GetLine(), "message": e.GetMessage()})
	}
	return map[string]any{"imported": resp.GetImported(), "failed": resp.GetFailed(), "errors": errs}
}

func (s *Server) openapi(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	_, _ = w.Write(OpenAPI)
}

func (s *Server) docs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!doctype html>
<html><head><title>Spendwise API</title>
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head><body>
<div id="swagger-ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>window.ui = SwaggerUIBundle({ url: '/openapi.yaml', dom_id: '#swagger-ui' });</script>
</body></html>`)
}
