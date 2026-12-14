package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type Budget struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Category   string
	LimitCents int64
	UpdatedAt  time.Time
}

func ValidateBudget(category string, limitCents int64) error {
	if strings.TrimSpace(category) == "" {
		return ErrInvalidCategory
	}
	if limitCents < 0 {
		return ErrInvalidLimit
	}
	return nil
}

func CheckBudget(hasBudget bool, limitCents, alreadySpentCents, amountCents int64) error {
	if amountCents <= 0 {
		return ErrInvalidAmount
	}
	if !hasBudget {
		return nil
	}
	if alreadySpentCents+amountCents > limitCents {
		return ErrBudgetExceeded
	}
	return nil
}
