package helper

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
)

func TestRegisterValidationFields(t *testing.T) {
	app := fiber.New()
	app.Post("/register", func(c *fiber.Ctx) error {
		var req model.RegisterRequest
		if err := ParseAndValidate(c, &req); err != nil {
			var failed *AppError
			if !errors.As(err, &failed) {
				return err
			}
			return c.Status(failed.Status).JSON(model.ErrorResponse{Code: failed.Code, Fields: failed.Fields})
		}
		return c.SendStatus(201)
	})
	for _, tc := range []struct{ name, email, password, field string }{
		{"", "person@fixture.test", "StrongFixture!42", "name"},
		{"Participant", "not-an-address", "StrongFixture!42", "email"},
		{"Participant", "person@fixture.test", "short", "password"},
		{"Participant", "person@fixture.test", "abcdefghijk", "password"},
		{"Participant", "person@fixture.test", "StrongFixture!42", ""},
	} {
		body, _ := json.Marshal(model.RegisterRequest{Name: tc.name, Email: tc.email, Password: tc.password})
		req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if tc.field == "" {
			resp.Body.Close()
			if resp.StatusCode != 201 {
				t.Fatalf("valid payload status = %d", resp.StatusCode)
			}
			continue
		}
		var invalid model.ErrorResponse
		err = json.NewDecoder(resp.Body).Decode(&invalid)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 422 || invalid.Code != "VALIDATION_FAILED" || invalid.Fields[tc.field] == "" {
			t.Fatalf("validation for %s: status=%d response=%+v error=%v", tc.field, resp.StatusCode, invalid, err)
		}
	}
}

func TestQuotaValidation(t *testing.T) {
	if err := RegisterIntRange("quota", 1, 10); err != nil {
		t.Fatalf("RegisterIntRange failed: %v", err)
	}

	app := fiber.New()
	app.Patch("/quota", func(c *fiber.Ctx) error {
		var req model.UpdateQuotaRequest
		if err := ParseAndValidate(c, &req); err != nil {
			var appErr *AppError
			if errors.As(err, &appErr) {
				return c.Status(appErr.Status).JSON(model.ErrorResponse{
					Success: false,
					Code:    appErr.Code,
					Fields:  appErr.Fields,
				})
			}
			return err
		}
		return c.SendStatus(http.StatusOK)
	})

	cases := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"valid min 1", `{"quota":1,"version":1}`, 200},
		{"valid max 10", `{"quota":10,"version":1}`, 200},
		{"zero rejected 422", `{"quota":0,"version":1}`, 422},
		{"eleven rejected 422", `{"quota":11,"version":1}`, 422},
		{"float rejected 400", `{"quota":5.5,"version":1}`, 400},
		{"string rejected 400", `{"quota":"lima","version":1}`, 400},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPatch, "/quota", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			resp, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
		})
	}
}
