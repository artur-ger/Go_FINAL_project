package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func CentsToDecimal(cents int64) float64 {
	return float64(cents) / 100.0
}

func ParseAmountToCents(raw any) (int64, error) {
	switch v := raw.(type) {
	case nil:
		return 0, ErrInvalidAmount
	case int:
		return intToCents(int64(v))
	case int64:
		return intToCents(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, ErrInvalidAmount
		}
		cents := int64(math.Round(v * 100))
		if cents <= 0 {
			return 0, ErrInvalidAmount
		}
		return cents, nil
	case string:
		s := strings.TrimSpace(strings.ReplaceAll(v, ",", "."))
		if s == "" {
			return 0, ErrInvalidAmount
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, ErrInvalidAmount
		}
		return ParseAmountToCents(f)
	default:
		return 0, fmt.Errorf("%w: unsupported amount type", ErrInvalidAmount)
	}
}

func intToCents(v int64) (int64, error) {
	if v <= 0 {
		return 0, ErrInvalidAmount
	}
	return v, nil
}

func ParseNonNegativeAmountToCents(raw any) (int64, error) {
	switch v := raw.(type) {
	case int:
		if v < 0 {
			return 0, ErrInvalidLimit
		}
		return int64(v), nil
	case int64:
		if v < 0 {
			return 0, ErrInvalidLimit
		}
		return v, nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return 0, ErrInvalidLimit
		}
		return int64(math.Round(v * 100)), nil
	case string:
		s := strings.TrimSpace(strings.ReplaceAll(v, ",", "."))
		if s == "" {
			return 0, ErrInvalidLimit
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, ErrInvalidLimit
		}
		return ParseNonNegativeAmountToCents(f)
	default:
		return 0, ErrInvalidLimit
	}
}

func FormatCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}
