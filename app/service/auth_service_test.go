package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type fakeUserStore struct {
	mu     sync.Mutex
	nextID int
	byID   map[int]*model.User
	byMail map[string]*model.User
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{
		nextID: 1,
		byID:   make(map[int]*model.User),
		byMail: make(map[string]*model.User),
	}
}

func (f *fakeUserStore) Create(_ context.Context, name, email, role, passwordHash string) (*model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.byMail[email]; ok {
		return nil, repository.ErrDuplicate
	}
	u := &model.User{
		ID:           f.nextID,
		Name:         name,
		Email:        email,
		Role:         role,
		PasswordHash: passwordHash,
		IsActive:     true,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	f.nextID++
	f.byID[u.ID] = u
	f.byMail[email] = u
	return u, nil
}

func (f *fakeUserStore) FindByEmail(_ context.Context, email string) (*model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.byMail[email]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return u, nil
}

func (f *fakeUserStore) FindByID(_ context.Context, id int) (*model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.byID[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return u, nil
}

type fakeTokenStore struct {
	mu     sync.Mutex
	nextID int
	byHash map[string]*model.RefreshToken
}

func newFakeTokenStore() *fakeTokenStore {
	return &fakeTokenStore{
		nextID: 1,
		byHash: make(map[string]*model.RefreshToken),
	}
}

func (f *fakeTokenStore) Create(_ context.Context, userID int, tokenHash string, expiresAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.byHash[tokenHash] = &model.RefreshToken{
		ID:        f.nextID,
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
	}
	f.nextID++
	return nil
}

func (f *fakeTokenStore) RevokeIfActive(_ context.Context, tokenHash string) (*model.RefreshToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rt, ok := f.byHash[tokenHash]
	if !ok || rt.Revoked || !rt.ExpiresAt.After(time.Now()) {
		return nil, repository.ErrNotFound
	}
	rt.Revoked = true
	return rt, nil
}

func (f *fakeTokenStore) RevokeByHashAndUser(_ context.Context, tokenHash string, userID int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	rt, ok := f.byHash[tokenHash]
	if !ok || rt.UserID != userID || rt.Revoked {
		return repository.ErrNotFound
	}
	rt.Revoked = true
	return nil
}

func newTestAuthService() (*AuthService, *fakeUserStore, *fakeTokenStore) {
	users := newFakeUserStore()
	tokens := newFakeTokenStore()
	svc := NewAuthService(users, tokens, AuthConfig{
		JWTSecret:        "test-jwt-secret-key-at-least-32-bytes",
		JWTIssuer:        "mentora",
		AccessTTLMinutes: 15,
		RefreshTTLDays:   7,
	})
	return svc, users, tokens
}

func assertStatusCode(t *testing.T, err error, wantStatus int, wantCode string) {
	t.Helper()
	var se *helper.StatusError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v, want *helper.StatusError", err)
	}
	if se.Status != wantStatus || se.Code != wantCode {
		t.Fatalf("got (%d, %s), want (%d, %s)", se.Status, se.Code, wantStatus, wantCode)
	}
}

func TestAuthService_Flow(t *testing.T) {
	ctx := context.Background()
	svc, users, tokens := newTestAuthService()

	u, err := svc.Register(ctx, model.RegisterRequest{
		Name:     "Aufaa",
		Email:    "aufaa@example.com",
		Password: "Rahasia123",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if u.Role != "peserta" {
		t.Fatalf("role = %q, want peserta", u.Role)
	}

	_, err = svc.Register(ctx, model.RegisterRequest{
		Name:     "Aufaa 2",
		Email:    "aufaa@example.com",
		Password: "Rahasia123",
	})
	assertStatusCode(t, err, 409, "EMAIL_TAKEN")

	loginTokens, err := svc.Login(ctx, model.LoginRequest{
		Email:    "aufaa@example.com",
		Password: "Rahasia123",
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if loginTokens.AccessToken == "" || loginTokens.RefreshToken == "" {
		t.Fatal("expected access and refresh tokens")
	}
	if _, ok := tokens.byHash[loginTokens.RefreshToken]; ok {
		t.Fatal("plaintext refresh token must not be stored")
	}

	_, err = svc.Login(ctx, model.LoginRequest{
		Email:    "aufaa@example.com",
		Password: "WrongPassword1",
	})
	assertStatusCode(t, err, 401, "INVALID_CREDENTIALS")

	_, err = svc.Login(ctx, model.LoginRequest{
		Email:    "missing@example.com",
		Password: "WrongPassword1",
	})
	assertStatusCode(t, err, 401, "INVALID_CREDENTIALS")

	rotated, err := svc.Refresh(ctx, model.RefreshRequest{RefreshToken: loginTokens.RefreshToken})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if rotated.RefreshToken == loginTokens.RefreshToken {
		t.Fatal("expected new rotated refresh token")
	}

	_, err = svc.Refresh(ctx, model.RefreshRequest{RefreshToken: loginTokens.RefreshToken})
	assertStatusCode(t, err, 401, "INVALID_REFRESH_TOKEN")

	if err := svc.Logout(ctx, u.ID, model.LogoutRequest{RefreshToken: rotated.RefreshToken}); err != nil {
		t.Fatalf("logout: %v", err)
	}

	_, err = svc.Refresh(ctx, model.RefreshRequest{RefreshToken: rotated.RefreshToken})
	assertStatusCode(t, err, 401, "INVALID_REFRESH_TOKEN")

	me, err := svc.Me(ctx, u.ID)
	if err != nil {
		t.Fatalf("me: %v", err)
	}
	if me.Email != "aufaa@example.com" {
		t.Fatalf("me email = %q", me.Email)
	}

	users.byID[u.ID].IsActive = false
	_, err = svc.Login(ctx, model.LoginRequest{
		Email:    "aufaa@example.com",
		Password: "Rahasia123",
	})
	assertStatusCode(t, err, 401, "INVALID_CREDENTIALS")
}
