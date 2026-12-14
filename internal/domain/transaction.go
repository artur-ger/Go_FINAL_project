package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type Transaction struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	AmountCents int64
	Category    string
	Description string
	OccurredOn  time.Time
	CreatedAt   time.Time
}

type NewTransaction struct {
	UserID      uuid.UUID
	AmountCents int64
	Category    string
	Description string
	OccurredOn  time.Time
}

func (n NewTransaction) Validate() error {
	if n.AmountCents <= 0 {
		return ErrInvalidAmount
	}
	if strings.TrimSpace(n.Category) == "" {
		return ErrInvalidCategory
	}
	if n.OccurredOn.IsZero() {
		return ErrInvalidDate
	}
	return nil
}
