package route

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	_ "mentora/docs"
)

func TestHealthChecksPostgresAndRedis(t *testing.T) {
	for _, tc := range []struct {
		name              string
		dbDown, redisDown bool
		status            int
		code              string
	}{
		{"healthy", false, false, 200, ""},
		{"redis down", false, true, 503, "REDIS_DOWN"},
		{"db down", true, false, 503, "DB_DOWN"},
		{"both down", true, true, 503, "DB_DOWN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ping := func(down bool) Pinger {
				return func(context.Context) error {
					if down {
						return errors.New("unavailable")
					}
					return nil
				}
			}
			app := fiber.New()
			app.Get("/api/v1/health", NewHealthHandler(ping(tc.dbDown), slog.New(slog.NewTextHandler(io.Discard, nil)), ping(tc.redisDown)))
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var body struct {
				Code string            `json:"code"`
				Data map[string]string `json:"data"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tc.status || body.Code != tc.code {
				t.Fatalf("status=%d code=%q, want %d %q", resp.StatusCode, body.Code, tc.status, tc.code)
			}
			if tc.status == 200 && (body.Data["db"] != "ok" || body.Data["redis"] != "ok") {
				t.Fatalf("unexpected dependency status: %v", body.Data)
			}
		})
	}
}

func TestSwaggerEnabledAndDisabled(t *testing.T) {
	for _, tc := range []struct {
		key    string
		status int
	}{{"false", 404}, {"true", 200}} {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv("SWAGGER_ENABLED", tc.key)
			app := fiber.New()
			Register(app, nil, nil, nil, nil, nil, nil, nil, nil, nil, func(c *fiber.Ctx) error { return c.SendStatus(200) }, "", "")
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.status {
				t.Fatalf("status=%d, want %d", resp.StatusCode, tc.status)
			}
		})
	}
}
