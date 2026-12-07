//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/redis/go-redis/v9"

	"mentora/config"
	"mentora/route"
)

func TestHealth_AllHealthy(t *testing.T) {
	env := setupIntegration(t)

	if err := env.rdb.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("connect redis: %v", err)
	}

	resp := doJSON(t, env, http.MethodGet, "/api/v1/health", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var out struct {
		Success bool              `json:"success"`
		Data    map[string]string `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if !out.Success || out.Data["db"] != "ok" || out.Data["redis"] != "ok" {
		t.Fatalf("unexpected body: %+v", out)
	}
}

func TestHealth_DBDown(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	app := config.NewApp(logger, "http://localhost:5173")
	app.Get("/api/v1/health", route.NewHealthHandler(
		func(context.Context) error { return context.DeadlineExceeded },
		func(context.Context) error { return nil },
		logger,
	))

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/health", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
	var out struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Code != "DB_DOWN" {
		t.Fatalf("code = %q, want DB_DOWN", out.Code)
	}
}

func TestHealth_RedisDown(t *testing.T) {
	env := setupIntegration(t)

	deadRedis := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6399"})
	defer deadRedis.Close()

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	app := config.NewApp(logger, "http://localhost:5173")
	app.Get("/api/v1/health", route.NewHealthHandler(
		func(ctx context.Context) error { return env.pool.Ping(ctx) },
		func(ctx context.Context) error { return deadRedis.Ping(ctx).Err() },
		logger,
	))

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/health", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
	var out struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Code != "REDIS_DOWN" {
		t.Fatalf("code = %q, want REDIS_DOWN", out.Code)
	}
}
