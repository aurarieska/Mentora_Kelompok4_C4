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

type stubCatFinder struct{}

func (stubCatFinder) FindByID(_ context.Context, id int) (*model.Category, error) {
	if id != 1 {
		return nil, repository.ErrNotFound
	}
	return &model.Category{ID: 1, Name: "UI/UX"}, nil
}

type stubMentorStore struct{}

func (stubMentorStore) ListActiveByCategory(_ context.Context, _ int, _ *time.Time, _ *int, _ int) ([]model.Mentor, error) {
	return []model.Mentor{
		{ID: 1, UserID: 10, Name: "Rina", CategoryID: 1, Bio: "UI", Quota: 10, EnrolledCount: 2, IsActive: true, CreatedAt: time.Now()},
	}, nil
}

func (stubMentorStore) FindByID(_ context.Context, id int) (model.Mentor, error) {
	if id != 1 {
		return model.Mentor{}, repository.ErrNotFound
	}
	return model.Mentor{ID: 1, UserID: 10, Name: "Rina", CategoryID: 1, IsActive: true}, nil
}

func (stubMentorStore) ListMenteesByMentor(_ context.Context, _ int) ([]model.MenteeItem, error) {
	return []model.MenteeItem{
		{EnrollmentID: 1, ParticipantID: 50, Name: "Aufaa", Email: "aufaa@example.com", CategoryID: 1},
	}, nil
}

func TestNewHealthHandler(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	tests := []struct {
		name       string
		db         Pinger
		wantStatus int
		wantSubstr string
	}{
		{name: "db up", db: func(context.Context) error { return nil }, wantStatus: 200, wantSubstr: `"db":"ok"`},
		{name: "db down", db: func(context.Context) error { return context.DeadlineExceeded }, wantStatus: 503, wantSubstr: `"DB_DOWN"`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/health", NewHealthHandler(tc.db, logger))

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

func TestAuthHTTPPipeline(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	users := newMemUsers()
	tokens := newMemTokens()
	secret := "test-jwt-secret-key-at-least-32-chars"
	issuer := "mentora"

	authSvc := service.NewAuthService(users, tokens, service.AuthConfig{
		JWTSecret:        secret,
		JWTIssuer:        issuer,
		AccessTTLMinutes: 15,
		RefreshTTLDays:   7,
	})

	app := config.NewApp(logger, "*")
	ok := func(context.Context) error { return nil }
	Register(app, authSvc, nil, nil, nil, nil, nil, nil, nil, nil, NewHealthHandler(ok, logger), secret, issuer)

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

	// Register dengan field role asing -> tetap peserta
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

	// Email ganda -> 409 EMAIL_TAKEN + request_id, dan log mencatat status 409
	logs.Reset()
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/register",
		`{"name":"Aufaa","email":"aufaa@example.com","password":"Rahasia123"}`, "")
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"EMAIL_TAKEN"`) || !strings.Contains(string(raw), `"request_id"`) {
		t.Fatalf("dup register = %d (%s)", resp.StatusCode, raw)
	}
	if !strings.Contains(logs.String(), `"status":409`) {
		t.Fatalf("request log should record status 409, got %s", logs.String())
	}

	// Validasi gagal -> 422 + fields
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/register",
		`{"name":"ab","email":"bad","password":"weak"}`, "")
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(raw), `"VALIDATION_FAILED"`) || !strings.Contains(string(raw), `"fields"`) {
		t.Fatalf("validation = %d (%s)", resp.StatusCode, raw)
	}

	// Password lebih dari 72 byte -> 422, bukan 500
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/register",
		`{"name":"Panjang","email":"panjang@example.com","password":"Aa1`+strings.Repeat("x", 80)+`"}`, "")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("long password = %d, want 422 (%s)", resp.StatusCode, raw)
	}

	// JSON rusak -> 400 INVALID_JSON
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/register", `{"name":`, "")
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), `"INVALID_JSON"`) {
		t.Fatalf("invalid json = %d (%s)", resp.StatusCode, raw)
	}

	// Login valid -> 200 + token
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/login",
		`{"email":"aufaa@example.com","password":"Rahasia123"}`, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login = %d (%s)", resp.StatusCode, raw)
	}
	var loginOut struct {
		Data model.AuthTokens `json:"data"`
	}
	if err := json.Unmarshal(raw, &loginOut); err != nil {
		t.Fatal(err)
	}

	// GET /auth/me: valid -> 200; tanpa header -> 401; kedaluwarsa -> TOKEN_EXPIRED
	resp, _ = doReq(http.MethodGet, "/api/v1/auth/me", "", loginOut.Data.AccessToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me valid = %d, want 200", resp.StatusCode)
	}
	resp, _ = doReq(http.MethodGet, "/api/v1/auth/me", "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me no auth = %d, want 401", resp.StatusCode)
	}

	expTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, helper.Claims{
		UserID: 1,
		Role:   "peserta",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "1",
			Issuer:    issuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Minute)),
		},
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	resp, raw = doReq(http.MethodGet, "/api/v1/auth/me", "", expTok)
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "TOKEN_EXPIRED") || !strings.Contains(string(raw), `"TOKEN_EXPIRED"`) {
		t.Fatalf("expired me = %d hdr=%q body=%s", resp.StatusCode, resp.Header.Get("WWW-Authenticate"), raw)
	}

	// Rotasi refresh token dan pencabutan lewat logout
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+loginOut.Data.RefreshToken+`"}`, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh = %d (%s)", resp.StatusCode, raw)
	}
	var rotOut struct {
		Data model.AuthTokens `json:"data"`
	}
	if err := json.Unmarshal(raw, &rotOut); err != nil {
		t.Fatal(err)
	}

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

	// Sudah 1 login di atas; 4 lagi masih 401, yang ke-6 -> 429 + Retry-After
	for i := 2; i <= 5; i++ {
		resp, _ = doReq(http.MethodPost, "/api/v1/auth/login",
			`{"email":"missing@example.com","password":"Salah1234"}`, "")
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("login attempt %d = %d, want 401", i, resp.StatusCode)
		}
	}
	resp, raw = doReq(http.MethodPost, "/api/v1/auth/login",
		`{"email":"missing@example.com","password":"Salah1234"}`, "")
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" || !strings.Contains(string(raw), `"TOO_MANY_REQUESTS"`) {
		t.Fatalf("6th login = %d retry=%q body=%s", resp.StatusCode, resp.Header.Get("Retry-After"), raw)
	}
}

func TestPush6HTTPPipeline(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	secret := "test-jwt-secret-key-at-least-32-chars"
	issuer := "mentora"

	authSvc := service.NewAuthService(newMemUsers(), newMemTokens(), service.AuthConfig{
		JWTSecret: secret,
		JWTIssuer: issuer,
	})
	store := stubMentorStore{}
	listSvc := service.NewMentorListService(stubCatFinder{}, store)
	menteesSvc := service.NewMentorMenteesService(store, store)

	perms := helper.NewPermissionSet(map[string]map[string]bool{
		"peserta": {"mentor:read": true},
		"mentor":  {"enrollment:read-mentees": true},
	})

	app := config.NewApp(logger, "http://localhost:5173")
	ok := func(context.Context) error { return nil }
	Register(app, authSvc, nil, nil, nil, listSvc, menteesSvc, nil, nil, perms, NewHealthHandler(ok, logger), secret, issuer)

	pesertaTok, _ := helper.GenerateAccessToken(50, "peserta", secret, issuer, 15)
	mentorOwnerTok, _ := helper.GenerateAccessToken(10, "mentor", secret, issuer, 15)
	mentorOtherTok, _ := helper.GenerateAccessToken(99, "mentor", secret, issuer, 15)

	// 1. Peserta GET /categories/1/mentors -> 200 JSON
	req := httptest.NewRequest(http.MethodGet, "/api/v1/categories/1/mentors", nil)
	req.Header.Set("Authorization", "Bearer "+pesertaTok)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	// 2. Mentor pemilik GET /mentors/1/mentees -> 200
	reqMentees := httptest.NewRequest(http.MethodGet, "/api/v1/mentors/1/mentees", nil)
	reqMentees.Header.Set("Authorization", "Bearer "+mentorOwnerTok)
	respMentees, err := app.Test(reqMentees)
	if err != nil {
		t.Fatal(err)
	}
	if respMentees.StatusCode != http.StatusOK {
		t.Fatalf("owner mentees status = %d, want 200", respMentees.StatusCode)
	}

	// 3. Mentor bukan pemilik GET /mentors/1/mentees -> 403 NOT_OWNER
	reqOther := httptest.NewRequest(http.MethodGet, "/api/v1/mentors/1/mentees", nil)
	reqOther.Header.Set("Authorization", "Bearer "+mentorOtherTok)
	respOther, err := app.Test(reqOther)
	if err != nil {
		t.Fatal(err)
	}
	if respOther.StatusCode != http.StatusForbidden {
		t.Fatalf("other mentor status = %d, want 403", respOther.StatusCode)
	}
}
