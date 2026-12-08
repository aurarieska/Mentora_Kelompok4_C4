package service

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

const roleMentor = "mentor"

// MentorService menangani endpoint profil mentor + ubah kuota (Push 4).
type MentorService struct {
	mentorRepo *repository.MentorRepository
}

func NewMentorService(mentorRepo *repository.MentorRepository) *MentorService {
	return &MentorService{mentorRepo: mentorRepo}
}

// MeHandler → GET /mentors/me. Return profil mentor yang sedang login.
// Non-mentor → 404 MENTOR_NOT_FOUND (checklist Push 4).
func (s *MentorService) MeHandler(c *fiber.Ctx) error {
	if helper.GetUserRole(c) != roleMentor {
		return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}
	userID := helper.GetUserID(c)
	m, err := s.mentorRepo.FindByUserID(c.UserContext(), userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		}
		return err
	}
	return helper.Success(c, fiber.StatusOK, "", mentorMeView(&m))
}

// DetailHandler → GET /mentors/:id. Mentor aktif saja.
// Mentor nonaktif → 404 (MD §5 + checklist Push 4).
func (s *MentorService) DetailHandler(c *fiber.Ctx) error {
	id, ok := parseMentorIDParam(c.Params("id"))
	if !ok {
		return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}
	m, err := s.mentorRepo.FindByID(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		}
		return err
	}
	if !m.IsActive {
		return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}
	return helper.Success(c, fiber.StatusOK, "", mentorDetailView(&m))
}

// UpdateQuotaHandler → PATCH /mentors/:id/quota.
//
// Urutan keputusan PATEN (MD §3.3 poin 6):
//   1. ValidateQuotaRange        → 422 VALIDATION_FAILED
//   2. FindByID                  → 404 MENTOR_NOT_FOUND
//   3. IsMentorOwner             → 403 NOT_OWNER
//   4. UpdateQuota (atomik)      → sentinel → 409:
//        ErrVersionConflict      → VERSION_CONFLICT
//        ErrQuotaBelowCurrent    → QUOTA_BELOW_CURRENT
func (s *MentorService) UpdateQuotaHandler(c *fiber.Ctx) error {
	if helper.GetUserRole(c) != roleMentor {
		return helper.Forbidden("FORBIDDEN", "izin tidak mencukupi")
	}

	id, ok := parseMentorIDParam(c.Params("id"))
	if !ok {
		return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}

	var req model.UpdateQuotaRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}
	newQuota := *req.Quota
	currentVersion := *req.Version

	// 1. ValidateQuotaRange (422).
	if err := ValidateQuotaRange(newQuota); err != nil {
		return helper.NewValidationError(map[string]string{
			"quota": err.Error(),
		})
	}

	// 2. FindByID (404).
	m, err := s.mentorRepo.FindByID(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		}
		return err
	}

	// 3. IsMentorOwner (403 NOT_OWNER).
	if !IsMentorOwner(helper.GetUserID(c), helper.GetUserRole(c), m.UserID) {
		return helper.Forbidden("NOT_OWNER", "anda bukan pemilik mentor ini")
	}

	// 4. UpdateQuota → sentinel → 409.
	updated, err := s.mentorRepo.UpdateQuota(c.UserContext(), id, newQuota, currentVersion)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		case errors.Is(err, repository.ErrVersionConflict):
			return helper.Conflict("VERSION_CONFLICT",
				"data kuota sudah berubah, muat ulang lalu coba lagi")
		case errors.Is(err, repository.ErrQuotaBelowCurrent):
			return helper.Conflict("QUOTA_BELOW_CURRENT",
				"kuota baru tidak boleh lebih kecil dari jumlah peserta saat ini")
		default:
			return err
		}
	}
	return helper.Success(c, fiber.StatusOK, "kuota berhasil diperbarui", mentorQuotaView(&updated))
}

func parseMentorIDParam(raw string) (int, bool) {
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func mentorMeView(m *model.Mentor) fiber.Map {
	return fiber.Map{
		"id":              m.ID,
		"user_id":         m.UserID,
		"name":            m.Name,
		"email":           m.Email,
		"category_id":     m.CategoryID,
		"bio":             m.Bio,
		"quota":           m.Quota,
		"enrolled_count":  m.EnrolledCount,
		"remaining_quota": RemainingQuota(m.Quota, m.EnrolledCount),
		"version":         m.Version,
		"is_active":       m.IsActive,
	}
}

func mentorDetailView(m *model.Mentor) fiber.Map {
	return fiber.Map{
		"id":              m.ID,
		"name":            m.Name,
		"category_id":     m.CategoryID,
		"bio":             m.Bio,
		"quota":           m.Quota,
		"enrolled_count":  m.EnrolledCount,
		"remaining_quota": RemainingQuota(m.Quota, m.EnrolledCount),
	}
}

func mentorQuotaView(m *model.Mentor) fiber.Map {
	return fiber.Map{
		"id":             m.ID,
		"quota":          m.Quota,
		"enrolled_count": m.EnrolledCount,
		"version":        m.Version,
	}
}
