package service

import (
	"cmp"
	"errors"
	"slices"

	"mentora/app/model"
)

const (
	DefaultQuota = 10
	MaxQuota     = 10
)

var (
	ErrQuotaOutOfRange   = errors.New("kuota harus 1 sampai 10")
	ErrQuotaBelowCurrent = errors.New("kuota tidak boleh kurang dari jumlah peserta saat ini")
)

func ValidateQuotaRange(q int) error {
	if q < 1 || q > MaxQuota {
		return ErrQuotaOutOfRange
	}
	return nil
}

func ValidateQuotaChange(newQuota, enrolled int) error {
	if err := ValidateQuotaRange(newQuota); err != nil {
		return err
	}
	if newQuota < enrolled {
		return ErrQuotaBelowCurrent
	}
	return nil
}

func RemainingQuota(quota, enrolled int) int {
	if rem := quota - enrolled; rem > 0 {
		return rem
	}
	return 0
}

// FallbackOrder returns active mentors excluding chosenID, sorted by highest remaining quota then smallest ID.
func FallbackOrder(cands []model.Mentor, chosenID int) []model.Mentor {
	out := make([]model.Mentor, 0, len(cands))
	for _, m := range cands {
		if m.ID == chosenID || !m.IsActive {
			continue
		}
		out = append(out, m)
	}

	slices.SortFunc(out, func(a, b model.Mentor) int {
		remA := RemainingQuota(a.Quota, a.EnrolledCount)
		remB := RemainingQuota(b.Quota, b.EnrolledCount)
		if remA != remB {
			return cmp.Compare(remB, remA)
		}
		return cmp.Compare(a.ID, b.ID)
	})

	return out
}

func CanChangeCategory(enrolledCount int) bool {
	return enrolledCount == 0
}
