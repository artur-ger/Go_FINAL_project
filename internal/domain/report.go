package domain

type CategoryBreakdown struct {
	Category           string
	SpentCents         int64
	BudgetCents        int64
	BudgetUsedPercent  float64
}

type Summary struct {
	From            string
	To              string
	TotalSpentCents int64
	ByCategory      []CategoryBreakdown
	CacheHit        bool
}

func BuildSummary(from, to string, spent map[string]int64, budgets map[string]int64) Summary {
	total := int64(0)
	seen := make(map[string]struct{})
	var cats []string
	for c := range spent {
		if _, ok := seen[c]; !ok {
			seen[c] = struct{}{}
			cats = append(cats, c)
		}
	}
	for c := range budgets {
		if _, ok := seen[c]; !ok {
			seen[c] = struct{}{}
			cats = append(cats, c)
		}
	}
	out := make([]CategoryBreakdown, 0, len(cats))
	for _, c := range cats {
		s := spent[c]
		total += s
		b := budgets[c]
		pct := 0.0
		if b > 0 {
			pct = float64(s) / float64(b) * 100
		}
		out = append(out, CategoryBreakdown{
			Category:          c,
			SpentCents:        s,
			BudgetCents:       b,
			BudgetUsedPercent: pct,
		})
	}
	return Summary{
		From:            from,
		To:              to,
		TotalSpentCents: total,
		ByCategory:      out,
	}
}
