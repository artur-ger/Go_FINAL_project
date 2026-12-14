package auth

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"spendwise/internal/domain"
	"spendwise/internal/platform/jwtx"
)

type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

type UserRepository interface {
	Create(ctx context.Context, u User) error
	GetByEmail(ctx context.Context, email string) (User, error)
}

type Tokens struct {
	AccessToken string
	TokenType   string
	ExpiresIn   int64
	UserID      uuid.UUID
	Email       string
}

type Service struct {
	users  UserRepository
	secret []byte
	ttl    time.Duration
}

func NewService(users UserRepository, secret string, ttl time.Duration) *Service {
	return &Service{users: users, secret: []byte(secret), ttl: ttl}
}

func (s *Service) Register(ctx context.Context, email, password string) (Tokens, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") || len(email) < 5 {
		return Tokens{}, domain.ErrInvalidEmail
	}
	if len(password) < 8 {
		return Tokens{}, domain.ErrInvalidPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Tokens{}, err
	}
	u := User{ID: uuid.New(), Email: email, PasswordHash: string(hash), CreatedAt: time.Now().UTC()}
	if err := s.users.Create(ctx, u); err != nil {
		return Tokens{}, err
	}
	return s.issue(u)
}

func (s *Service) Login(ctx context.Context, email, password string) (Tokens, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		return Tokens{}, domain.ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return Tokens{}, domain.ErrInvalidCredentials
	}
	return s.issue(u)
}

func (s *Service) issue(u User) (Tokens, error) {
	tok, err := jwtx.Sign(s.secret, u.ID.String(), u.Email, s.ttl)
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{
		AccessToken: tok,
		TokenType:   "Bearer",
		ExpiresIn:   int64(s.ttl.Seconds()),
		UserID:      u.ID,
		Email:       u.Email,
	}, nil
}
