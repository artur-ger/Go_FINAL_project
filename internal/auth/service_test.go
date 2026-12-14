package auth

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"spendwise/internal/domain"
	"spendwise/internal/platform/jwtx"
)

type memUsers struct {
	mu sync.Mutex
	by map[string]User
}

func (m *memUsers) Create(_ context.Context, u User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.by == nil {
		m.by = map[string]User{}
	}
	if _, ok := m.by[u.Email]; ok {
		return domain.ErrEmailTaken
	}
	m.by[u.Email] = u
	return nil
}

func (m *memUsers) GetByEmail(_ context.Context, email string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.by[email]
	if !ok {
		return User{}, domain.ErrInvalidCredentials
	}
	return u, nil
}

func TestRegisterLogin(t *testing.T) {
	svc := NewService(&memUsers{}, "secret-secret-secret", time.Hour)
	ctx := context.Background()
	tok, err := svc.Register(ctx, "User@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if tok.Email != "user@example.com" || tok.AccessToken == "" {
		t.Fatalf("%+v", tok)
	}
	claims, err := jwtx.Parse([]byte("secret-secret-secret"), tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != tok.UserID.String() {
		t.Fatalf("sub %s", claims.Subject)
	}
	_, err = svc.Register(ctx, "user@example.com", "password1")
	if err != domain.ErrEmailTaken {
		t.Fatalf("got %v", err)
	}
	_, err = svc.Login(ctx, "user@example.com", "wrongpass")
	if err != domain.ErrInvalidCredentials {
		t.Fatalf("got %v", err)
	}
	again, err := svc.Login(ctx, "user@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(again.AccessToken, ".") {
		t.Fatal("token")
	}
}
