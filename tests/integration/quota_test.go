//go:build integration

package integration

import (
	"fmt"
	"testing"
)

type mentorQuota struct {
	Quota    int
	Version  int
	Enrolled int
}

func (f *fixture) quota(t *testing.T, id int) mentorQuota {
	t.Helper()
	var q mentorQuota
	if err := f.db.QueryRow(t.Context(), "SELECT quota, version, enrolled_count FROM mentors WHERE id=$1", id).Scan(&q.Quota, &q.Version, &q.Enrolled); err != nil {
		t.Fatal(err)
	}
	return q
}
func (f *fixture) changeQuota(id int, token string, quota, version int) result {
	return f.send("PATCH", fmt.Sprintf("/mentors/%d/quota", id), token, map[string]int{"quota": quota, "version": version}, "")
}
func (f *fixture) expectQuota(t *testing.T, id int, want mentorQuota) {
	t.Helper()
	if got := f.quota(t, id); got != want {
		t.Fatalf("persisted quota/version/enrolled = %+v, want %+v", got, want)
	}
}
func TestUpdateQuota_Valid(t *testing.T) {
	f := newFixture(t)
	id, token := f.mentor(t, "Quota Mentor", f.category(t, "Quota Fixture"), 10)
	for version := 1; version <= 2; version++ {
		r := f.changeQuota(id, token, 8, version)
		r.expect(t, 200, "")
		body := dataOf[map[string]int](t, r)
		if body["quota"] != 8 || body["version"] != version+1 || body["enrolled_count"] != 0 {
			t.Fatal("incorrect quota response")
		}
		f.expectQuota(t, id, mentorQuota{Quota: 8, Version: version + 1})
	}
}
func TestUpdateQuota_AboveMax(t *testing.T) {
	f := newFixture(t)
	id, token := f.mentor(t, "Range Mentor", f.category(t, "Range Fixture"), 10)
	f.changeQuota(id, token, 11, 1).expect(t, 422, "VALIDATION_FAILED")
	f.expectQuota(t, id, mentorQuota{Quota: 10, Version: 1})
}
func TestUpdateQuota_BelowEnrolled(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Enrolled Fixture")
	id, token := f.mentor(t, "Enrolled Mentor", cat, 10)
	for i := range 6 {
		user, _ := f.user(t, fmt.Sprintf("Fixture Participant %d", i), "peserta")
		f.seedEnrollment(t, user, cat, id)
	}
	f.changeQuota(id, token, 4, 1).expect(t, 409, "QUOTA_BELOW_CURRENT")
	f.expectQuota(t, id, mentorQuota{Quota: 10, Version: 1, Enrolled: 6})
}
func TestUpdateQuota_VersionConflict(t *testing.T) {
	f := newFixture(t)
	id, token := f.mentor(t, "Lock Mentor", f.category(t, "Lock Fixture"), 10)
	f.changeQuota(id, token, 8, 1).expect(t, 200, "")
	f.changeQuota(id, token, 7, 1).expect(t, 409, "VERSION_CONFLICT")
	f.expectQuota(t, id, mentorQuota{Quota: 8, Version: 2})
}
func TestUpdateQuota_OtherMentor(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Ownership Fixture")
	_, token := f.mentor(t, "First Mentor", cat, 10)
	target, _ := f.mentor(t, "Other Mentor", cat, 10)
	f.changeQuota(target, token, 7, 1).expect(t, 403, "NOT_OWNER")
	f.expectQuota(t, target, mentorQuota{Quota: 10, Version: 1})
}
