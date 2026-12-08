package service

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type MentorStore interface {
	FindByID(ctx context.Context, id int) (model.Mentor, error)
	FindByUserID(ctx context.Context, userID int) (model.Mentor, error)
	UpdateQuota(ctx context.Context, id, quota, version int) (model.Mentor, error)
}

type updateQuotaPayload struct {
	Quota   *json.RawMessage `json:"quota"`
	Version *json.RawMessage `json:"version"`
}

type MentorService struct {
	mentors MentorStore
}

func NewMentorService(mentors MentorStore) *MentorService {
	return &MentorService{mentors: mentors}
}

func (s *MentorService) Me(ctx context.Context, userID int) (model.Mentor, error) {
	m, err := s.mentors.FindByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Mentor{}, helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "profil mentor tidak ditemukan")
		}
		return model.Mentor{}, err
	}
	return m, nil
}

func (s *MentorService) Detail(ctx context.Context, id int) (model.Mentor, error) {
	m, err := s.mentors.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Mentor{}, helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		}
		return model.Mentor{}, err
	}
	if !m.IsActive {
		return model.Mentor{}, helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}
	return m, nil
}

func (s *MentorService) UpdateQuota(ctx context.Context, actorUserID int, actorRole string, mentorID, quota, version int) (model.Mentor, error) {
	if err := ValidateQuotaRange(quota); err != nil {
		return model.Mentor{}, helper.NewValidationError(map[string]string{
			"quota": err.Error(),
		})
	}

	existing, err := s.mentors.FindByID(ctx, mentorID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Mentor{}, helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		}
		return model.Mentor{}, err
	}

	if !IsMentorOwner(actorUserID, actorRole, existing.UserID) {
		return model.Mentor{}, helper.NewError(fiber.StatusForbidden, "NOT_OWNER", "anda bukan pemilik data mentor ini")
	}

	updated, err := s.mentors.UpdateQuota(ctx, mentorID, quota, version)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			return model.Mentor{}, helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		case errors.Is(err, repository.ErrVersionConflict):
			return model.Mentor{}, helper.NewError(fiber.StatusConflict, "VERSION_CONFLICT", "versi data kuota sudah usang, silakan muat ulang profil")
		case errors.Is(err, repository.ErrQuotaBelowCurrent):
			return model.Mentor{}, helper.NewError(fiber.StatusConflict, "QUOTA_BELOW_CURRENT", "kuota baru tidak boleh kurang dari jumlah peserta saat ini")
		default:
			return model.Mentor{}, err
		}
	}

	return updated, nil
}

func (s *MentorService) MeHandler(c *fiber.Ctx) error {
	userID := helper.GetUserID(c)
	m, err := s.Me(c.UserContext(), userID)
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "", m)
}

func (s *MentorService) DetailHandler(c *fiber.Ctx) error {
	id, err := parseMentorIDParam(c, "id")
	if err != nil {
		return err
	}
	m, err := s.Detail(c.UserContext(), id)
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "", m)
}

func (s *MentorService) UpdateQuotaHandler(c *fiber.Ctx) error {
	id, err := parseMentorIDParam(c, "id")
	if err != nil {
		return err
	}

	var raw updateQuotaPayload
	if err := json.Unmarshal(c.Body(), &raw); err != nil || raw.Quota == nil || raw.Version == nil {
		return helper.NewError(fiber.StatusBadRequest, "INVALID_JSON", "format JSON tidak valid")
	}

	quota, ok := parseStrictInt(*raw.Quota)
	if !ok {
		return helper.NewError(fiber.StatusBadRequest, "INVALID_JSON", "quota harus berupa bilangan bulat")
	}

	version, ok := parseStrictInt(*raw.Version)
	if !ok || version < 1 {
		fields := map[string]string{}
		if !ok {
			fields["version"] = "harus berupa bilangan bulat"
		} else {
			fields["version"] = "minimal 1"
		}
		return helper.NewValidationError(fields)
	}

	updated, err := s.UpdateQuota(
		c.UserContext(),
		helper.GetUserID(c),
		helper.GetUserRole(c),
		id,
		quota,
		version,
	)
	if err != nil {
		return err
	}

	return helper.Success(c, fiber.StatusOK, "kuota diperbarui", updated)
}

func parseStrictInt(raw json.RawMessage) (int, bool) {
	var v int
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, false
	}
	return v, true
}

func parseMentorIDParam(c *fiber.Ctx, name string) (int, error) {
	id, err := strconv.Atoi(c.Params(name))
	if err != nil || id <= 0 {
		return 0, helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}
	return id, nil
}
