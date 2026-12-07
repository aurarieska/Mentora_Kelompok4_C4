//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mentora/helper"
)

func doJSON(t *testing.T, env *testEnv, method, path, body, token string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := env.app.Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp
}

func TestRegister_IgnoresRoleField(t *testing.T) {
	env := setupIntegration(t)

	resp := doJSON(t, env, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Aufaa","email":"aufaa@example.com","password":"Rahasia123","role":"admin"}`, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}

	var role string
	err := env.pool.QueryRow(context.Background(), "SELECT role FROM users WHERE email = $1", "aufaa@example.com").Scan(&role)
	if err != nil {
		t.Fatalf("query user role: %v", err)
	}
	if role != "peserta" {
		t.Fatalf("db role = %q, want peserta", role)
	}
}

func TestRegister_DuplicateEmail(t *testing.T) {
	env := setupIntegration(t)

	body := `{"name":"Aufaa","email":"dup@example.com","password":"Rahasia123"}`
	if resp := doJSON(t, env, http.MethodPost, "/api/v1/auth/register", body, ""); resp.StatusCode != http.StatusCreated {
		t.Fatalf("first register = %d, want 201", resp.StatusCode)
	}

	resp := doJSON(t, env, http.MethodPost, "/api/v1/auth/register", body, "")
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("second register = %d, want 409", resp.StatusCode)
	}
	var out struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Code != "EMAIL_TAKEN" {
		t.Fatalf("code = %q, want EMAIL_TAKEN", out.Code)
	}
}

func TestLogin_WrongPassword_SameTiming(t *testing.T) {
	env := setupIntegration(t)

	if resp := doJSON(t, env, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Aufaa","email":"timing@example.com","password":"Rahasia123"}`, ""); resp.StatusCode != http.StatusCreated {
		t.Fatalf("register = %d, want 201", resp.StatusCode)
	}

	startWrong := time.Now()
	resp1 := doJSON(t, env, http.MethodPost, "/api/v1/auth/login",
		`{"email":"timing@example.com","password":"Salah1234"}`, "")
	wrongDur := time.Since(startWrong)
	if resp1.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d, want 401", resp1.StatusCode)
	}

	startMissing := time.Now()
	resp2 := doJSON(t, env, http.MethodPost, "/api/v1/auth/login",
		`{"email":"nobody@example.com","password":"Salah1234"}`, "")
	missingDur := time.Since(startMissing)
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing email = %d, want 401", resp2.StatusCode)
	}

	// Dummy bcrypt cost-12 comparison ensures missing email does not return instantaneously.
	if missingDur < wrongDur/4 {
		t.Fatalf("timing gap too large: missing=%v wrong=%v", missingDur, wrongDur)
	}
}

func TestLogin_RateLimit(t *testing.T) {
	env := setupIntegration(t)

	for i := 1; i <= 5; i++ {
		resp := doJSON(t, env, http.MethodPost, "/api/v1/auth/login",
			`{"email":"rate@example.com","password":"Salah1234"}`, "")
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want 401", i, resp.StatusCode)
		}
	}

	resp := doJSON(t, env, http.MethodPost, "/api/v1/auth/login",
		`{"email":"rate@example.com","password":"Salah1234"}`, "")
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("6th attempt = %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header")
	}
}

func TestRefresh_Rotation(t *testing.T) {
	env := setupIntegration(t)

	doJSON(t, env, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Aufaa","email":"rot@example.com","password":"Rahasia123"}`, "")
	loginResp := doJSON(t, env, http.MethodPost, "/api/v1/auth/login",
		`{"email":"rot@example.com","password":"Rahasia123"}`, "")
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login = %d, want 200", loginResp.StatusCode)
	}

	var loginBody struct {
		Data struct {
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	_ = json.NewDecoder(loginResp.Body).Decode(&loginBody)

	refResp := doJSON(t, env, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+loginBody.Data.RefreshToken+`"}`, "")
	if refResp.StatusCode != http.StatusOK {
		t.Fatalf("refresh = %d, want 200", refResp.StatusCode)
	}

	var revoked bool
	err := env.pool.QueryRow(context.Background(),
		"SELECT revoked FROM refresh_tokens WHERE token_hash = $1",
		helper.HashToken(loginBody.Data.RefreshToken),
	).Scan(&revoked)
	if err != nil || !revoked {
		t.Fatalf("expected old token revoked in DB (revoked=%v, err=%v)", revoked, err)
	}

	reuseResp := doJSON(t, env, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+loginBody.Data.RefreshToken+`"}`, "")
	if reuseResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reused refresh = %d, want 401", reuseResp.StatusCode)
	}
}

func TestLogout_RevokesToken(t *testing.T) {
	env := setupIntegration(t)

	doJSON(t, env, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Aufaa","email":"logout@example.com","password":"Rahasia123"}`, "")
	loginResp := doJSON(t, env, http.MethodPost, "/api/v1/auth/login",
		`{"email":"logout@example.com","password":"Rahasia123"}`, "")

	var loginBody struct {
		Data struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	_ = json.NewDecoder(loginResp.Body).Decode(&loginBody)

	outResp := doJSON(t, env, http.MethodPost, "/api/v1/auth/logout",
		`{"refresh_token":"`+loginBody.Data.RefreshToken+`"}`, loginBody.Data.AccessToken)
	if outResp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", outResp.StatusCode)
	}

	refResp := doJSON(t, env, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+loginBody.Data.RefreshToken+`"}`, "")
	if refResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("refresh after logout = %d, want 401", refResp.StatusCode)
	}
}
