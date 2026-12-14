package domain

import "errors"

var (
	ErrInvalidAmount      = errors.New("amount must be greater than zero")
	ErrInvalidCategory    = errors.New("category is required")
	ErrInvalidDate        = errors.New("date must be YYYY-MM-DD")
	ErrInvalidPeriod      = errors.New("from must be before or equal to to")
	ErrInvalidEmail       = errors.New("email is invalid")
	ErrInvalidPassword    = errors.New("password must be at least 8 characters")
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrBudgetExceeded     = errors.New("transaction exceeds category budget")
	ErrInvalidLimit       = errors.New("budget limit must be greater than or equal to zero")
	ErrInvalidUser        = errors.New("user id is invalid")
)
