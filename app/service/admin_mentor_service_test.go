package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type adminMentorTestRow struct {
	values []any
	err    error
}

func (r adminMentorTestRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.values) {
		return fmt.Errorf("scan columns = %d, want %d", len(dest), len(r.values))
	}
	for i, v := range r.values {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(v))
	}
	return nil
}

type adminMentorTestTx struct {
	pgx.Tx
	actions        []string
	failMentor     bool
	hasEnrollments bool
}

func (tx *adminMentorTestTx) QueryRow(_ context.Context, q string, args ...any) pgx.Row {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	switch {
	case strings.Contains(q, "FROM categories"):
		tx.actions = append(tx.actions, "category")
		return adminMentorTestRow{values: []any{1, "Design", "", at, at}}
	case strings.Contains(q, "INSERT INTO users"):
		if args[2] != "mentor" {
			return adminMentorTestRow{err: fmt.Errorf("wrong role: %v", args[2])}
		}
		tx.actions = append(tx.actions, "user")
		return adminMentorTestRow{values: []any{5, args[0], args[1], args[2], args[3], true, at, at}}
	case strings.Contains(q, "INSERT INTO mentors"):
		want := []any{5, 1, "", 10, 0, 1, true}
		if !reflect.DeepEqual(args, want) {
			return adminMentorTestRow{err: fmt.Errorf("wrong mentor defaults: %v", args)}
		}
		tx.actions = append(tx.actions, "mentor")
		if tx.failMentor {
			return adminMentorTestRow{err: errors.New("mentor write failed")}
		}
		return adminMentorTestRow{values: []any{9, at, at}}
	case strings.Contains(q, "FROM enrollments"):
		tx.actions = append(tx.actions, "enrollments")
		return adminMentorTestRow{values: []any{tx.hasEnrollments}}
	case strings.Contains(q, "FROM mentors"):
		tx.actions = append(tx.actions, "lookup")
		return adminMentorTestRow{values: []any{9, 5, "Example Mentor", "mentor@fixture.test", 1, "", 10, 1, 1, true, at, at}}
	default:
		return adminMentorTestRow{err: errors.New("unexpected transaction query")}
	}
}

type adminMentorTestTransactor struct {
	tx         *adminMentorTestTx
	committed  bool
	rolledBack bool
	calls      int
}

func (x *adminMentorTestTransactor) WithTx(_ context.Context, fn func(pgx.Tx) error) error {
	x.calls++
	err := fn(x.tx)
	x.committed = err == nil
	x.rolledBack = err != nil
	return err
}
func adminMentorComponentRequest(t *testing.T, transactor *adminMentorTestTransactor, method, path, payload string) (int, []byte) {
	t.Helper()
	// Repositories have no DB outside the transaction. A missing WithTx
	// therefore cannot silently execute against a fallback store.
	svc := NewAdminMentorService(transactor, repository.NewUserRepository(nil), repository.NewCategoryRepository(nil), repository.NewMentorRepository(nil))
	app := fiber.New(fiber.Config{ErrorHandler: func(c *fiber.Ctx, err error) error {
		var appErr *helper.AppError
		if errors.As(err, &appErr) {
			return c.Status(appErr.Status).JSON(model.ErrorResponse{Code: appErr.Code})
		}
		return c.SendStatus(500)
	}})
	app.Post("/mentors", svc.CreateHandler)
	app.Patch("/mentors/:id", svc.UpdateHandler)
	app.Delete("/mentors/:id", svc.DeleteHandler)
	req := httptest.NewRequest(method, path, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, 15000)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body
}
func TestAdminMentorComponent_CreateCommitAndRollback(t *testing.T) {
	body := "{\"name\":\"Example Mentor\",\"email\":\"mentor@fixture.test\",\"password\":\"MentoraFixture!42\",\"category_id\":1,\"role\":\"admin\",\"quota\":99,\"version\":99}"
	for _, tc := range []struct {
		name   string
		fail   bool
		status int
	}{{"commit", false, 201}, {"rollback", true, 500}} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &adminMentorTestTransactor{tx: &adminMentorTestTx{failMentor: tc.fail}}
			status, _ := adminMentorComponentRequest(t, tx, "POST", "/mentors", body)
			if status != tc.status || tx.calls != 1 || tx.committed == tc.fail || tx.rolledBack != tc.fail || !slices.Equal(tx.tx.actions, []string{"category", "user", "mentor"}) {
				t.Fatalf("status=%d commit=%t rollback=%t calls=%d actions=%v", status, tx.committed, tx.rolledBack, tx.calls, tx.tx.actions)
			}
		})
	}
}
func TestAdminMentorComponent_BlocksCategoryMoveAndDelete(t *testing.T) {
	for _, tc := range []struct{ method, body, code string }{
		{"PATCH", "{\"category_id\":2}", "MENTOR_HAS_MENTEES"},
		{"DELETE", "", "MENTOR_HAS_ENROLLMENTS"},
	} {
		t.Run(tc.method, func(t *testing.T) {
			tx := &adminMentorTestTransactor{tx: &adminMentorTestTx{hasEnrollments: true}}
			status, body := adminMentorComponentRequest(t, tx, tc.method, "/mentors/9", tc.body)
			var response model.ErrorResponse
			err := json.Unmarshal(body, &response)
			if err != nil || status != 409 || response.Code != tc.code || !tx.rolledBack || !slices.Equal(tx.tx.actions, []string{"lookup", "enrollments"}) {
				t.Fatalf("status=%d code=%s rollback=%t actions=%v", status, response.Code, tx.rolledBack, tx.tx.actions)
			}
		})
	}
}
