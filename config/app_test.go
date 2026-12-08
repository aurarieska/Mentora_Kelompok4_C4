package config

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
)

func TestCORSRejectsWildcardOrigins(t *testing.T) {
	app := NewApp(slog.New(slog.NewTextHandler(io.Discard, nil)), "https://*.example.test,https://allowed.example.test")
	for _, tc := range []struct{ origin, expected string }{
		{"https://other.example.test", ""},
		{"https://allowed.example.test", "https://allowed.example.test"},
	} {
		request := httptest.NewRequest("OPTIONS", "/api/v1/health", nil)
		request.Header.Set("Origin", tc.origin)
		request.Header.Set("Access-Control-Request-Method", "GET")
		resp, err := app.Test(request)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != tc.expected {
			t.Fatalf("origin %s: got %q, want %q", tc.origin, got, tc.expected)
		}
	}
}
