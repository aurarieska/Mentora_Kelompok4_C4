package helper

import (
	"errors"
	"net/http"
	"testing"
)

func TestAppErrorBuilders(t *testing.T) {
	tests := []struct {
		name       string
		err        *AppError
		wantStatus int
		wantCode   string
	}{
		{"new error", NewError(http.StatusConflict, "EMAIL_TAKEN", "email dipakai"), 409, "EMAIL_TAKEN"},
		{"validation", NewValidationError(map[string]string{"email": "tidak valid"}), 422, "VALIDATION_FAILED"},
		{"bad request", BadRequest("INVALID_JSON", "json rusak"), 400, "INVALID_JSON"},
		{"unauthorized", Unauthorized("UNAUTHORIZED", "tidak sah"), 401, "UNAUTHORIZED"},
		{"forbidden", Forbidden("NOT_OWNER", "bukan pemilik"), 403, "NOT_OWNER"},
		{"not found", NotFound("CATEGORY_NOT_FOUND", "tidak ada"), 404, "CATEGORY_NOT_FOUND"},
		{"not acceptable", NotAcceptable("tidak didukung"), 406, "NOT_ACCEPTABLE"},
		{"conflict", Conflict("CATEGORY_FULL", "penuh"), 409, "CATEGORY_FULL"},
		{"internal", InternalError("gagal"), 500, "INTERNAL_ERROR"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err.Status != tc.wantStatus || tc.err.Code != tc.wantCode {
				t.Fatalf("got (%d, %s), want (%d, %s)", tc.err.Status, tc.err.Code, tc.wantStatus, tc.wantCode)
			}
			var target *AppError
			if !errors.As(tc.err, &target) {
				t.Fatal("errors.As failed for *AppError")
			}
			if tc.err.Error() == "" {
				t.Fatal("Error() must not be empty")
			}
		})
	}
}
