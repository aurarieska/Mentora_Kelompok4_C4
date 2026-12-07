package route

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/app/service"
	"mentora/config"
	"mentora/helper"
	"mentora/middleware"
)

type memUsers struct {
	mu     sync.Mutex
	nextID int
	byID   map[int]*model.User
	byMail map[string]*model.User
}

func newMemUsers() *memUsers {
	return &memUsers{nextID: 1, byID: map[int]*model.User{}, byMail: map[string]*model.User{}}
}

func (m *memUsers) Create(_ context.Context, name, email, role, passwordHash string) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byMail[email]; ok {
		return nil, repository.ErrDuplicate
	}
	u := &model.User{ID: m.nextID, Name: name, Email: email, Role: role, PasswordHash: passwordHash, IsActive: true}
	m.nextID++
	m.byID[u.ID] = u
	m.byMail[email] = u
	return u, nil
}

func (m *memUsers) FindByEmail(_ context.Context, email string) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byMail[email]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return u, nil
}

func (m *memUsers) FindByID(_ context.Context, id int) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byID[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return u, nil
}

type memTokens struct {
	mu     sync.Mutex
	byHash map[string]*model.RefreshToken
}

func newMemTokens() *memTokens {
	return &memTokens{byHash: map[string]*model.RefreshToken{}}
}

func (m *memTokens) Create(_ context.Context, userID int, tokenHash string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byHash[tokenHash] = &model.RefreshToken{UserID: userID, TokenHash: tokenHash, ExpiresAt: expiresAt}
	return nil
}

func (m *memTokens) RevokeIfActive(_ context.Context, tokenHash string) (*model.RefreshToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rt, ok := m.byHash[tokenHash]
	if !ok || rt.Revoked || !rt.ExpiresAt.After(time.Now()) {
		return nil, repository.ErrNotFound
	}
	rt.Revoked = true
	return rt, nil
}

func (m *memTokens) RevokeByHashAndUser(_ context.Context, tokenHash string, userID int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rt, ok := m.byHash[tokenHash]
	if !ok || rt.UserID != userID || rt.Revoked {
		return repository.ErrNotFound
	}
	rt.Revoked = true
	return nil
}

type memMentors struct {
	mu      sync.Mutex
	mentors map[int]*model.Mentor
}

func (m *memMentors) FindByID(_ context.Context, id int) (*model.Mentor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.mentors[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (m *memMentors) UpdateQuota(_ context.Context, mentorID, newQuota, expectedVersion int) (*model.Mentor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.mentors[mentorID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	if row.Version != expectedVersion {
		return nil, repository.ErrVersionConflict
	}
	if newQuota < row.EnrolledCount {
		return nil, repository.ErrQuotaBelowCurrent
	}
	row.Quota = newQuota
	row.Version++
	cp := *row
	return &cp, nil
}

func TestNewHealthHandler(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ok := func(context.Context) error { return nil }
	fail := func(context.Context) error { return context.DeadlineExceeded }

	tests := []struct {
		name       string
		db         Pinger
		redis      Pinger
		wantStatus int
		wantSubstr string
	}{
		{name: "all healthy", db: ok, redis: ok, wantStatus: 200, wantSubstr: `"redis":"ok"`},
		{name: "db down", db: fail, redis: ok, wantStatus: 503, wantSubstr: `"DB_DOWN"`},
		{name: "redis down", db: ok, redis: fail, wantStatus: 503, wantSubstr: `"REDIS_DOWN"`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/health", NewHealthHandler(tc.db, tc.redis, logger))

			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil))
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", resp.StatusCode, tc.wantStatus, body)
			}
			if !strings.Contains(string(body), tc.wantSubstr) {
				t.Fatalf("body = %s, want %s", body, tc.wantSubstr)
			}
		})
	}
}

func TestSwaggerToggle(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ok := func(context.Context) error { return nil }
	authSvc := service.NewAuthService(nil, nil, service.AuthConfig{})

	appDisabled := fiber.New()
	Register(appDisabled, authSvc, nil, nil, NewHealthHandler(ok, ok, logger), "secret", "mentora", false)
	resp, err := appDisabled.Test(httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("disabled swagger status = %d, want 404", resp.StatusCode)
	}

	appEnabled := fiber.New()
	Register(appEnabled, authSvc, nil, nil, NewHealthHandler(ok, ok, logger), "secret", "mentora", true)
	resp2, err := appEnabled.Test(httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("enabled swagger status = %d, want 200", resp2.StatusCode)
	}
}

func TestAuthAndQuotaHTTPPipeline(t *testing.T) {
	if err := helper.RegisterIntRange("quota", 1, service.MaxQuota); err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	users := newMemUsers()
	tokens := newMemTokens()
	mentors := &memMentors{
		mentors: map[int]*model.Mentor{
			1: {ID: 1, UserID: 99, Quota: 10, EnrolledCount: 6, Version: 1, IsActive: true},
		},
	}
	secret := "test-jwt-secret-key-at-least-32-chars"
	issuer := "mentora"

	authSvc := service.NewAuthService(users, tokens, service.AuthConfig{
		JWTSecret:        secret,
		JWTIssuer:        issuer,
		AccessTTLMinutes: 15,
		RefreshTTLDays:   7,
	})
	mentorSvc := service.NewMentorService(mentors)
	perms := helper.NewPermissionSet(map[string]map[string]bool{
		"mentor":  {"quota:update-own": true},
		"peserta": {"mentor:read": true},
	})

	app := config.NewApp(logger, "*")
	ok := func(context.Context) error { return nil }
	Register(app, authSvc, mentorSvc, middleware.RequirePermission(perms, "quota:update-own"), NewHealthHandler(ok, ok, logger), secret, issuer, false)

	doReq := func(method, path, body, bearer string) (*http.Response, []byte) {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:5173")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}

	// Register ignoring foreign role field -> role stays peserta
	resp, raw := doReq(http.MethodPost, "/api/v1/auth/register",
		`{"name":"Aufaa","email":"aufaa@example.com","password":"Rahasia123","role":"admin"}`, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register = %d (%s)", resp.StatusCode, raw)
	}
	if users.byMail["aufaa@example.com"].Role != "peserta" {
		t.Fatalf("role = %q, want peserta", users.byMail["aufaa@example.com"].Role)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got == "*" {
		t.Fatal("CORS must not allow wildcard *")
	}

	// Duplicate email -> 409 EMAIL_TAKEN with request_id
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/register",
		`{"name":"Aufaa","email":"aufaa@example.com","password":"Rahasia123"}`, "")
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"EMAIL_TAKEN"`) || !strings.Contains(string(raw), `"request_id"`) {
		t.Fatalf("dup register = %d (%s)", resp.StatusCode, raw)
	}

	// Validation failure -> 422 VALIDATION_FAILED with fields
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/register",
		`{"name":"ab","email":"bad","password":"weak"}`, "")
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(raw), `"VALIDATION_FAILED"`) || !strings.Contains(string(raw), `"fields"`) {
		t.Fatalf("validation = %d (%s)", resp.StatusCode, raw)
	}

	// Login valid -> 200 + tokens
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/login",
		`{"email":"aufaa@example.com","password":"Rahasia123"}`, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login = %d (%s)", resp.StatusCode, raw)
	}
	var loginOut struct {
		Data model.AuthTokens `json:"data"`
	}
	_ = json.Unmarshal(raw, &loginOut)

	// GET /auth/me valid -> 200; missing header -> 401; expired -> 401 TOKEN_EXPIRED
	resp, _ = doReq(http.MethodGet, "/api/v1/auth/me", "", loginOut.Data.AccessToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me valid = %d, want 200", resp.StatusCode)
	}
	resp, _ = doReq(http.MethodGet, "/api/v1/auth/me", "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me no auth = %d, want 401", resp.StatusCode)
	}

	expTok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, helper.Claims{
		UserID: 1,
		Role:   "peserta",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "1",
			Issuer:    issuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Minute)),
		},
	}).SignedString([]byte(secret))
	resp, raw = doReq(http.MethodGet, "/api/v1/auth/me", "", expTok)
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "TOKEN_EXPIRED") || !strings.Contains(string(raw), `"TOKEN_EXPIRED"`) {
		t.Fatalf("expired me = %d hdr=%q body=%s", resp.StatusCode, resp.Header.Get("WWW-Authenticate"), raw)
	}

	// Quota HTTP contract checks (RBAC + validation + owner + optimistic lock)
	mentorTok, _ := helper.GenerateAccessToken(99, "mentor", secret, issuer, 15)
	otherMentorTok, _ := helper.GenerateAccessToken(100, "mentor", secret, issuer, 15)

	resp, raw = doReq(http.MethodPatch, "/api/v1/mentors/1/quota", `{"quota":8,"version":1}`, loginOut.Data.AccessToken)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), `"FORBIDDEN"`) {
		t.Fatalf("peserta quota = %d (%s)", resp.StatusCode, raw)
	}
	resp, raw = doReq(http.MethodPatch, "/api/v1/mentors/1/quota", `{"quota":8,"version":1}`, otherMentorTok)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), `"NOT_OWNER"`) {
		t.Fatalf("other mentor quota = %d (%s)", resp.StatusCode, raw)
	}
	resp, raw = doReq(http.MethodPatch, "/api/v1/mentors/1/quota", `{"quota":5.5,"version":1}`, mentorTok)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), `"INVALID_JSON"`) {
		t.Fatalf("float quota = %d (%s)", resp.StatusCode, raw)
	}
	resp, raw = doReq(http.MethodPatch, "/api/v1/mentors/1/quota", `{"quota":11,"version":1}`, mentorTok)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(raw), `"VALIDATION_FAILED"`) {
		t.Fatalf("above max quota = %d (%s)", resp.StatusCode, raw)
	}
	resp, raw = doReq(http.MethodPatch, "/api/v1/mentors/1/quota", `{"quota":4,"version":1}`, mentorTok)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"QUOTA_BELOW_CURRENT"`) {
		t.Fatalf("below enrolled = %d (%s)", resp.StatusCode, raw)
	}
	resp, raw = doReq(http.MethodPatch, "/api/v1/mentors/1/quota", `{"quota":7,"version":1}`, mentorTok)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"version":2`) {
		t.Fatalf("valid quota = %d (%s)", resp.StatusCode, raw)
	}
	resp, raw = doReq(http.MethodPatch, "/api/v1/mentors/1/quota", `{"quota":8,"version":1}`, mentorTok)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"VERSION_CONFLICT"`) {
		t.Fatalf("stale version = %d (%s)", resp.StatusCode, raw)
	}

	// Refresh rotation & logout revocation
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+loginOut.Data.RefreshToken+`"}`, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh = %d (%s)", resp.StatusCode, raw)
	}
	var rotOut struct {
		Data model.AuthTokens `json:"data"`
	}
	_ = json.Unmarshal(raw, &rotOut)

	resp, _ = doReq(http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+loginOut.Data.RefreshToken+`"}`, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old refresh reuse = %d, want 401", resp.StatusCode)
	}

	resp, _ = doReq(http.MethodPost, "/api/v1/auth/logout",
		`{"refresh_token":"`+rotOut.Data.RefreshToken+`"}`, rotOut.Data.AccessToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", resp.StatusCode)
	}

	resp, _ = doReq(http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+rotOut.Data.RefreshToken+`"}`, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("refresh after logout = %d, want 401", resp.StatusCode)
	}

	// Rate limit 6th failed login -> 429 + Retry-After
	for i := 1; i <= 4; i++ {
		resp, _ = doReq(http.MethodPost, "/api/v1/auth/login",
			`{"email":"missing@example.com","password":"Salah1234"}`, "")
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("login attempt %d = %d, want 401", i+1, resp.StatusCode)
		}
	}
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/login",
		`{"email":"missing@example.com","password":"Salah1234"}`, "")
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" || !strings.Contains(string(raw), `"TOO_MANY_REQUESTS"`) {
		t.Fatalf("6th login = %d retry=%q body=%s", resp.StatusCode, resp.Header.Get("Retry-After"), raw)
	}
}
