package ledger

import (
	"context"
	"time"

	"github.com/google/uuid"

	"spendwise/internal/domain"
)

type TransactionRepository interface {
	Create(ctx context.Context, tx domain.Transaction) error
	ListTransactions(ctx context.Context, userID uuid.UUID) ([]domain.Transaction, error)
	SumByCategory(ctx context.Context, userID uuid.UUID, from, to time.Time) (map[string]int64, error)
}

type BudgetRepository interface {
	Upsert(ctx context.Context, b domain.Budget) (domain.Budget, error)
	ListBudgets(ctx context.Context, userID uuid.UUID) ([]domain.Budget, error)
	GetByCategory(ctx context.Context, userID uuid.UUID, category string) (domain.Budget, bool, error)
}

type ReportCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	DeleteByUser(ctx context.Context, userID uuid.UUID) error
}

type ImportError struct {
	Line    int
	Message string
}

type ImportResult struct {
	Imported int
	Failed   int
	Errors   []ImportError
}

type BulkError struct {
	Index   int
	Message string
}

type BulkResult struct {
	Created int
	Failed  int
	Errors  []BulkError
}
