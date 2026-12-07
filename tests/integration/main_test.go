//go:build integration

package integration

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"mentora/app/repository"
	"mentora/app/service"
	"mentora/config"
	"mentora/database"
	"mentora/helper"
	"mentora/middleware"
	"mentora/route"
)

type testEnv struct {
	pool *pgxpool.Pool
	rdb  *redis.Client
	app  *fiber.App
	cfg  service.AuthConfig
}

func setupIntegration(t *testing.T) *testEnv {
	t.Helper()

	root := filepath.Join("..", "..")
	if err := config.LoadEnv(filepath.Join(root, ".env.test")); err != nil {
		t.Fatalf("load .env.test: %v", err)
	}

	dbName := config.GetEnv("DB_NAME", "")
	if dbName != "mentora_test" {
		t.Fatalf("refusing to run integration tests on DB_NAME=%q, want mentora_test", dbName)
	}

	if err := helper.RegisterIntRange("quota", 1, service.MaxQuota); err != nil {
		t.Fatalf("register quota validator: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx)
	if err != nil {
		t.Fatalf("connect mentora_test postgres: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	rdb := redis.NewClient(&redis.Options{
		Addr:     config.GetEnv("REDIS_ADDR", "localhost:6379"),
		Password: config.GetEnv("REDIS_PASSWORD", ""),
		DB:       config.GetEnvInt("REDIS_DB", 1),
	})
	t.Cleanup(func() { _ = rdb.Close() })

	if err := ensureTestSchema(ctx, pool, root); err != nil {
		t.Fatalf("ensure test schema: %v", err)
	}

	cleanTestTables(t, pool)
	t.Cleanup(func() { cleanTestTables(t, pool) })

	roleRepo := repository.NewRoleRepository(pool)
	permMap, err := roleRepo.LoadPermissions(ctx)
	if err != nil {
		t.Fatalf("load permissions: %v", err)
	}
	perms := helper.NewPermissionSet(permMap)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	authCfg := service.AuthConfig{
		JWTSecret:        config.GetEnv("JWT_SECRET", "test-jwt-secret-key-at-least-32-chars"),
		JWTIssuer:        config.GetEnv("JWT_ISSUER", "mentora"),
		AccessTTLMinutes: config.GetEnvInt("JWT_ACCESS_TTL_MINUTES", 15),
		RefreshTTLDays:   config.GetEnvInt("JWT_REFRESH_TTL_DAYS", 7),
	}

	userRepo := repository.NewUserRepository(pool)
	tokenRepo := repository.NewTokenRepository(pool)
	mentorRepo := repository.NewMentorRepository(pool)

	authSvc := service.NewAuthService(userRepo, tokenRepo, authCfg)
	mentorSvc := service.NewMentorService(mentorRepo)

	app := config.NewApp(logger, config.GetEnv("ALLOWED_ORIGINS", "http://localhost:5173"))
	health := route.NewHealthHandler(
		func(c context.Context) error { return pool.Ping(c) },
		func(c context.Context) error { return rdb.Ping(c).Err() },
		logger,
	)
	route.Register(
		app,
		authSvc,
		mentorSvc,
		middleware.RequirePermission(perms, "quota:update-own"),
		health,
		authCfg.JWTSecret,
		authCfg.JWTIssuer,
		false,
	)

	return &testEnv{pool: pool, rdb: rdb, app: app, cfg: authCfg}
}

func ensureTestSchema(ctx context.Context, pool *pgxpool.Pool, root string) error {
	steps := []struct {
		table string
		file  string
	}{
		{table: "public.users", file: "001_create_users.sql"},
		{table: "public.refresh_tokens", file: "002_auth.sql"},
		{table: "public.roles", file: "003_rbac.sql"},
		{table: "public.mentors", file: "004_categories_mentors.sql"},
	}

	for _, s := range steps {
		var reg *string
		if err := pool.QueryRow(ctx, "SELECT to_regclass($1)", s.table).Scan(&reg); err != nil {
			return err
		}
		if reg != nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, "migrations", s.file))
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, strings.TrimSpace(string(raw))); err != nil {
			return err
		}
	}
	return nil
}

func cleanTestTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := pool.Exec(ctx, "TRUNCATE TABLE refresh_tokens, mentors, categories, users RESTART IDENTITY CASCADE")
	if err != nil {
		t.Fatalf("truncate test tables: %v", err)
	}
}
