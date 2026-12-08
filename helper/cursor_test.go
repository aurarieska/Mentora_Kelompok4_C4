package helper

import (
	"testing"
	"time"
)

func TestEncodeDecodeCursor(t *testing.T) {
	ts := time.Date(2026, 11, 18, 7, 15, 30, 123456789, time.UTC)
	encoded := EncodeCursor(ts, 42)
	if encoded == "" {
		t.Fatal("expected non-empty cursor")
	}

	gotTS, gotID, err := DecodeCursor(encoded)
	if err != nil {
		t.Fatalf("DecodeCursor failed: %v", err)
	}
	if !gotTS.Equal(ts) || gotID != 42 {
		t.Fatalf("got (%v, %d), want (%v, 42)", gotTS, gotID, ts)
	}
}

func TestDecodeCursor_Invalid(t *testing.T) {
	badInputs := []string{
		"",
		"not-base64!!!",
		"bm9fcGlwZQ==",          // "no_pipe"
		"YWJjfDEyMw==",          // "abc|123"
		"MTIzNDU2Nzg5fGFiYw==",  // "123456789|abc"
		"MTIzNDU2Nzg5fDA=",      // "123456789|0"
		"MTIzNDU2Nzg5fC01",      // "123456789|-5"
	}

	for _, raw := range badInputs {
		if _, _, err := DecodeCursor(raw); err == nil {
			t.Fatalf("expected error for cursor %q", raw)
		}
	}
}

func TestParseLimit(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    int
		wantErr bool
	}{
		{"empty defaults to 10", "", 10, false},
		{"valid limit", "2", 2, false},
		{"max exact", "100", 100, false},
		{"clamped above max", "101", 100, false},
		{"zero rejected", "0", 0, true},
		{"negative rejected", "-5", 0, true},
		{"non-numeric rejected", "abc", 0, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseLimit(tc.raw)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseLimit(%q) err = %v, wantErr %v", tc.raw, err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Fatalf("ParseLimit(%q) = %d, want %d", tc.raw, got, tc.want)
			}
		})
	}
}
