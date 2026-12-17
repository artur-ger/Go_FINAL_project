package ledger

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"spendwise/internal/domain"
)

func testService() (*Service, *MemoryStore) {
	store := NewMemoryStore()
	svc := NewService(store, MemoryBudget{store}, &NopCache{}, time.Minute, 20*time.Second, 4, nil)
	return svc, store
}

func TestCreateTransactionBudgetRule(t *testing.T) {
	t.Parallel()
	svc, _ := testService()
	uid := uuid.New()
	ctx := context.Background()
	_, err := svc.UpsertBudget(ctx, uid, "food", 1000)
	if err != nil {
		t.Fatal(err)
	}
	day, _ := domain.ParseDate("2026-01-10")
	ok, err := svc.CreateTransaction(ctx, domain.NewTransaction{UserID: uid, AmountCents: 600, Category: "food", OccurredOn: day})
	if err != nil {
		t.Fatal(err)
	}
	if ok.AmountCents != 600 {
		t.Fatalf("amount %d", ok.AmountCents)
	}
	_, err = svc.CreateTransaction(ctx, domain.NewTransaction{UserID: uid, AmountCents: 500, Category: "food", OccurredOn: day})
	if err != domain.ErrBudgetExceeded {
		t.Fatalf("got %v want budget exceeded", err)
	}
	items, _ := svc.ListTransactions(ctx, uid)
	if len(items) != 1 {
		t.Fatalf("persisted %d transactions, want 1", len(items))
	}
}

func TestImportCSV(t *testing.T) {
	t.Parallel()
	svc, _ := testService()
	uid := uuid.New()
	csvBody := "amount,category,description,date\n10.00,food,lunch,2026-01-02\nbad,food,x,2026-01-02\n"
	res, err := svc.ImportCSV(context.Background(), uid, []byte(csvBody))
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 || res.Failed != 1 {
		t.Fatalf("imported=%d failed=%d errors=%v", res.Imported, res.Failed, res.Errors)
	}
}

func TestExportCSV(t *testing.T) {
	t.Parallel()
	svc, _ := testService()
	uid := uuid.New()
	day, _ := domain.ParseDate("2026-01-02")
	_, err := svc.CreateTransaction(context.Background(), domain.NewTransaction{
		UserID: uid, AmountCents: 1999, Category: "taxi", Description: "ride", OccurredOn: day,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := svc.ExportCSV(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("taxi")) || !strings.Contains(string(raw), "19.99") {
		t.Fatalf("csv: %s", raw)
	}
}

func TestBulkCreateRespectsContext(t *testing.T) {
	t.Parallel()
	svc, _ := testService()
	uid := uuid.New()
	day, _ := domain.ParseDate("2026-02-01")
	items := make([]domain.NewTransaction, 20)
	for i := range items {
		items[i] = domain.NewTransaction{AmountCents: 100, Category: "misc", OccurredOn: day}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := svc.BulkCreate(ctx, uid, items)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 0 {
		t.Fatalf("created %d on canceled context", res.Created)
	}
	if res.Failed != len(items) {
		t.Fatalf("failed %d want %d", res.Failed, len(items))
	}
}

func TestSummary(t *testing.T) {
	t.Parallel()
	svc, _ := testService()
	uid := uuid.New()
	ctx := context.Background()
	_, _ = svc.UpsertBudget(ctx, uid, "food", 10000)
	day, _ := domain.ParseDate("2026-03-05")
	_, _ = svc.CreateTransaction(ctx, domain.NewTransaction{UserID: uid, AmountCents: 2500, Category: "food", OccurredOn: day})
	sum, err := svc.Summary(ctx, uid, "2026-03-01", "2026-03-31")
	if err != nil {
		t.Fatal(err)
	}
	if sum.TotalSpentCents != 2500 {
		t.Fatalf("total %d", sum.TotalSpentCents)
	}
}
