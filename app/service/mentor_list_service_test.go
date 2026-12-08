package service

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/config"
	"mentora/helper"
)

type fakeCategoryFinder struct {
	cats map[int]*model.Category
}

func (f *fakeCategoryFinder) FindByID(_ context.Context, id int) (*model.Category, error) {
	c, ok := f.cats[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return c, nil
}

type fakeActiveMentorLister struct {
	mentors []model.Mentor
}

func (f *fakeActiveMentorLister) ListActiveByCategory(
	_ context.Context,
	categoryID int,
	cursorTime *time.Time,
	cursorID *int,
	limit int,
) ([]model.Mentor, error) {
	out := make([]model.Mentor, 0)
	for _, m := range f.mentors {
		if m.CategoryID != categoryID || !m.IsActive {
			continue
		}
		if cursorTime != nil && cursorID != nil {
			before := m.CreatedAt.Before(*cursorTime) || (m.CreatedAt.Equal(*cursorTime) && m.ID < *cursorID)
			if !before {
				continue
			}
		}
		out = append(out, m)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func TestMentorListService_JSONCursorCSVAndSecurity(t *testing.T) {
	baseTime := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	cats := &fakeCategoryFinder{
		cats: map[int]*model.Category{
			1: {ID: 1, Name: "UI/UX"},
		},
	}
	// Urutan DESC: ID 3 -> ID 2 -> ID 1 (ID 4 nonaktif harus tersembunyi)
	lister := &fakeActiveMentorLister{
		mentors: []model.Mentor{
			{ID: 3, CategoryID: 1, Name: "=cmd", Bio: "+evil", Quota: 10, EnrolledCount: 3, IsActive: true, CreatedAt: baseTime.Add(2 * time.Minute)},
			{ID: 2, CategoryID: 1, Name: "Budi", Bio: "Normal", Quota: 5, EnrolledCount: 5, IsActive: true, CreatedAt: baseTime.Add(1 * time.Minute)},
			{ID: 1, CategoryID: 1, Name: "Rina", Bio: "@mention", Quota: 10, EnrolledCount: 0, IsActive: true, CreatedAt: baseTime},
			{ID: 4, CategoryID: 1, Name: "Nonaktif", Bio: "Hidden", Quota: 10, EnrolledCount: 0, IsActive: false, CreatedAt: baseTime.Add(3 * time.Minute)},
		},
	}

	svc := NewMentorListService(cats, lister)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	app := config.NewApp(logger, "http://localhost:5173")
	app.Get("/categories/:id/mentors", svc.ListByCategoryHandler)

	// 1. JSON dengan limit=2 -> halaman 1 berisi ID 3 & ID 2, has_more=true
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/categories/1/mentors?limit=2", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var page1 struct {
		Success bool                   `json:"success"`
		Data    []model.MentorListItem `json:"data"`
		Meta    model.CursorMeta       `json:"meta"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page1); err != nil {
		t.Fatal(err)
	}
	if len(page1.Data) != 2 || page1.Data[0].ID != 3 || page1.Data[1].ID != 2 {
		t.Fatalf("unexpected page1 data: %+v", page1.Data)
	}
	if page1.Data[0].RemainingQuota != 7 || page1.Data[1].RemainingQuota != 0 {
		t.Fatalf("unexpected remaining_quota: %+v", page1.Data)
	}
	if !page1.Meta.HasMore || page1.Meta.NextCursor == nil || *page1.Meta.NextCursor == "" || page1.Meta.Limit != 2 {
		t.Fatalf("unexpected meta: %+v", page1.Meta)
	}

	// 2. Halaman 2 pakai next_cursor -> berisi ID 1 saja, tidak overlap/skip, has_more=false
	resp2, err := app.Test(httptest.NewRequest(http.MethodGet, "/categories/1/mentors?limit=2&cursor="+*page1.Meta.NextCursor, nil))
	if err != nil {
		t.Fatal(err)
	}
	var page2 struct {
		Data []model.MentorListItem `json:"data"`
		Meta model.CursorMeta       `json:"meta"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&page2); err != nil {
		t.Fatal(err)
	}
	if len(page2.Data) != 1 || page2.Data[0].ID != 1 || page2.Meta.HasMore {
		t.Fatalf("unexpected page2: %+v", page2)
	}

	// 3. limit=101 -> di-clamp ke 100
	respClamp, err := app.Test(httptest.NewRequest(http.MethodGet, "/categories/1/mentors?limit=101", nil))
	if err != nil {
		t.Fatal(err)
	}
	var clampOut struct {
		Meta model.CursorMeta `json:"meta"`
	}
	if err := json.NewDecoder(respClamp.Body).Decode(&clampOut); err != nil {
		t.Fatal(err)
	}
	if clampOut.Meta.Limit != 100 {
		t.Fatalf("limit = %d, want clamped 100", clampOut.Meta.Limit)
	}

	// 4. Accept: text/csv -> header Content-Disposition, kolom benar, anti CSV injection
	reqCSV := httptest.NewRequest(http.MethodGet, "/categories/1/mentors", nil)
	reqCSV.Header.Set("Accept", "text/csv")
	respCSV, err := app.Test(reqCSV)
	if err != nil {
		t.Fatal(err)
	}
	if respCSV.StatusCode != http.StatusOK {
		t.Fatalf("csv status = %d, want 200", respCSV.StatusCode)
	}
	if disp := respCSV.Header.Get("Content-Disposition"); disp != "attachment; filename=mentors-category-1.csv" {
		t.Fatalf("Content-Disposition = %q", disp)
	}
	records, err := csv.NewReader(respCSV.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 4 {
		t.Fatalf("expected header + 3 active mentors, got %d rows", len(records))
	}
	if strings.Join(records[0], ",") != "id,name,bio,quota,enrolled_count,remaining_quota" {
		t.Fatalf("unexpected csv header: %v", records[0])
	}
	if records[1][1] != "'=cmd" || records[1][2] != "'+evil" || records[3][2] != "'@mention" {
		t.Fatalf("csv injection not escaped: %v", records)
	}

	// 5. Accept: application/xml -> 406 NOT_ACCEPTABLE
	reqXML := httptest.NewRequest(http.MethodGet, "/categories/1/mentors", nil)
	reqXML.Header.Set("Accept", "application/xml")
	respXML, err := app.Test(reqXML)
	if err != nil {
		t.Fatal(err)
	}
	if respXML.StatusCode != http.StatusNotAcceptable {
		t.Fatalf("xml status = %d, want 406", respXML.StatusCode)
	}

	// 6. Kategori tidak ada -> 404 CATEGORY_NOT_FOUND
	resp404, err := app.Test(httptest.NewRequest(http.MethodGet, "/categories/999/mentors", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("missing category status = %d, want 404", resp404.StatusCode)
	}
}

func TestSanitizeCSVCell(t *testing.T) {
	if got := SanitizeCSVCell("-danger"); got != "'-danger" {
		t.Fatalf("got %q, want '-danger", got)
	}
	if got := SanitizeCSVCell("Aman"); got != "Aman" {
		t.Fatalf("got %q, want Aman", got)
	}
	if got := helper.FormatCSV; got != "csv" {
		t.Fatalf("got %q", got)
	}
}
