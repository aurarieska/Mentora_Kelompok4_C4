package service

import (
	"context"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type MentorQuotaStore interface {
	FindByID(ctx context.Context, id int) (*model.Mentor, error)
	UpdateQuota(ctx context.Context, mentorID, newQuota, expectedVersion int) (*model.Mentor, error)
}

type MentorService struct {
	mentors MentorQuotaStore
}

func NewMentorService(mentors MentorQuotaStore) *MentorService {
	return &MentorService{mentors: mentors}
}

func (s *MentorService) UpdateQuota(ctx context.Context, mentorID, authUserID int, req model.UpdateQuotaRequest) (*model.Mentor, error) {
	if err := ValidateQuotaRange(*req.Quota); err != nil {
		return nil, helper.NewValidationError(map[string]string{"quota": err.Error()})
	}

	m, err := s.mentors.FindByID(ctx, mentorID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		}
		return nil, err
	}

	if !IsMentorOwner(m.UserID, authUserID) {
		return nil, helper.NewError(fiber.StatusForbidden, "NOT_OWNER", "anda tidak berhak mengubah kuota mentor ini")
	}

	updated, err := s.mentors.UpdateQuota(ctx, mentorID, *req.Quota, *req.Version)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			return nil, helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		case errors.Is(err, repository.ErrVersionConflict):
			return nil, helper.NewError(fiber.StatusConflict, "VERSION_CONFLICT", "data kuota telah berubah, silakan muat ulang")
		case errors.Is(err, repository.ErrQuotaBelowCurrent):
			return nil, helper.NewError(fiber.StatusConflict, "QUOTA_BELOW_CURRENT", ErrQuotaBelowCurrent.Error())
		default:
			return nil, err
		}
	}

	return updated, nil
}

func (s *MentorService) UpdateQuotaHandler(c *fiber.Ctx) error {
	mentorID, err := strconv.Atoi(c.Params("id"))
	if err != nil || mentorID < 1 {
		return helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}

	var req model.UpdateQuotaRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}

	updated, err := s.UpdateQuota(c.UserContext(), mentorID, helper.GetUserID(c), req)
	if err != nil {
		return err
	}

	return helper.Success(c, fiber.StatusOK, "kuota diperbarui", fiber.Map{
		"id":             updated.ID,
		"quota":          updated.Quota,
		"enrolled_count": updated.EnrolledCount,
		"version":        updated.Version,
	})
}
