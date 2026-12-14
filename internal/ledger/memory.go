package ledger

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"spendwise/internal/domain"
)

type MemoryStore struct {
	mu   sync.Mutex
	tx   []domain.Transaction
	budg map[string]domain.Budget
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{budg: map[string]domain.Budget{}}
}

func key(user uuid.UUID, cat string) string {
	return user.String() + "|" + cat
}

func (m *MemoryStore) Create(_ context.Context, tx domain.Transaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tx = append(m.tx, tx)
	return nil
}

func (m *MemoryStore) ListTransactions(_ context.Context, userID uuid.UUID) ([]domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Transaction
	for _, tx := range m.tx {
		if tx.UserID == userID {
			out = append(out, tx)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OccurredOn.After(out[j].OccurredOn) })
	return out, nil
}

func (m *MemoryStore) SumByCategory(_ context.Context, userID uuid.UUID, from, to time.Time) (map[string]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]int64{}
	for _, tx := range m.tx {
		if tx.UserID != userID {
			continue
		}
		d := tx.OccurredOn
		if (d.Equal(from) || d.After(from)) && (d.Equal(to) || d.Before(to)) {
			out[tx.Category] += tx.AmountCents
		}
	}
	return out, nil
}

func (m *MemoryStore) Upsert(_ context.Context, b domain.Budget) (domain.Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key(b.UserID, b.Category)
	if old, ok := m.budg[k]; ok {
		old.LimitCents = b.LimitCents
		old.UpdatedAt = b.UpdatedAt
		m.budg[k] = old
		return old, nil
	}
	m.budg[k] = b
	return b, nil
}

func (m *MemoryStore) ListByUserBudgets(_ context.Context, userID uuid.UUID) ([]domain.Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Budget
	for _, b := range m.budg {
		if b.UserID == userID {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.Compare(out[i].Category, out[j].Category) < 0 })
	return out, nil
}

func (m *MemoryStore) GetByCategory(_ context.Context, userID uuid.UUID, category string) (domain.Budget, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.budg[key(userID, category)]
	return b, ok, nil
}

type MemoryBudget struct{ *MemoryStore }

func (m MemoryBudget) ListBudgets(ctx context.Context, userID uuid.UUID) ([]domain.Budget, error) {
	return m.ListByUserBudgets(ctx, userID)
}
