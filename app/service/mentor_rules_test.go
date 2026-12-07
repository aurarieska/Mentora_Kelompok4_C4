package service

import (
	"errors"
	"testing"

	"mentora/app/model"
)

func TestValidateQuotaRange(t *testing.T) {
	tests := []struct {
		name    string
		quota   int
		wantErr error
	}{
		{name: "zero", quota: 0, wantErr: ErrQuotaOutOfRange},
		{name: "negative", quota: -3, wantErr: ErrQuotaOutOfRange},
		{name: "above max", quota: 11, wantErr: ErrQuotaOutOfRange},
		{name: "min valid", quota: 1, wantErr: nil},
		{name: "mid valid", quota: 5, wantErr: nil},
		{name: "max valid", quota: 10, wantErr: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateQuotaRange(tc.quota)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateQuotaRange(%d) = %v, want %v", tc.quota, err, tc.wantErr)
			}
		})
	}
}

func TestValidateQuotaChange(t *testing.T) {
	tests := []struct {
		name     string
		newQuota int
		enrolled int
		wantErr  error
	}{
		{name: "out of range low", newQuota: 0, enrolled: 0, wantErr: ErrQuotaOutOfRange},
		{name: "out of range high", newQuota: 11, enrolled: 5, wantErr: ErrQuotaOutOfRange},
		{name: "below current", newQuota: 4, enrolled: 6, wantErr: ErrQuotaBelowCurrent},
		{name: "equal to current allowed", newQuota: 6, enrolled: 6, wantErr: nil},
		{name: "above current", newQuota: 8, enrolled: 6, wantErr: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateQuotaChange(tc.newQuota, tc.enrolled)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateQuotaChange(%d, %d) = %v, want %v", tc.newQuota, tc.enrolled, err, tc.wantErr)
			}
		})
	}
}

func TestRemainingQuota(t *testing.T) {
	tests := []struct {
		name     string
		quota    int
		enrolled int
		want     int
	}{
		{name: "normal", quota: 10, enrolled: 3, want: 7},
		{name: "full", quota: 5, enrolled: 5, want: 0},
		{name: "over enrolled clamped", quota: 4, enrolled: 6, want: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := RemainingQuota(tc.quota, tc.enrolled); got != tc.want {
				t.Fatalf("RemainingQuota(%d, %d) = %d, want %d", tc.quota, tc.enrolled, got, tc.want)
			}
		})
	}
}

func TestFallbackOrder(t *testing.T) {
	cands := []model.Mentor{
		{ID: 1, Quota: 10, EnrolledCount: 5, IsActive: true},
		{ID: 5, Quota: 10, EnrolledCount: 7, IsActive: true},
		{ID: 3, Quota: 10, EnrolledCount: 7, IsActive: true},
		{ID: 4, Quota: 10, EnrolledCount: 0, IsActive: false},
		{ID: 2, Quota: 5, EnrolledCount: 5, IsActive: true},
		{ID: 6, Quota: 10, EnrolledCount: 2, IsActive: true},
	}

	got := FallbackOrder(cands, 1)
	wantIDs := []int{6, 3, 5, 2}

	if len(got) != len(wantIDs) {
		t.Fatalf("len(FallbackOrder) = %d, want %d", len(got), len(wantIDs))
	}
	for i, wantID := range wantIDs {
		if got[i].ID != wantID {
			t.Fatalf("FallbackOrder[%d].ID = %d, want %d (full=%v)", i, got[i].ID, wantID, got)
		}
	}
}

func TestCanChangeCategory(t *testing.T) {
	tests := []struct {
		name     string
		enrolled int
		want     bool
	}{
		{name: "zero mentees", enrolled: 0, want: true},
		{name: "has mentees", enrolled: 1, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanChangeCategory(tc.enrolled); got != tc.want {
				t.Fatalf("CanChangeCategory(%d) = %v, want %v", tc.enrolled, got, tc.want)
			}
		})
	}
}
