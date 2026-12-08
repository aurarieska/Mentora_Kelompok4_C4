package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type CategoryFinder interface {
	FindByID(ctx context.Context, id int) (*model.Category, error)
}

type ActiveMentorLister interface {
	ListActiveByCategory(ctx context.Context, categoryID int, cursorTime *time.Time, cursorID *int, limit int) ([]model.Mentor, error)
}

// MentorListService menangani GET /categories/:id/mentors (JSON + Cursor + CSV) pada Push 6.
type MentorListService struct {
	categories CategoryFinder
	mentors    ActiveMentorLister
}

func NewMentorListService(categories CategoryFinder, mentors ActiveMentorLister) *MentorListService {
	return &MentorListService{
		categories: categories,
		mentors:    mentors,
	}
}

// ListByCategory menjalankan logika pengambilan mentor aktif per kategori beserta metadata cursor.
func (s *MentorListService) ListByCategory(
	ctx context.Context,
	categoryID int,
	rawLimit string,
	rawCursor string,
) ([]model.MentorListItem, model.CursorMeta, string, error) {
	limit, err := helper.ParseLimit(rawLimit)
	if err != nil {
		return nil, model.CursorMeta{}, "", helper.NewValidationError(map[string]string{
			"limit": err.Error(),
		})
	}

	var cursorTimePtr *time.Time
	var cursorIDPtr *int
	if strings.TrimSpace(rawCursor) != "" {
		ct, cid, err := helper.DecodeCursor(rawCursor)
		if err != nil {
			return nil, model.CursorMeta{}, "", helper.NewValidationError(map[string]string{
				"cursor": "cursor tidak valid",
			})
		}
		cursorTimePtr = &ct
		cursorIDPtr = &cid
	}

	if _, err := s.categories.FindByID(ctx, categoryID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, model.CursorMeta{}, "", helper.NotFound("CATEGORY_NOT_FOUND", "kategori tidak ditemukan")
		}
		return nil, model.CursorMeta{}, "", err
	}

	rows, err := s.mentors.ListActiveByCategory(ctx, categoryID, cursorTimePtr, cursorIDPtr, limit+1)
	if err != nil {
		return nil, model.CursorMeta{}, "", err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	var nextCursor string
	var nextCursorPtr *string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextCursor = helper.EncodeCursor(last.CreatedAt, last.ID)
		nextCursorPtr = &nextCursor
	}

	items := make([]model.MentorListItem, 0, len(rows))
	for _, m := range rows {
		items = append(items, model.MentorListItem{
			ID:             m.ID,
			Name:           m.Name,
			Bio:            m.Bio,
			Quota:          m.Quota,
			EnrolledCount:  m.EnrolledCount,
			RemainingQuota: RemainingQuota(m.Quota, m.EnrolledCount),
		})
	}

	meta := model.CursorMeta{
		Limit:      limit,
		NextCursor: nextCursorPtr,
		HasMore:    hasMore,
	}
	return items, meta, nextCursor, nil
}

// ListByCategoryHandler → GET /categories/:id/mentors
func (s *MentorListService) ListByCategoryHandler(c *fiber.Ctx) error {
	format, err := helper.NegotiateFormat(c.Get("Accept"))
	if err != nil {
		return err
	}

	categoryID, err := parseIDParam(c, "id")
	if err != nil {
		return err
	}

	items, meta, nextCursor, err := s.ListByCategory(
		c.UserContext(),
		categoryID,
		c.Query("limit"),
		c.Query("cursor"),
	)
	if err != nil {
		return err
	}

	if format == helper.FormatCSV {
		csvBytes, err := WriteMentorsCSV(items)
		if err != nil {
			return err
		}
		c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
		c.Set(fiber.HeaderContentDisposition, fmt.Sprintf("attachment; filename=mentors-category-%d.csv", categoryID))
		if nextCursor != "" {
			c.Set("X-Next-Cursor", nextCursor)
		}
		return c.Status(fiber.StatusOK).Send(csvBytes)
	}

	return helper.SuccessWithMeta(c, fiber.StatusOK, "", items, meta)
}

// SanitizeCSVCell mencegah CSV injection dengan menambahkan awalan ' bila sel
// diawali karakter '=', '+', '-', atau '@' (MD §3.4 poin 4).
func SanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	trimmed := strings.TrimLeft(s, " \t\r\n")
	if trimmed != "" {
		switch trimmed[0] {
		case '=', '+', '-', '@':
			return "'" + s
		}
	}
	return s
}

// WriteMentorsCSV menyusun CSV dengan kolom paten:
// id,name,bio,quota,enrolled_count,remaining_quota
func WriteMentorsCSV(items []model.MentorListItem) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	if err := w.Write([]string{"id", "name", "bio", "quota", "enrolled_count", "remaining_quota"}); err != nil {
		return nil, err
	}

	for _, item := range items {
		record := []string{
			strconv.Itoa(item.ID),
			SanitizeCSVCell(item.Name),
			SanitizeCSVCell(item.Bio),
			strconv.Itoa(item.Quota),
			strconv.Itoa(item.EnrolledCount),
			strconv.Itoa(item.RemainingQuota),
		}
		if err := w.Write(record); err != nil {
			return nil, err
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
