package service

import (
	"errors"
	"slices"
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
	mentor := func(id, quota, enrolled int, active bool) model.Mentor {
		return model.Mentor{ID: id, Quota: quota, EnrolledCount: enrolled, IsActive: active}
	}

	tests := []struct {
		name     string
		cands    []model.Mentor
		chosenID int
		wantIDs  []int
	}{
		{
			name: "most remaining first, tie by smallest id, full one last",
			cands: []model.Mentor{
				mentor(1, 10, 5, true),
				mentor(5, 10, 7, true),
				mentor(3, 10, 7, true),
				mentor(4, 10, 0, false),
				mentor(2, 5, 5, true),
				mentor(6, 10, 2, true),
			},
			chosenID: 1,
			wantIDs:  []int{6, 3, 5, 2},
		},
		{
			name:     "all full are still included",
			cands:    []model.Mentor{mentor(3, 4, 4, true), mentor(2, 5, 5, true)},
			chosenID: 1,
			wantIDs:  []int{2, 3},
		},
		{
			name:     "only the chosen mentor",
			cands:    []model.Mentor{mentor(1, 10, 10, true)},
			chosenID: 1,
			wantIDs:  []int{},
		},
		{name: "no candidates", cands: nil, chosenID: 1, wantIDs: []int{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIDs := []int{}
			for _, m := range FallbackOrder(tc.cands, tc.chosenID) {
				gotIDs = append(gotIDs, m.ID)
			}
			if !slices.Equal(gotIDs, tc.wantIDs) {
				t.Fatalf("FallbackOrder ids = %v, want %v", gotIDs, tc.wantIDs)
			}
		})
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