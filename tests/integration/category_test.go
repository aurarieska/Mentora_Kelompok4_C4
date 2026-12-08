//go:build integration

package integration

import (
	"fmt"
	"testing"

	"mentora/app/model"
)

func TestCategory_CRUDAndRBAC(t *testing.T) {
	f := newFixture(t)
	admin, _ := f.user(t, "Category Admin", "admin")
	participant, _ := f.user(t, "Category Participant", "peserta")
	staff, player := f.token(t, admin, "admin"), f.token(t, participant, "peserta")
	body := model.CreateCategoryRequest{Name: "Category Fixture", Description: "Initial"}
	f.send("POST", "/categories", player, body, "").expect(t, 403, "FORBIDDEN")
	r := f.send("POST", "/categories", staff, body, "")
	r.expect(t, 201, "")
	item := dataOf[model.Category](t, r)
	path := fmt.Sprintf("/categories/%d", item.ID)
	f.send("GET", "/categories", "", nil, "").expect(t, 401, "UNAUTHORIZED")
	list := f.send("GET", "/categories", player, nil, "")
	list.expect(t, 200, "")
	found := false
	for _, row := range dataOf[[]model.Category](t, list) {
		found = found || row.ID == item.ID
	}
	if !found {
		t.Fatal("created category missing from list")
	}
	f.send("GET", path, player, nil, "").expect(t, 200, "")
	f.send("POST", "/categories", staff, model.CreateCategoryRequest{Name: "cAtEgOrY fIxTuRe"}, "").expect(t, 409, "CATEGORY_NAME_TAKEN")
	update := f.send("PUT", path, staff, model.UpdateCategoryRequest{Name: "Renamed Fixture", Description: "Updated"}, "")
	update.expect(t, 200, "")
	if got := dataOf[model.Category](t, update); got.Name != "Renamed Fixture" || got.Description != "Updated" {
		t.Fatalf("wrong update: %+v", got)
	}
	mentor, _ := f.mentor(t, "Category Mentor", item.ID, 10)
	f.send("DELETE", path, staff, nil, "").expect(t, 409, "CATEGORY_IN_USE")
	if n := scalar[int](t, f, "SELECT count(*) FROM categories WHERE id=$1", item.ID); n != 1 {
		t.Fatal("referenced category was deleted")
	}
	f.send("DELETE", fmt.Sprintf("/admin/mentors/%d", mentor), staff, nil, "").expect(t, 204, "")
	f.send("DELETE", path, staff, nil, "").expect(t, 204, "")
	f.send("GET", path, player, nil, "").expect(t, 404, "CATEGORY_NOT_FOUND")
}
