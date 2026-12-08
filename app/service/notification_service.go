package service

import (
	"context"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type NotificationService struct {
	notifRepo *repository.NotificationRepository
}

func NewNotificationService(notifRepo *repository.NotificationRepository) *NotificationService {
	return &NotificationService{notifRepo: notifRepo}
}

func (s *NotificationService) Mine(
	ctx context.Context,
	userID int,
	cursorRaw string,
	limitRaw string,
) ([]model.Notification, model.CursorMeta, error) {
	if limitRaw == "" {
		limitRaw = "20"
	}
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

	limit = min(limit, 20)
	rows, err := s.notifRepo.ListByUser(ctx, userID, cursorTime, cursorID, limit+1)
	if err != nil {
		return nil, model.CursorMeta{}, helper.InternalError("gagal memuat notifikasi")
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	var nextCursor *string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		encoded := helper.EncodeCursor(last.CreatedAt, int(last.ID))
		nextCursor = &encoded
	}

	return rows, model.CursorMeta{
		Limit:      limit,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *NotificationService) MineHandler(c *fiber.Ctx) error {
	userID := helper.GetUserID(c)
	items, meta, err := s.Mine(c.UserContext(), userID, c.Query("cursor"), c.Query("limit"))
	if err != nil {
		return err
	}

	return c.Status(http.StatusOK).JSON(model.SuccessResponse{
		Success: true,
		Data:    items,
		Meta:    meta,
	})
}
