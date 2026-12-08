package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type adminMentorTransactor interface {
	WithTx(context.Context, func(pgx.Tx) error) error
}

// AdminMentorService — Push 5 (MD §4 row 17–20).
// Endpoints:
//
//	POST   /admin/mentors         → CreateHandler  (201 | 404 CATEGORY_NOT_FOUND | 409 EMAIL_TAKEN | 422)
//	GET    /admin/mentors         → ListHandler    (200; termasuk is_active=false; filter ?category_id=)
//	PATCH  /admin/mentors/:id     → UpdateHandler  (200 | 404 MENTOR_NOT_FOUND | 404 CATEGORY_NOT_FOUND | 409 MENTOR_HAS_MENTEES)
//	DELETE /admin/mentors/:id     → DeleteHandler  (204 | 404 MENTOR_NOT_FOUND | 409 MENTOR_HAS_ENROLLMENTS)
//
// Catatan paten:
//   - Create dilakukan dalam SATU transaksi (MD §3.2 poin 3): insert users
//     (role="mentor") + insert mentors (quota=10, enrolled_count=0, version=1).
//   - DTO (MD §10) tidak memiliki field role/quota/version/enrolled_count,
//     sehingga body berisi field asing tetap menghasilkan mentor/10/0/1.
//   - Perubahan category_id ditolak jika mentor sudah punya peserta (MD §3.2
//     poin 4 → 409 MENTOR_HAS_MENTEES).
//   - Delete ditolak jika mentor punya pendaftaran (MD §3.8 → 409
//     MENTOR_HAS_ENROLLMENTS); mentor tanpa pendaftaran dihapus bersama
//     akun users dalam satu transaksi.
type AdminMentorService struct {
	tx         adminMentorTransactor
	users      *repository.UserRepository
	categories *repository.CategoryRepository
	mentors    *repository.MentorRepository
}

func NewAdminMentorService(
	tx adminMentorTransactor,
	users *repository.UserRepository,
	categories *repository.CategoryRepository,
	mentors *repository.MentorRepository,
) *AdminMentorService {
	return &AdminMentorService{
		tx:         tx,
		users:      users,
		categories: categories,
		mentors:    mentors,
	}
}

// CreateHandler → POST /admin/mentors
func (s *AdminMentorService) CreateHandler(c *fiber.Ctx) error {
	var req model.CreateMentorRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}

	name := strings.TrimSpace(req.Name)
	email := strings.TrimSpace(strings.ToLower(req.Email))
	bio := strings.TrimSpace(req.Bio)

	// Hash password di luar transaksi (bcrypt mahal; jangan menahan tx).
	hash, err := helper.HashPassword(req.Password)
	if err != nil {
		return err
	}

	ctx := c.UserContext()
	var created model.Mentor

	txErr := s.tx.WithTx(ctx, func(tx pgx.Tx) error {
		// 1. Kategori wajib ada → 404 CATEGORY_NOT_FOUND.
		if _, err := s.categories.WithTx(tx).FindByID(ctx, req.CategoryID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return helper.NewError(fiber.StatusNotFound, "CATEGORY_NOT_FOUND", "kategori tidak ditemukan")
			}
			return err
		}

		// 2. Buat akun user (role=mentor). Duplikat email → 409 EMAIL_TAKEN.
		u, err := s.users.WithTx(tx).Create(ctx, name, email, RoleMentor, hash)
		if err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return helper.NewError(fiber.StatusConflict, "EMAIL_TAKEN", "email sudah terdaftar")
			}
			return err
		}

		// 3. Buat baris mentors dengan nilai paten:
		//    quota=10, enrolled_count=0, version=1, is_active=true.
		m := model.Mentor{
			UserID:        u.ID,
			CategoryID:    req.CategoryID,
			Bio:           bio,
			Quota:         DefaultQuota,
			EnrolledCount: 0,
			Version:       1,
			IsActive:      true,
		}
		if err := s.mentors.WithTx(tx).Create(ctx, &m); err != nil {
			return err
		}

		// Tempel name/email untuk tampilan respons (hindari re-query).
		m.Name = u.Name
		m.Email = u.Email
		created = m
		return nil
	})
	if txErr != nil {
		return txErr
	}

	return helper.Success(c, fiber.StatusCreated, "mentor dibuat", adminMentorView(&created))
}

// ListHandler → GET /admin/mentors
//
// Termasuk is_active=false (MD §4 row 18). Filter opsional ?category_id=INT.
// Paginasi cursor berlaku pada urutan created_at dan name.
func (s *AdminMentorService) ListHandler(c *fiber.Ctx) error {
	var catPtr *int
	if raw := strings.TrimSpace(c.Query("category_id")); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			return helper.NewValidationError(map[string]string{
				"category_id": "harus bilangan bulat positif",
			})
		}
		catPtr = &id
	}

	limit, err := helper.ParseLimit(c.Query("limit"))
	if err != nil {
		return helper.NewValidationError(map[string]string{"limit": err.Error()})
	}
	sort := c.Query("sort", "created_at")
	allowedSort := map[string]bool{"created_at": true, "name": true}
	if !allowedSort[sort] {
		return helper.NewValidationError(map[string]string{"sort": "harus created_at atau name"})
	}
	type namePageCursor struct {
		Name string `json:"name"`
		ID   int    `json:"id"`
	}
	var cursorTime *time.Time
	var cursorName *string
	var cursorID int
	if raw := c.Query("cursor"); raw != "" {
		if sort == "name" {
			decoded, err := base64.RawURLEncoding.DecodeString(raw)
			var anchor namePageCursor
			if err != nil || json.Unmarshal(decoded, &anchor) != nil || anchor.Name == "" || anchor.ID <= 0 {
				return helper.BadRequest("INVALID_JSON", "cursor tidak valid")
			}
			cursorName, cursorID = &anchor.Name, anchor.ID
		} else {
			at, id, err := helper.DecodeCursor(raw)
			if err != nil {
				return helper.BadRequest("INVALID_JSON", "cursor tidak valid")
			}
			cursorTime, cursorID = &at, id
		}
	}
	mentors, err := s.mentors.ListAll(c.UserContext(), catPtr, sort == "name", cursorTime, cursorName, cursorID, limit+1)
	if err != nil {
		return err
	}
	meta := model.CursorMeta{Limit: limit, HasMore: len(mentors) > limit}
	if meta.HasMore {
		mentors = mentors[:limit]
		last := mentors[len(mentors)-1]
		next := helper.EncodeCursor(last.CreatedAt, last.ID)
		if sort == "name" {
			// Both fields are primitive values, so JSON marshaling cannot fail.
			encoded, _ := json.Marshal(namePageCursor{Name: last.Name, ID: last.ID})
			next = base64.RawURLEncoding.EncodeToString(encoded)
		}
		meta.NextCursor = &next
	}
	items := make([]fiber.Map, 0, len(mentors))
	for i := range mentors {
		items = append(items, adminMentorView(&mentors[i]))
	}
	return c.JSON(model.SuccessResponse{Success: true, Data: fiber.Map{"items": items}, Meta: meta})
}

// UpdateHandler → PATCH /admin/mentors/:id
//
// Yang boleh diubah: name (users.name), bio, category_id, is_active (mentors).
// Field role/quota/version/enrolled_count TIDAK pernah diubah di sini
// (tidak ada di DTO → MD §10).
//
// Jika category_id diubah DAN berbeda dengan sekarang, mentor WAJIB belum
// memiliki peserta (MD §3.2 poin 4 → 409 MENTOR_HAS_MENTEES).
func (s *AdminMentorService) UpdateHandler(c *fiber.Ctx) error {
	id, ok := parseMentorIDParam(c.Params("id"))
	if !ok {
		return helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}

	var req model.UpdateMentorRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}

	ctx := c.UserContext()
	var updated model.Mentor

	txErr := s.tx.WithTx(ctx, func(tx pgx.Tx) error {
		mRepo := s.mentors.WithTx(tx)
		uRepo := s.users.WithTx(tx)

		current, err := mRepo.FindByID(ctx, id)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
			}
			return err
		}

		// Jika category_id diubah & berbeda, cek has_mentees & kategori baru ada.
		var categoryToUpdate *int
		if req.CategoryID != nil && *req.CategoryID != current.CategoryID {
			hasMentees, err := mRepo.HasEnrollments(ctx, id)
			if err != nil {
				return err
			}
			if hasMentees {
				return helper.NewError(fiber.StatusConflict, "MENTOR_HAS_MENTEES",
					"kategori mentor tidak dapat diubah karena sudah memiliki peserta")
			}
			if _, err := s.categories.WithTx(tx).FindByID(ctx, *req.CategoryID); err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return helper.NewError(fiber.StatusNotFound, "CATEGORY_NOT_FOUND", "kategori tidak ditemukan")
				}
				return err
			}
			categoryToUpdate = req.CategoryID
		}

		// Trimming nilai opsional sebelum disimpan.
		var namePtr *string
		if req.Name != nil {
			trimmed := strings.TrimSpace(*req.Name)
			namePtr = &trimmed
		}
		var bioPtr *string
		if req.Bio != nil {
			trimmed := strings.TrimSpace(*req.Bio)
			bioPtr = &trimmed
		}

		// Update users.name (jika diminta).
		if namePtr != nil {
			if err := uRepo.UpdateName(ctx, current.UserID, *namePtr); err != nil {
				return err
			}
		}

		// Update mentors (bio / category_id / is_active).
		// Lewati jika tidak ada field mentors yang berubah untuk menghindari
		// UPDATE tanpa perubahan kolom bermakna.
		if bioPtr != nil || categoryToUpdate != nil || req.IsActive != nil {
			if err := mRepo.UpdateProfile(ctx, id, bioPtr, categoryToUpdate, req.IsActive); err != nil {
				if errors.Is(err, repository.ErrMentorHasMentees) {
					return helper.Conflict("MENTOR_HAS_MENTEES", "kategori mentor tidak dapat diubah karena sudah memiliki peserta")
				}
				if errors.Is(err, repository.ErrNotFound) {
					return helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
				}
				return err
			}
		}

		// Ambil ulang state untuk respons (JOIN users untuk name/email).
		refreshed, err := mRepo.FindByID(ctx, id)
		if err != nil {
			return err
		}
		updated = refreshed
		return nil
	})
	if txErr != nil {
		return txErr
	}

	return helper.Success(c, fiber.StatusOK, "mentor diperbarui", adminMentorView(&updated))
}

// DeleteHandler → DELETE /admin/mentors/:id
//
// Cek HasEnrollments → bila ada peserta: 409 MENTOR_HAS_ENROLLMENTS
// (MD §3.8 → mentor sudah punya peserta cukup dinonaktifkan).
// Jika tidak ada: hapus baris mentors dulu (FK users RESTRICT),
// lalu hapus baris users di transaksi yang sama.
func (s *AdminMentorService) DeleteHandler(c *fiber.Ctx) error {
	id, ok := parseMentorIDParam(c.Params("id"))
	if !ok {
		return helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}

	ctx := c.UserContext()

	txErr := s.tx.WithTx(ctx, func(tx pgx.Tx) error {
		mRepo := s.mentors.WithTx(tx)
		uRepo := s.users.WithTx(tx)

		current, err := mRepo.FindByID(ctx, id)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
			}
			return err
		}

		hasEnrollments, err := mRepo.HasEnrollments(ctx, id)
		if err != nil {
			return err
		}
		if hasEnrollments {
			return helper.NewError(fiber.StatusConflict, "MENTOR_HAS_ENROLLMENTS",
				"mentor tidak dapat dihapus karena sudah memiliki pendaftaran")
		}

		if err := mRepo.Delete(ctx, id); err != nil {
			if errors.Is(err, repository.ErrInUse) {
				return helper.Conflict("MENTOR_HAS_ENROLLMENTS", "mentor tidak dapat dihapus karena sudah memiliki pendaftaran")
			}
			if errors.Is(err, repository.ErrNotFound) {
				return helper.NewError(fiber.StatusNotFound, "MENTOR_NOT_FOUND", "mentor tidak ditemukan")
			}
			return err
		}
		if err := uRepo.Delete(ctx, current.UserID); err != nil {
			// FK ke users.id dari tabel lain hanya mentors (sudah dihapus)
			// dan refresh_tokens (ON DELETE CASCADE) → aman.
			return err
		}
		return nil
	})
	if txErr != nil {
		return txErr
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// adminMentorView menyusun payload respons untuk endpoint admin.
// Berbeda dari mentorDetailView: menyertakan user_id, email, is_active,
// version, created_at, updated_at karena audience-nya adalah administrator.
func adminMentorView(m *model.Mentor) fiber.Map {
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
		"created_at":      m.CreatedAt,
		"updated_at":      m.UpdatedAt,
	}
}
