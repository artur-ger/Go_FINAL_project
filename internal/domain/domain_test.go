package domain

import "testing"

func TestCheckBudget(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		hasBudget bool
		limit     int64
		spent     int64
		amount    int64
		wantErr   error
	}{
		{name: "no budget allows spend", hasBudget: false, amount: 1000},
		{name: "under limit", hasBudget: true, limit: 5000, spent: 1000, amount: 2000},
		{name: "exact limit", hasBudget: true, limit: 5000, spent: 3000, amount: 2000},
		{name: "over limit", hasBudget: true, limit: 5000, spent: 4000, amount: 2000, wantErr: ErrBudgetExceeded},
		{name: "zero amount", hasBudget: true, limit: 5000, amount: 0, wantErr: ErrInvalidAmount},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := CheckBudget(tc.hasBudget, tc.limit, tc.spent, tc.amount)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr != nil && err != tc.wantErr {
				t.Fatalf("got %v want %v", err, tc.wantErr)
			}
		})
	}
}

func TestParseAmountToCents(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in      any
		want    int64
		wantErr bool
	}{
		{in: 12.34, want: 1234},
		{in: "10.5", want: 1050},
		{in: "10,50", want: 1050},
		{in: 0, wantErr: true},
		{in: -1.0, wantErr: true},
		{in: "", wantErr: true},
	}
	for _, tc := range cases {
		got, err := ParseAmountToCents(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("input %#v: expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("input %#v: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("input %#v: got %d want %d", tc.in, got, tc.want)
		}
	}
}

func TestBuildSummary(t *testing.T) {
	t.Parallel()
	s := BuildSummary("2026-01-01", "2026-01-31", map[string]int64{"food": 3000}, map[string]int64{"food": 10000, "travel": 2000})
	if s.TotalSpentCents != 3000 {
		t.Fatalf("total %d", s.TotalSpentCents)
	}
	if len(s.ByCategory) != 2 {
		t.Fatalf("categories %d", len(s.ByCategory))
	}
}
