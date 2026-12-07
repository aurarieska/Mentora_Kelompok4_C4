//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"mentora/helper"
)

func seedMentorFixture(t *testing.T, env *testEnv, email string, quota, enrolled, version int) (mentorID, userID int) {
	t.Helper()
	ctx := context.Background()

	var catID int
	err := env.pool.QueryRow(ctx,
		"INSERT INTO categories (name, description) VALUES ($1, $2) RETURNING id",
		"UI/UX-"+email, "desc",
	).Scan(&catID)
	if err != nil {
		t.Fatalf("insert category: %v", err)
	}

	hash, err := helper.HashPassword("Rahasia123")
	if err != nil {
		t.Fatal(err)
	}

	err = env.pool.QueryRow(ctx,
		"INSERT INTO users (name, email, role, password_hash) VALUES ($1, $2, 'mentor', $3) RETURNING id",
		"Mentor Test", email, hash,
	).Scan(&userID)
	if err != nil {
		t.Fatalf("insert mentor user: %v", err)
	}

	err = env.pool.QueryRow(ctx,
		"INSERT INTO mentors (user_id, category_id, quota, enrolled_count, version) VALUES ($1, $2, $3, $4, $5) RETURNING id",
		userID, catID, quota, enrolled, version,
	).Scan(&mentorID)
	if err != nil {
		t.Fatalf("insert mentor: %v", err)
	}

	return mentorID, userID
}

func TestUpdateQuota_Valid(t *testing.T) {
	env := setupIntegration(t)
	mentorID, userID := seedMentorFixture(t, env, "q1@mentora.test", 10, 0, 1)
	tok, _ := helper.GenerateAccessToken(userID, "mentor", env.cfg.JWTSecret, env.cfg.JWTIssuer, 15)

	resp := doJSON(t, env, http.MethodPatch, fmt.Sprintf("/api/v1/mentors/%d/quota", mentorID),
		`{"quota":7,"version":1}`, tok)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var out struct {
		Data struct {
			Quota   int `json:"quota"`
			Version int `json:"version"`
		} `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Data.Quota != 7 || out.Data.Version != 2 {
		t.Fatalf("got quota=%d version=%d, want 7/2", out.Data.Quota, out.Data.Version)
	}
}

func TestUpdateQuota_AboveMax(t *testing.T) {
	env := setupIntegration(t)
	mentorID, userID := seedMentorFixture(t, env, "q2@mentora.test", 10, 0, 1)
	tok, _ := helper.GenerateAccessToken(userID, "mentor", env.cfg.JWTSecret, env.cfg.JWTIssuer, 15)

	resp := doJSON(t, env, http.MethodPatch, fmt.Sprintf("/api/v1/mentors/%d/quota", mentorID),
		`{"quota":11,"version":1}`, tok)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", resp.StatusCode)
	}
}

func TestUpdateQuota_BelowEnrolled(t *testing.T) {
	env := setupIntegration(t)
	mentorID, userID := seedMentorFixture(t, env, "q3@mentora.test", 10, 6, 1)
	tok, _ := helper.GenerateAccessToken(userID, "mentor", env.cfg.JWTSecret, env.cfg.JWTIssuer, 15)

	resp := doJSON(t, env, http.MethodPatch, fmt.Sprintf("/api/v1/mentors/%d/quota", mentorID),
		`{"quota":4,"version":1}`, tok)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}
	var out struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Code != "QUOTA_BELOW_CURRENT" {
		t.Fatalf("code = %q, want QUOTA_BELOW_CURRENT", out.Code)
	}
}

func TestUpdateQuota_VersionConflict(t *testing.T) {
	env := setupIntegration(t)
	mentorID, userID := seedMentorFixture(t, env, "q4@mentora.test", 10, 0, 1)
	tok, _ := helper.GenerateAccessToken(userID, "mentor", env.cfg.JWTSecret, env.cfg.JWTIssuer, 15)

	resp1 := doJSON(t, env, http.MethodPatch, fmt.Sprintf("/api/v1/mentors/%d/quota", mentorID),
		`{"quota":7,"version":1}`, tok)
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("first update = %d, want 200", resp1.StatusCode)
	}

	resp2 := doJSON(t, env, http.MethodPatch, fmt.Sprintf("/api/v1/mentors/%d/quota", mentorID),
		`{"quota":8,"version":1}`, tok)
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("stale version = %d, want 409", resp2.StatusCode)
	}
	var out struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp2.Body).Decode(&out)
	if out.Code != "VERSION_CONFLICT" {
		t.Fatalf("code = %q, want VERSION_CONFLICT", out.Code)
	}
}

func TestUpdateQuota_OtherMentor(t *testing.T) {
	env := setupIntegration(t)
	mentorA, _ := seedMentorFixture(t, env, "qa@mentora.test", 10, 0, 1)
	_, userB := seedMentorFixture(t, env, "qb@mentora.test", 10, 0, 1)
	tokB, _ := helper.GenerateAccessToken(userB, "mentor", env.cfg.JWTSecret, env.cfg.JWTIssuer, 15)

	resp := doJSON(t, env, http.MethodPatch, fmt.Sprintf("/api/v1/mentors/%d/quota", mentorA),
		`{"quota":5,"version":1}`, tokB)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	var out struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Code != "NOT_OWNER" {
		t.Fatalf("code = %q, want NOT_OWNER", out.Code)
	}
}
