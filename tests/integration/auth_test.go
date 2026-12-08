//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"mentora/app/model"
	"mentora/helper"
)

func authBody(email, password string) map[string]string {
	return map[string]string{"email": email, "password": password}
}
func (f *fixture) login(t *testing.T, email string) model.AuthTokens {
	t.Helper()
	r := f.send(http.MethodPost, "/auth/login", "", authBody(email, fixturePassword), "")
	r.expect(t, 200, "")
	return dataOf[model.AuthTokens](t, r)
}
func TestRegister_IgnoresRoleField(t *testing.T) {
	f := newFixture(t)
	email := "register@fixture.test"
	body := map[string]string{"name": "Test Participant", "email": email, "password": fixturePassword, "role": "admin"}
	r := f.send("POST", "/auth/register", "", body, "")
	r.expect(t, 201, "")
	if role := scalar[string](t, f, "SELECT role FROM users WHERE email=$1", email); role != "peserta" {
		t.Fatalf("stored role = %q", role)
	}
	hash := scalar[string](t, f, "SELECT password_hash FROM users WHERE email=$1", email)
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil || cost != 12 {
		t.Fatalf("password hash cost = %d, want 12", cost)
	}
}
func TestRegister_DuplicateEmail(t *testing.T) {
	f := newFixture(t)
	email := "duplicate@fixture.test"
	body := map[string]string{"name": "Duplicate User", "email": email, "password": fixturePassword}
	f.send("POST", "/auth/register", "", body, "").expect(t, 201, "")
	body["email"] = strings.ToUpper(email)
	f.send("POST", "/auth/register", "", body, "").expect(t, 409, "EMAIL_TAKEN")
	if n := scalar[int](t, f, "SELECT count(*) FROM users WHERE lower(email)=$1", email); n != 1 {
		t.Fatalf("matching users = %d", n)
	}
}
func TestLogin_WrongPassword_SameTiming(t *testing.T) {
	f := newFixture(t)
	_, email := f.user(t, "Known User", "peserta")
	measure := func(address string) time.Duration {
		start := time.Now()
		f.send("POST", "/auth/login", "", authBody(address, "WrongPassword!42"), "").expect(t, 401, "INVALID_CREDENTIALS")
		return time.Since(start)
	}
	// Alternate the two paths and compare the faster sample from each to reduce
	// scheduler noise. The minimum ratio detects a missing bcrypt comparison.
	known1, unknown1 := measure(email), measure("missing@fixture.test")
	unknown2, known2 := measure("missing@fixture.test"), measure(email)
	known, unknown := min(known1, known2), min(unknown1, unknown2)
	if known > 3*unknown || unknown > 3*known {
		t.Fatalf("wrong password took %s, missing account took %s", known, unknown)
	}
}
func TestLogin_RateLimit(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 5; i++ {
		f.send("POST", "/auth/login", "", authBody("missing@fixture.test", "WrongPassword!42"), "").expect(t, 401, "INVALID_CREDENTIALS")
	}
	r := f.send("POST", "/auth/login", "", authBody("missing@fixture.test", "WrongPassword!42"), "")
	r.expect(t, 429, "TOO_MANY_REQUESTS")
	if r.header.Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
}
func TestRefresh_Rotation(t *testing.T) {
	f := newFixture(t)
	id, email := f.user(t, "Refresh User", "peserta")
	first := f.login(t, email)
	claims, err := helper.ParseAccessToken(first.AccessToken, f.secret, testIssuer)
	if err != nil || claims.UserID != id || claims.ExpiresAt.Time.Sub(claims.IssuedAt.Time) != 15*time.Minute {
		t.Fatal("wrong access token subject or TTL")
	}
	old := model.RefreshRequest{RefreshToken: first.RefreshToken}
	f.checkRefresh(t, id, first.RefreshToken, false)
	r := f.send("POST", "/auth/refresh", "", old, "")
	r.expect(t, 200, "")
	second := dataOf[model.AuthTokens](t, r)
	if second.RefreshToken == first.RefreshToken || second.RefreshToken == "" {
		t.Fatal("refresh token did not rotate")
	}
	f.checkRefresh(t, id, first.RefreshToken, true)
	f.checkRefresh(t, id, second.RefreshToken, false)
	f.send("POST", "/auth/refresh", "", old, "").expect(t, 401, "INVALID_REFRESH_TOKEN")
	f.send("POST", "/auth/refresh", "", model.RefreshRequest{RefreshToken: second.RefreshToken}, "").expect(t, 200, "")
}
func TestLogout_RevokesToken(t *testing.T) {
	f := newFixture(t)
	id, email := f.user(t, "Logout User", "peserta")
	tokens := f.login(t, email)
	f.send("POST", "/auth/logout", tokens.AccessToken, model.LogoutRequest{RefreshToken: tokens.RefreshToken}, "").expect(t, 204, "")
	f.checkRefresh(t, id, tokens.RefreshToken, true)
	f.send("POST", "/auth/refresh", "", model.RefreshRequest{RefreshToken: tokens.RefreshToken}, "").expect(t, 401, "INVALID_REFRESH_TOKEN")
}
func (f *fixture) checkRefresh(t *testing.T, id int, token string, revoked bool) {
	t.Helper()
	valid := scalar[bool](t, f, "SELECT revoked=$3 AND expires_at BETWEEN now()+interval '6 days 23 hours' AND now()+interval '7 days 1 minute' FROM refresh_tokens WHERE user_id=$1 AND token_hash=$2", id, helper.HashToken(token), revoked)
	if !valid {
		t.Fatalf("wrong persisted refresh status (want revoked=%t) or TTL", revoked)
	}
}
