//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/app/service"
	"mentora/config"
	_ "mentora/docs"
	"mentora/helper"
	"mentora/route"
)

const fixturePassword = "MentoraFixture!42"
const testIssuer = "mentora-integration"
const api = "/api/v1"

var fixtureHash = sync.OnceValues(func() (string, error) { return helper.HashPassword(fixturePassword) })

type fixture struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	app    *fiber.App
	secret string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg, err := godotenv.Read(filepath.Join("..", "..", ".env.test"))
	if err != nil {
		t.Fatal("load .env.test for isolated integration services")
	}
	if cfg["DB_NAME"] != "mentora_test" || cfg["DB_HOST"] != "mentora-it-postgres" ||
		cfg["DB_USER"] != "mentora_test_runner" || cfg["REDIS_ADDR"] != "mentora-it-redis:6379" ||
		cfg["DB_PASSWORD"] == "" || !utf8.ValidString(cfg["JWT_SECRET"]) || utf8.RuneCountInString(cfg["JWT_SECRET"]) < 32 {
		t.Fatal(".env.test must identify the dedicated Mentora integration containers and a valid test secret")
	}
	connection := url.URL{
		Scheme: "postgres", User: url.UserPassword(cfg["DB_USER"], cfg["DB_PASSWORD"]),
		Host: net.JoinHostPort(cfg["DB_HOST"], "5432"), Path: "/mentora_test",
		RawQuery: "sslmode=disable",
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, connection.String())
	if err != nil {
		t.Fatal("connect to dedicated mentora_test database")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = admin.Close(cleanup)
	})
	var marker string
	if err := admin.QueryRow(ctx, "SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname=current_database()").Scan(&marker); err != nil || marker != "mentora disposable integration" {
		t.Fatal("dedicated test database marker is missing")
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	name := "mentora_test_" + hex.EncodeToString(random)
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+quoted+" TEMPLATE template0"); err != nil {
		t.Fatalf("create isolated fixture database: %v", err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quoted); err != nil {
			t.Errorf("drop owned fixture database: %v", err)
		}
	})
	connection.Path = "/" + name
	poolCfg, err := pgxpool.ParseConfig(connection.String())
	if err != nil {
		t.Fatal("parse fixture database configuration")
	}
	poolCfg.MaxConns = 16
	db, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatal("open fixture database")
	}
	t.Cleanup(db.Close)
	files, err := filepath.Glob(filepath.Join("..", "..", "migrations", "*.sql"))
	if err != nil || len(files) < 10 {
		t.Fatal("cannot locate migrations 001–010")
	}
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(ctx, string(sql), pgx.QueryExecModeSimpleProtocol); err != nil {
			t.Fatalf("apply %s: %v", filepath.Base(file), err)
		}
	}

	redisClient := redis.NewClient(&redis.Options{Addr: cfg["REDIS_ADDR"], MaxRetries: -1, ContextTimeoutEnabled: true})
	t.Cleanup(func() { _ = redisClient.Close() })
	if err := redisClient.Ping(ctx).Err(); err != nil {
		t.Fatal("ping dedicated integration Redis")
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := config.NewApp(log, "http://localhost:5173")
	t.Cleanup(func() {
		if err := app.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	users := repository.NewUserRepository(db)
	mentors := repository.NewMentorRepository(db)
	categories := repository.NewCategoryRepository(db)
	tx := repository.NewTxManager(db)
	secret := cfg["JWT_SECRET"]
	perms, err := repository.NewRoleRepository(db).LoadPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	route.Register(app,
		service.NewAuthService(users, repository.NewTokenRepository(db), service.AuthConfig{JWTSecret: secret, JWTIssuer: testIssuer, AccessTTLMinutes: 15, RefreshTTLDays: 7}),
		service.NewCategoryService(categories), service.NewMentorService(mentors),
		service.NewAdminMentorService(tx, users, categories, mentors),
		service.NewMentorListService(categories, mentors), service.NewMentorMenteesService(mentors, mentors),
		service.NewEnrollmentService(tx, users, categories, mentors, repository.NewEnrollmentRepository(db), repository.NewOutboxRepository(db)),
		service.NewNotificationService(repository.NewNotificationRepository(db)),
		helper.NewPermissionSet(perms), route.NewHealthHandler(db.Ping, log, func(ctx context.Context) error { return redisClient.Ping(ctx).Err() }), secret, testIssuer)
	return &fixture{db: db, redis: redisClient, app: app, secret: secret}
}

type result struct {
	status int
	header http.Header
	body   []byte
	err    error
}

func (f *fixture) send(method, path, token string, payload any, accept string) result {
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return result{err: err}
		}
	}
	req := httptest.NewRequest(method, api+path, bytes.NewReader(body))
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := f.app.Test(req, 15000)
	if err != nil {
		return result{err: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	return result{status: resp.StatusCode, header: resp.Header, body: data, err: err}
}
func (r result) expect(t *testing.T, status int, code string) {
	t.Helper()
	if r.err != nil {
		t.Fatal(r.err)
	}
	if r.status != status {
		var failure model.ErrorResponse
		_ = json.Unmarshal(r.body, &failure)
		t.Fatalf("HTTP status = %d (%s), want %d (%s)", r.status, failure.Code, status, code)
	}
	if code != "" {
		var failure model.ErrorResponse
		if err := json.Unmarshal(r.body, &failure); err != nil || failure.Success || failure.Code != code || failure.RequestID == "" {
			t.Fatalf("invalid error envelope: HTTP %d code=%q want %q (request_id required)", status, failure.Code, code)
		}
	}
}
func dataOf[T any](t *testing.T, r result) T {
	t.Helper()
	var envelope struct {
		Success bool
		Data    T
	}
	if err := json.Unmarshal(r.body, &envelope); err != nil || !envelope.Success {
		t.Fatal("decode successful response")
	}
	return envelope.Data
}
func scalar[T any](t *testing.T, f *fixture, q string, args ...any) T {
	t.Helper()
	var value T
	if err := f.db.QueryRow(t.Context(), q, args...).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}
func execSQL(t *testing.T, f *fixture, q string, args ...any) {
	t.Helper()
	if _, err := f.db.Exec(t.Context(), q, args...); err != nil {
		t.Fatal(err)
	}
}
func (f *fixture) token(t *testing.T, id int, role string) string {
	t.Helper()
	token, err := helper.GenerateAccessToken(id, role, f.secret, testIssuer, 15)
	if err != nil {
		t.Fatal("sign fixture access token")
	}
	return token
}
func (f *fixture) user(t *testing.T, name, role string) (int, string) {
	t.Helper()
	hash, err := fixtureHash()
	if err != nil {
		t.Fatal(err)
	}
	email := strings.ToLower(strings.ReplaceAll(name, " ", "-")) + "@fixture.test"
	id := scalar[int](t, f, "INSERT INTO users(name,email,role,password_hash) VALUES($1,$2,$3,$4) RETURNING id", name, email, role, hash)
	return id, email
}
func (f *fixture) category(t *testing.T, name string) int {
	t.Helper()
	return scalar[int](t, f, "INSERT INTO categories(name) VALUES($1) RETURNING id", name)
}
func (f *fixture) mentor(t *testing.T, name string, category, quota int) (int, string) {
	t.Helper()
	id, _ := f.user(t, name, "mentor")
	mentorID := scalar[int](t, f, "INSERT INTO mentors(user_id,category_id,quota) VALUES($1,$2,$3) RETURNING id", id, category, quota)
	return mentorID, f.token(t, id, "mentor")
}
func (f *fixture) seedEnrollment(t *testing.T, participant, category, mentor int) {
	t.Helper()
	execSQL(t, f, "INSERT INTO enrollments(participant_id,category_id,mentor_id,requested_mentor_id) VALUES($1,$2,$3,$3)", participant, category, mentor)
	execSQL(t, f, "UPDATE mentors SET enrolled_count=enrolled_count+1 WHERE id=$1", mentor)
}
