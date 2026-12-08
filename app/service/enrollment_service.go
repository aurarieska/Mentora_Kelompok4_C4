package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type EnrollmentService struct {
	txManager    *repository.TxManager
	userRepo     *repository.UserRepository
	categoryRepo *repository.CategoryRepository
	mentorRepo   *repository.MentorRepository
	enrollRepo   *repository.EnrollmentRepository
	outboxRepo   *repository.OutboxRepository
}

func NewEnrollmentService(
	txManager *repository.TxManager,
	userRepo *repository.UserRepository,
	categoryRepo *repository.CategoryRepository,
	mentorRepo *repository.MentorRepository,
	enrollRepo *repository.EnrollmentRepository,
	outboxRepo *repository.OutboxRepository,
) *EnrollmentService {
	return &EnrollmentService{
		txManager:    txManager,
		userRepo:     userRepo,
		categoryRepo: categoryRepo,
		mentorRepo:   mentorRepo,
		enrollRepo:   enrollRepo,
		outboxRepo:   outboxRepo,
	}
}

func (s *EnrollmentService) Enroll(
	ctx context.Context,
	participantID int,
	req model.CreateEnrollmentRequest,
) (*model.EnrollmentResult, error) {
	var result *model.EnrollmentResult

	err := s.txManager.WithTx(ctx, func(tx pgx.Tx) error {
		txUserRepo := s.userRepo.WithTx(tx)
		txCategoryRepo := s.categoryRepo.WithTx(tx)
		txMentorRepo := s.mentorRepo.WithTx(tx)
		txEnrollRepo := s.enrollRepo.WithTx(tx)
		var txOutboxRepo *repository.OutboxRepository
		if s.outboxRepo != nil {
			txOutboxRepo = s.outboxRepo.WithTx(tx)
		}

		// 1. Lock baris user peserta untuk menskalakan request ganda dari peserta yang sama.
		_, err := txUserRepo.LockForUpdate(ctx, participantID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return helper.Unauthorized("UNAUTHORIZED", "pengguna tidak ditemukan")
			}
			return fmt.Errorf("%w: %w", helper.InternalError("gagal mengunci data peserta"), err)
		}
		participantUser, err := txUserRepo.FindByID(ctx, participantID)
		if err != nil {
			return fmt.Errorf("%w: %w", helper.InternalError("gagal membaca data peserta"), err)
		}

		// 2. Cek kategori ada.
		category, err := txCategoryRepo.FindByID(ctx, req.CategoryID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return helper.NotFound("CATEGORY_NOT_FOUND", "kategori tidak ditemukan")
			}
			return fmt.Errorf("%w: %w", helper.InternalError("gagal memeriksa kategori"), err)
		}

		// 3. Cek peserta sudah terdaftar di kategori ini.
		exists, err := txEnrollRepo.ExistsInCategory(ctx, participantID, req.CategoryID)
		if err != nil {
			return fmt.Errorf("%w: %w", helper.InternalError("gagal memeriksa pendaftaran kategori"), err)
		}
		if exists {
			return helper.Conflict("ALREADY_ENROLLED_IN_CATEGORY", "peserta sudah terdaftar pada kategori ini")
		}

		// 4. Ambil kandidat mentor aktif di kategori (tanpa lock, snapshot).
		candidates, err := txMentorRepo.ListCandidates(ctx, req.CategoryID)
		if err != nil {
			return fmt.Errorf("%w: %w", helper.InternalError("gagal memuat daftar mentor kategori"), err)
		}

		// 5. Jika kategori belum punya mentor aktif -> NO_MENTOR_AVAILABLE.
		if len(candidates) == 0 {
			return helper.Conflict("NO_MENTOR_AVAILABLE", "kategori belum memiliki mentor aktif")
		}

		// 6. Pastikan mentor pilihan aktif dan berada di kategori yang sama.
		var chosen *model.Mentor
		for i := range candidates {
			if candidates[i].ID == req.MentorID {
				chosen = &candidates[i]
				break
			}
		}
		if chosen == nil {
			return helper.NotFound("MENTOR_NOT_FOUND", "mentor pilihan tidak ditemukan atau tidak aktif pada kategori ini")
		}

		// 7. Susun urutan percobaan: mentor pilihan dulu, lalu fallback sesuai aturan paten.
		order := make([]model.Mentor, 0, 1+len(candidates))
		order = append(order, *chosen)
		order = append(order, FallbackOrder(candidates, req.MentorID)...)

		var assigned *model.Mentor
		for i := range order {
			ok, err := txMentorRepo.TryIncrement(ctx, order[i].ID)
			if err != nil {
				return fmt.Errorf("%w: %w", helper.InternalError("gagal memperbarui kuota mentor"), err)
			}
			if ok {
				m := order[i]
				m.EnrolledCount++
				assigned = &m
				break
			}
		}

		// 8. Semua mentor penuh -> CATEGORY_FULL, rollback tanpa outbox/notifikasi.
		if assigned == nil {
			return helper.Conflict("CATEGORY_FULL", "semua mentor pada kategori ini sudah penuh")
		}

		enrollment := &model.Enrollment{
			ParticipantID:     participantID,
			CategoryID:        req.CategoryID,
			MentorID:          assigned.ID,
			RequestedMentorID: req.MentorID,
		}
		if err := txEnrollRepo.Insert(ctx, enrollment); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return helper.Conflict("ALREADY_ENROLLED_IN_CATEGORY", "peserta sudah terdaftar pada kategori ini")
			}
			return fmt.Errorf("%w: %w", helper.InternalError("gagal menyimpan pendaftaran mentor"), err)
		}

		if txOutboxRepo != nil {
			eventType := model.EventEnrollmentCreated
			if enrollment.Redirected {
				eventType = model.EventEnrollmentRedirected
			}
			payload := model.EnrollmentEventPayload{
				EnrollmentID:        enrollment.ID,
				ParticipantID:       participantID,
				ParticipantName:     participantUser.Name,
				ParticipantEmail:    participantUser.Email,
				CategoryID:          category.ID,
				CategoryName:        category.Name,
				MentorID:            assigned.ID,
				MentorUserID:        assigned.UserID,
				MentorName:          assigned.Name,
				MentorEmail:         assigned.Email,
				RequestedMentorID:   chosen.ID,
				RequestedMentorName: chosen.Name,
				Redirected:          enrollment.Redirected,
			}
			if err := txOutboxRepo.Insert(ctx, eventType, payload); err != nil {
				return fmt.Errorf("%w: %w", helper.InternalError("gagal mencatat event outbox"), err)
			}
		}

		result = &model.EnrollmentResult{
			EnrollmentID:      enrollment.ID,
			CategoryID:        enrollment.CategoryID,
			RequestedMentorID: enrollment.RequestedMentorID,
			Mentor: model.EnrolledMentorSummary{
				ID:             assigned.ID,
				Name:           assigned.Name,
				RemainingQuota: RemainingQuota(assigned.Quota, assigned.EnrolledCount),
			},
			Redirected: enrollment.Redirected,
			CreatedAt:  enrollment.CreatedAt,
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *EnrollmentService) Mine(ctx context.Context, participantID int) ([]model.MyEnrollmentItem, error) {
	items, err := s.enrollRepo.FindByParticipant(ctx, participantID)
	if err != nil {
		return nil, helper.InternalError("gagal memuat data pendaftaran")
	}
	return items, nil
}

func (s *EnrollmentService) AllForAdmin(
	ctx context.Context,
	categoryID *int,
	mentorID *int,
	cursorRaw string,
	limitRaw string,
) ([]model.AdminEnrollmentItem, model.CursorMeta, error) {
	limit, err := helper.ParseLimit(limitRaw)
	if err != nil {
		return nil, model.CursorMeta{}, helper.NewValidationError(map[string]string{
			"limit": err.Error(),
		})
	}

	var (
		cursorTime *time.Time
		cursorID   *int
	)
	if cursorRaw != "" {
		t, id, err := helper.DecodeCursor(cursorRaw)
		if err != nil {
			return nil, model.CursorMeta{}, helper.BadRequest("INVALID_JSON", "cursor tidak valid")
		}
		cursorTime = &t
		cursorID = &id
	}

	rows, err := s.enrollRepo.FindAll(ctx, categoryID, mentorID, cursorTime, cursorID, limit+1)
	if err != nil {
		return nil, model.CursorMeta{}, helper.InternalError("gagal memuat seluruh pendaftaran")
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	var nextCursor *string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		encoded := helper.EncodeCursor(last.CreatedAt, last.ID)
		nextCursor = &encoded
	}

	return rows, model.CursorMeta{
		Limit:      limit,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *EnrollmentService) EnrollHandler(c *fiber.Ctx) error {
	var req model.CreateEnrollmentRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}

	userID := helper.GetUserID(c)
	res, err := s.Enroll(c.UserContext(), userID, req)
	if err != nil {
		return err
	}

	msg := "Pendaftaran mentor berhasil"
	if res.Redirected {
		msg = "Mentor pilihan penuh, Anda dialihkan ke mentor lain"
	}

	return c.Status(http.StatusCreated).JSON(model.SuccessResponse{
		Success: true,
		Message: msg,
		Data:    res,
	})
}

func (s *EnrollmentService) MineHandler(c *fiber.Ctx) error {
	userID := helper.GetUserID(c)
	items, err := s.Mine(c.UserContext(), userID)
	if err != nil {
		return err
	}

	return c.Status(http.StatusOK).JSON(model.SuccessResponse{
		Success: true,
		Data:    items,
	})
}

func (s *EnrollmentService) AdminListHandler(c *fiber.Ctx) error {
	var categoryID *int
	if rawCat := c.Query("category_id"); rawCat != "" {
		val, err := strconv.Atoi(rawCat)
		if err != nil || val <= 0 {
			return helper.NewValidationError(map[string]string{
				"category_id": "harus bilangan bulat positif",
			})
		}
		categoryID = &val
	}

	var mentorID *int
	if rawMentor := c.Query("mentor_id"); rawMentor != "" {
		val, err := strconv.Atoi(rawMentor)
		if err != nil || val <= 0 {
			return helper.NewValidationError(map[string]string{
				"mentor_id": "harus bilangan bulat positif",
			})
		}
		mentorID = &val
	}

	items, meta, err := s.AllForAdmin(
		c.UserContext(),
		categoryID,
		mentorID,
		c.Query("cursor"),
		c.Query("limit"),
	)
	if err != nil {
		return err
	}

	return c.Status(http.StatusOK).JSON(model.SuccessResponse{
		Success: true,
		Data:    items,
		Meta:    meta,
	})
}
