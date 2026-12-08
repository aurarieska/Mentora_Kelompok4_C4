package helper

import (
	"errors"
	"testing"
)

func TestNegotiateFormat(t *testing.T) {
	tests := []struct {
		name       string
		accept     string
		wantFormat string
		wantStatus int
	}{
		{"empty defaults to json", "", FormatJSON, 0},
		{"wildcard defaults to json", "*/*", FormatJSON, 0},
		{"explicit json", "application/json", FormatJSON, 0},
		{"explicit csv", "text/csv", FormatCSV, 0},
		{"csv with charset", "text/csv; charset=utf-8", FormatCSV, 0},
		{"q weight prefers csv", "application/json;q=0.5, text/csv;q=1.0", FormatCSV, 0},
		{"xml rejected 406", "application/xml", "", 406},
		{"html rejected 406", "text/html", "", 406},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NegotiateFormat(tc.accept)
			if tc.wantStatus != 0 {
				var appErr *AppError
				if !errors.As(err, &appErr) {
					t.Fatalf("expected *AppError, got %v", err)
				}
				if appErr.Status != tc.wantStatus || appErr.Code != "NOT_ACCEPTABLE" {
					t.Fatalf("got (%d, %s), want (406, NOT_ACCEPTABLE)", appErr.Status, appErr.Code)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got != tc.wantFormat {
				t.Fatalf("NegotiateFormat(%q) = %q, want %q", tc.accept, got, tc.wantFormat)
			}
		})
	}
}
