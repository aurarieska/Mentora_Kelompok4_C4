//go:build integration

package integration

import (
	"fmt"
	"testing"

	"mentora/app/model"
)

func (f *fixture) adminToken(t *testing.T) string {
	t.Helper()
	id, _ := f.user(t, "Fixture Admin", "admin")
	return f.token(t, id, "admin")
}
func TestCreateMentor_OneTransaction(t *testing.T) {
	f := newFixture(t)
	token := f.adminToken(t)
	before := scalar[int](t, f, "SELECT count(*) FROM mentors")
	body := map[string]any{"name": "Test Mentor", "email": "new-mentor@fixture.test", "password": fixturePassword, "category_id": 999999, "role": "admin", "quota": 99, "version": 99, "enrolled_count": 99}
	f.send("POST", "/admin/mentors", token, body, "").expect(t, 404, "CATEGORY_NOT_FOUND")
	if users := scalar[int](t, f, "SELECT count(*) FROM users WHERE email=$1", body["email"]); users != 0 || scalar[int](t, f, "SELECT count(*) FROM mentors") != before {
		t.Fatal("failed creation changed the user or mentor table")
	}
	cat := f.category(t, "Create Mentor Fixture")
	body["category_id"] = cat
	r := f.send("POST", "/admin/mentors", token, body, "")
	r.expect(t, 201, "")
	mentor := dataOf[model.Mentor](t, r)
	if mentor.CategoryID != cat || !mentor.IsActive || mentor.Quota != 10 || mentor.Version != 1 || mentor.EnrolledCount != 0 {
		t.Fatalf("mentor defaults = %+v", mentor)
	}
	if role := scalar[string](t, f, "SELECT role FROM users WHERE id=$1", mentor.UserID); role != "mentor" {
		t.Fatalf("persisted role = %s", role)
	}
	f.send("POST", "/admin/mentors", token, body, "").expect(t, 409, "EMAIL_TAKEN")
}
func TestPatchMentor_ChangeCategory_HasMentees(t *testing.T) {
	f := newFixture(t)
	token := f.adminToken(t)
	cat := f.category(t, "Current Category")
	other := f.category(t, "Target Category")
	id, _ := f.mentor(t, "Assigned Mentor", cat, 10)
	participant, _ := f.user(t, "Assigned Participant", "peserta")
	f.seedEnrollment(t, participant, cat, id)
	path := fmt.Sprintf("/admin/mentors/%d", id)
	f.send("PATCH", path, token, map[string]int{"category_id": other}, "").expect(t, 409, "MENTOR_HAS_MENTEES")
	if got := scalar[int](t, f, "SELECT category_id FROM mentors WHERE id=$1", id); got != cat {
		t.Fatalf("stored category = %d, want %d", got, cat)
	}
	r := f.send("PATCH", path, token, map[string]any{"name": "Renamed Mentor", "is_active": false, "quota": 99, "version": 99}, "")
	r.expect(t, 200, "")
	mentor := dataOf[model.Mentor](t, r)
	if mentor.Name != "Renamed Mentor" || mentor.IsActive || mentor.Quota != 10 || mentor.Version != 1 || mentor.EnrolledCount != 1 {
		t.Fatalf("wrong patch result: %+v", mentor)
	}
}
func TestDeleteMentor_HasEnrollments(t *testing.T) {
	f := newFixture(t)
	token := f.adminToken(t)
	cat := f.category(t, "Delete Fixture")
	id, _ := f.mentor(t, "Mentor With Enrollment", cat, 10)
	user := scalar[int](t, f, "SELECT user_id FROM mentors WHERE id=$1", id)
	participant, _ := f.user(t, "Enrollment Participant", "peserta")
	f.seedEnrollment(t, participant, cat, id)
	f.send("DELETE", fmt.Sprintf("/admin/mentors/%d", id), token, nil, "").expect(t, 409, "MENTOR_HAS_ENROLLMENTS")
	if !scalar[bool](t, f, "SELECT EXISTS(SELECT 1 FROM mentors m JOIN users u ON u.id=m.user_id JOIN enrollments e ON e.mentor_id=m.id WHERE m.id=$1 AND u.id=$2 AND e.participant_id=$3)", id, user, participant) {
		t.Fatal("mentor, user, or enrollment was lost")
	}
}
