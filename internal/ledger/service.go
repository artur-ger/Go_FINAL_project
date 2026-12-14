package ledger

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"spendwise/internal/domain"
)

type Service struct {
	tx     TransactionRepository
	budget BudgetRepository
	cache  ReportCache
	ttl    time.Duration
	workers int
	log    *slog.Logger
}

func NewService(tx TransactionRepository, budget BudgetRepository, cache ReportCache, ttl time.Duration, workers int, log *slog.Logger) *Service {
	if workers < 1 {
		workers = 1
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{tx: tx, budget: budget, cache: cache, ttl: ttl, workers: workers, log: log}
}

func (s *Service) CreateTransaction(ctx context.Context, in domain.NewTransaction) (domain.Transaction, error) {
	if err := in.Validate(); err != nil {
		return domain.Transaction{}, err
	}
	in.Category = strings.TrimSpace(in.Category)
	b, ok, err := s.budget.GetByCategory(ctx, in.UserID, in.Category)
	if err != nil {
		return domain.Transaction{}, err
	}
	spent := int64(0)
	if ok {
		from := time.Date(in.OccurredOn.Year(), in.OccurredOn.Month(), 1, 0, 0, 0, 0, time.UTC)
		to := from.AddDate(0, 1, 0).Add(-time.Nanosecond)
		sums, err := s.tx.SumByCategory(ctx, in.UserID, from, to)
		if err != nil {
			return domain.Transaction{}, err
		}
		spent = sums[in.Category]
		if err := domain.CheckBudget(true, b.LimitCents, spent, in.AmountCents); err != nil {
			return domain.Transaction{}, err
		}
	}
	now := time.Now().UTC()
	tx := domain.Transaction{
		ID:          uuid.New(),
		UserID:      in.UserID,
		AmountCents: in.AmountCents,
		Category:    in.Category,
		Description: strings.TrimSpace(in.Description),
		OccurredOn:  in.OccurredOn,
		CreatedAt:   now,
	}
	if err := s.tx.Create(ctx, tx); err != nil {
		return domain.Transaction{}, err
	}
	_ = s.cache.DeleteByUser(ctx, in.UserID)
	return tx, nil
}

func (s *Service) ListTransactions(ctx context.Context, userID uuid.UUID) ([]domain.Transaction, error) {
	return s.tx.ListTransactions(ctx, userID)
}

func (s *Service) UpsertBudget(ctx context.Context, userID uuid.UUID, category string, limitCents int64) (domain.Budget, error) {
	category = strings.TrimSpace(category)
	if err := domain.ValidateBudget(category, limitCents); err != nil {
		return domain.Budget{}, err
	}
	b := domain.Budget{
		ID:         uuid.New(),
		UserID:     userID,
		Category:   category,
		LimitCents: limitCents,
		UpdatedAt:  time.Now().UTC(),
	}
	out, err := s.budget.Upsert(ctx, b)
	if err != nil {
		return domain.Budget{}, err
	}
	_ = s.cache.DeleteByUser(ctx, userID)
	return out, nil
}

func (s *Service) ListBudgets(ctx context.Context, userID uuid.UUID) ([]domain.Budget, error) {
	return s.budget.ListBudgets(ctx, userID)
}

func (s *Service) Summary(ctx context.Context, userID uuid.UUID, fromStr, toStr string) (domain.Summary, error) {
	from, err := domain.ParseDate(fromStr)
	if err != nil {
		return domain.Summary{}, err
	}
	to, err := domain.ParseDate(toStr)
	if err != nil {
		return domain.Summary{}, err
	}
	if to.Before(from) {
		return domain.Summary{}, domain.ErrInvalidPeriod
	}
	key := fmt.Sprintf("report:%s:%s:%s", userID.String(), fromStr, toStr)
	if raw, hit, err := s.cache.Get(ctx, key); err == nil && hit {
		var sum domain.Summary
		if json.Unmarshal(raw, &sum) == nil {
			sum.CacheHit = true
			s.log.Info("report cache hit", "key", key, "user_id", userID.String())
			return sum, nil
		}
	} else if err != nil {
		s.log.Warn("report cache get failed", "err", err)
	} else {
		s.log.Info("report cache miss", "key", key, "user_id", userID.String())
	}

	end := to.Add(24*time.Hour - time.Nanosecond)
	spent, err := s.tx.SumByCategory(ctx, userID, from, end)
	if err != nil {
		return domain.Summary{}, err
	}
	budgets, err := s.budget.ListBudgets(ctx, userID)
	if err != nil {
		return domain.Summary{}, err
	}
	bmap := map[string]int64{}
	for _, b := range budgets {
		bmap[b.Category] = b.LimitCents
	}
	sum := domain.BuildSummary(fromStr, toStr, spent, bmap)
	if raw, err := json.Marshal(sum); err == nil {
		if err := s.cache.Set(ctx, key, raw, s.ttl); err != nil {
			s.log.Warn("report cache set failed", "err", err)
		}
	}
	sum.CacheHit = false
	return sum, nil
}

func (s *Service) ExportCSV(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	items, err := s.tx.ListTransactions(ctx, userID)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"id", "amount", "category", "description", "date"})
	for _, tx := range items {
		_ = w.Write([]string{
			tx.ID.String(),
			domain.FormatCents(tx.AmountCents),
			tx.Category,
			tx.Description,
			domain.FormatDate(tx.OccurredOn),
		})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func (s *Service) ImportCSV(ctx context.Context, userID uuid.UUID, content []byte) (ImportResult, error) {
	r := csv.NewReader(bytes.NewReader(content))
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil {
		return ImportResult{}, fmt.Errorf("%w: csv header required", domain.ErrInvalidAmount)
	}
	idx := csvIndex(header)
	if idx.amount < 0 || idx.category < 0 || idx.date < 0 {
		return ImportResult{}, fmt.Errorf("%w: csv must contain amount,category,date columns", domain.ErrInvalidCategory)
	}
	res := ImportResult{}
	line := 1
	for {
		line++
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			res.Failed++
			res.Errors = append(res.Errors, ImportError{Line: line, Message: err.Error()})
			continue
		}
		in, err := rowToTx(userID, rec, idx)
		if err != nil {
			res.Failed++
			res.Errors = append(res.Errors, ImportError{Line: line, Message: err.Error()})
			continue
		}
		if _, err := s.CreateTransaction(ctx, in); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, ImportError{Line: line, Message: err.Error()})
			continue
		}
		res.Imported++
	}
	return res, nil
}

type csvCols struct {
	amount, category, description, date int
}

func csvIndex(header []string) csvCols {
	idx := csvCols{amount: -1, category: -1, description: -1, date: -1}
	for i, h := range header {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "amount", "sum", "сумма":
			idx.amount = i
		case "category", "категория":
			idx.category = i
		case "description", "desc", "описание":
			idx.description = i
		case "date", "occurred_on", "дата":
			idx.date = i
		}
	}
	return idx
}

func rowToTx(userID uuid.UUID, rec []string, idx csvCols) (domain.NewTransaction, error) {
	get := func(i int) string {
		if i < 0 || i >= len(rec) {
			return ""
		}
		return rec[i]
	}
	cents, err := domain.ParseAmountToCents(get(idx.amount))
	if err != nil {
		return domain.NewTransaction{}, err
	}
	d, err := domain.ParseDate(get(idx.date))
	if err != nil {
		return domain.NewTransaction{}, err
	}
	return domain.NewTransaction{
		UserID:      userID,
		AmountCents: cents,
		Category:    get(idx.category),
		Description: get(idx.description),
		OccurredOn:  d,
	}, nil
}

func (s *Service) BulkCreate(ctx context.Context, userID uuid.UUID, items []domain.NewTransaction) (BulkResult, error) {
	type job struct {
		i  int
		in domain.NewTransaction
	}
	jobs := make(chan job)
	var created atomic.Int64
	var mu sync.Mutex
	res := BulkResult{}

	var wg sync.WaitGroup
	worker := func() {
		defer wg.Done()
		for j := range jobs {
			if ctx.Err() != nil {
				mu.Lock()
				res.Failed++
				res.Errors = append(res.Errors, BulkError{Index: j.i, Message: ctx.Err().Error()})
				mu.Unlock()
				continue
			}
			j.in.UserID = userID
			if _, err := s.CreateTransaction(ctx, j.in); err != nil {
				mu.Lock()
				res.Failed++
				res.Errors = append(res.Errors, BulkError{Index: j.i, Message: err.Error()})
				mu.Unlock()
				continue
			}
			created.Add(1)
		}
	}
	n := s.workers
	if n > len(items) && len(items) > 0 {
		n = len(items)
	}
	wg.Add(n)
	for i := 0; i < n; i++ {
		go worker()
	}

loop:
	for i, in := range items {
		select {
		case <-ctx.Done():
			mu.Lock()
			for j := i; j < len(items); j++ {
				res.Failed++
				res.Errors = append(res.Errors, BulkError{Index: j, Message: ctx.Err().Error()})
			}
			mu.Unlock()
			break loop
		case jobs <- job{i: i, in: in}:
		}
	}
	close(jobs)
	wg.Wait()
	res.Created = int(created.Load())
	return res, nil
}
