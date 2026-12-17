package ledger

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"

	"spendwise/internal/domain"
)

type brokenCache struct{}

var errDown = errors.New("redis down")

func (brokenCache) Get(context.Context, string) ([]byte, bool, error) {
	return nil, false, errDown
}
func (brokenCache) Set(context.Context, string, []byte, time.Duration) error { return errDown }
func (brokenCache) Del(context.Context, ...string) error                    { return errDown }
func (brokenCache) Incr(context.Context, string) (int64, error)             { return 0, errDown }
func (brokenCache) Close() error                                            { return nil }

func TestNopCache(t *testing.T) {
	c := &NopCache{}
	_, hit, err := c.Get(context.Background(), "k")
	if err != nil || hit {
		t.Fatalf("hit=%v err=%v", hit, err)
	}
	if err := c.Set(context.Background(), "k", []byte("v"), time.Second); err != nil {
		t.Fatal(err)
	}
	if err := c.Del(context.Background(), "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Incr(context.Background(), "v"); err != nil {
		t.Fatal(err)
	}
}

func newTestRedis(t *testing.T) (*RedisCache, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rc, err := ConnectRedis(context.Background(), mr.Addr(), "", 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rc.Close() })
	return rc, mr
}

func seedSvc(t *testing.T, c Cache) (*Service, *MemoryStore, uuid.UUID) {
	t.Helper()
	store := NewMemoryStore()
	svc := NewService(store, MemoryBudget{store}, c, 30*time.Second, 20*time.Second, 2, slog.New(slog.NewTextHandler(io.Discard, nil)))
	uid := uuid.New()
	ctx := context.Background()
	day, _ := domain.ParseDate("2026-01-10")
	if _, err := svc.CreateTransaction(ctx, domain.NewTransaction{
		UserID: uid, AmountCents: 1000, Category: "food", OccurredOn: day,
	}); err != nil {
		t.Fatal(err)
	}
	return svc, store, uid
}

func TestSummary_MissThenHit(t *testing.T) {
	rc, mr := newTestRedis(t)
	svc, _, uid := seedSvc(t, rc)
	ctx := context.Background()

	first, err := svc.Summary(ctx, uid, "2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if first.CacheHit || first.TotalSpentCents != 1000 {
		t.Fatalf("first: %+v", first)
	}
	key := ReportSummaryKey(uid, "2026-01-01", "2026-01-31", 1)
	if !mr.Exists(key) {
		t.Fatalf("missing key %s keys=%v", key, mr.Keys())
	}

	second, err := svc.Summary(ctx, uid, "2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if !second.CacheHit {
		t.Fatal("second must be cache hit")
	}
	st := svc.CacheStats()
	if st.Hits < 1 || st.Misses < 1 {
		t.Fatalf("stats %+v", st)
	}
}

func TestSummary_VersionBumpWithoutScan(t *testing.T) {
	rc, mr := newTestRedis(t)
	svc, _, uid := seedSvc(t, rc)
	ctx := context.Background()

	if _, err := svc.Summary(ctx, uid, "2026-01-01", "2026-01-31"); err != nil {
		t.Fatal(err)
	}
	oldKey := ReportSummaryKey(uid, "2026-01-01", "2026-01-31", 1)

	day, _ := domain.ParseDate("2026-01-11")
	if _, err := svc.CreateTransaction(ctx, domain.NewTransaction{
		UserID: uid, AmountCents: 500, Category: "food", OccurredOn: day,
	}); err != nil {
		t.Fatal(err)
	}

	sum, err := svc.Summary(ctx, uid, "2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if sum.TotalSpentCents != 1500 || sum.CacheHit {
		t.Fatalf("stale or hit: %+v", sum)
	}
	newKey := ReportSummaryKey(uid, "2026-01-01", "2026-01-31", 2)
	if !mr.Exists(newKey) {
		t.Fatalf("want %s, keys=%v", newKey, mr.Keys())
	}
	_ = oldKey
}

func TestListBudgets_CacheAndInvalidate(t *testing.T) {
	rc, mr := newTestRedis(t)
	store := NewMemoryStore()
	svc := NewService(store, MemoryBudget{store}, rc, 30*time.Second, 20*time.Second, 2, slog.New(slog.NewTextHandler(io.Discard, nil)))
	uid := uuid.New()
	ctx := context.Background()

	if _, err := svc.UpsertBudget(ctx, uid, "food", 5000); err != nil {
		t.Fatal(err)
	}
	key := BudgetsKey(uid)

	for i := 0; i < 2; i++ {
		got, err := svc.ListBudgets(ctx, uid)
		if err != nil || len(got) != 1 || got[0].LimitCents != 5000 {
			t.Fatalf("list #%d: %+v %v", i, got, err)
		}
	}
	if !mr.Exists(key) {
		t.Fatal("budgets key missing")
	}

	if _, err := svc.UpsertBudget(ctx, uid, "food", 7000); err != nil {
		t.Fatal(err)
	}
	if mr.Exists(key) {
		t.Fatal("UpsertBudget must DEL budgets key")
	}
	got, err := svc.ListBudgets(ctx, uid)
	if err != nil || got[0].LimitCents != 7000 {
		t.Fatalf("after invalidate: %+v %v", got, err)
	}
}

func TestSummary_CacheDownFallsBack(t *testing.T) {
	svc, _, uid := seedSvc(t, brokenCache{})
	sum, err := svc.Summary(context.Background(), uid, "2026-01-01", "2026-01-31")
	if err != nil || sum.TotalSpentCents != 1000 {
		t.Fatalf("must work without redis: %+v %v", sum, err)
	}
	if svc.CacheStats().GetErrors < 1 {
		t.Fatalf("expected get_errors: %+v", svc.CacheStats())
	}
}

func TestConnectRedis_FailsCleanly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := ConnectRedis(ctx, "127.0.0.1:1", "", 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil {
		t.Fatal("expected ping error")
	}
}
