//go:build integration

package integration

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"mentora/app/model"
)

func TestListByCategory_Cursor(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Cursor Fixture")
	participant, _ := f.user(t, "Cursor Participant", "peserta")
	token := f.token(t, participant, "peserta")
	ids := make([]int, 0, 5)
	for i := range 5 {
		id, _ := f.mentor(t, fmt.Sprintf("Cursor Mentor %d", i), cat, 10)
		ids = append(ids, id)
	}
	hidden, _ := f.mentor(t, "Hidden Mentor", cat, 10)
	execSQL(t, f, "UPDATE mentors SET created_at='2025-01-01T00:00:00Z' WHERE category_id=$1", cat)
	execSQL(t, f, "UPDATE mentors SET is_active=false WHERE id=$1", hidden)
	slices.Reverse(ids)
	var got []int
	cursor := ""
	for page, size := range []int{2, 2, 1} {
		path := fmt.Sprintf("/categories/%d/mentors?limit=2&cursor=%s", cat, url.QueryEscape(cursor))
		r := f.send("GET", path, token, nil, "")
		r.expect(t, 200, "")
		rows := dataOf[[]model.MentorListItem](t, r)
		var envelope struct{ Meta model.CursorMeta }
		if err := json.Unmarshal(r.body, &envelope); err != nil {
			t.Fatal(err)
		}
		if len(rows) != size || envelope.Meta.Limit != 2 || envelope.Meta.HasMore != (page < 2) {
			t.Fatalf("page %d rows=%d meta=%+v", page, len(rows), envelope.Meta)
		}
		for _, row := range rows {
			got = append(got, row.ID)
			if row.RemainingQuota != 10 {
				t.Fatalf("wrong remaining quota: %+v", row)
			}
		}
		if page < 2 {
			if envelope.Meta.NextCursor == nil || *envelope.Meta.NextCursor == "" {
				t.Fatal("missing continuation")
			}
			cursor = *envelope.Meta.NextCursor
		} else if envelope.Meta.NextCursor != nil {
			t.Fatal("last page exposed a cursor")
		}
	}
	if !slices.Equal(got, ids) {
		t.Fatalf("pages = %v, want %v", got, ids)
	}
}
func TestListByCategory_CSV(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "CSV Fixture")
	id, _ := f.user(t, "CSV Participant", "peserta")
	token := f.token(t, id, "peserta")
	f.mentor(t, "CSV Mentor One", cat, 10)
	f.mentor(t, "CSV Mentor Two", cat, 10)
	r := f.send("GET", fmt.Sprintf("/categories/%d/mentors?limit=1", cat), token, nil, "text/csv")
	r.expect(t, 200, "")
	if !strings.HasPrefix(r.header.Get("Content-Type"), "text/csv") ||
		!strings.Contains(r.header.Get("Content-Disposition"), fmt.Sprintf("mentors-category-%d.csv", cat)) ||
		r.header.Get("X-Next-Cursor") == "" {
		t.Fatalf("invalid CSV response headers: %v", r.header)
	}
	rows, err := csv.NewReader(strings.NewReader(string(r.body))).ReadAll()
	want := []string{"id", "name", "bio", "quota", "enrolled_count", "remaining_quota"}
	if err != nil || len(rows) != 2 || !slices.Equal(rows[0], want) {
		t.Fatalf("CSV = %v (%v)", rows, err)
	}
}
func TestListByCategory_CSVInjectionPrevented(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Formula Fixture")
	id, _ := f.user(t, "Formula Participant", "peserta")
	f.mentor(t, "=cmd", cat, 10)
	r := f.send("GET", fmt.Sprintf("/categories/%d/mentors", cat), f.token(t, id, "peserta"), nil, "text/csv")
	r.expect(t, 200, "")
	rows, err := csv.NewReader(strings.NewReader(string(r.body))).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][1] != "'=cmd" {
		t.Fatalf("formula cell was not escaped: %v (%v)", rows, err)
	}
}
