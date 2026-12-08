//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"mentora/app/model"
)

func (f *fixture) participant(t *testing.T, name string) (int, string) {
	t.Helper()
	id, _ := f.user(t, name, "peserta")
	return id, f.token(t, id, "peserta")
}
func (f *fixture) enroll(category, mentor int, token string) result {
	return f.send("POST", "/enrollments", token, model.CreateEnrollmentRequest{CategoryID: category, MentorID: mentor}, "")
}
func concurrentRequests(count int, request func(int) result) []result {
	start := make(chan struct{})
	collected := make([]result, count)
	var workers sync.WaitGroup
	for i := range count {
		workers.Go(func() {
			<-start
			collected[i] = request(i)
		})
	}
	close(start)
	workers.Wait()
	return collected
}
func countEnrollmentResults(t *testing.T, results []result, rejection string) (int, int) {
	t.Helper()
	successes, rejections := 0, 0
	for _, r := range results {
		if r.status == 201 {
			r.expect(t, 201, "")
			successes++
		} else {
			r.expect(t, 409, rejection)
			rejections++
		}
	}
	return successes, rejections
}
func assertCapacityRace(t *testing.T, quota, requests int) {
	t.Helper()
	f := newFixture(t)
	cat := f.category(t, "Capacity Fixture")
	mentor, _ := f.mentor(t, "Capacity Mentor", cat, quota)
	tokens := make([]string, requests)
	for i := range tokens {
		_, tokens[i] = f.participant(t, fmt.Sprintf("Capacity Participant %02d", i))
	}
	results := concurrentRequests(requests, func(i int) result { return f.enroll(cat, mentor, tokens[i]) })
	ok, full := countEnrollmentResults(t, results, "CATEGORY_FULL")
	rows := scalar[int](t, f, "SELECT count(*) FROM enrollments WHERE mentor_id=$1", mentor)
	events := scalar[int](t, f, "SELECT count(*) FROM outbox")
	if ok != quota || full != requests-quota || rows != quota || events != quota {
		t.Fatalf("capacity race: 201=%d CATEGORY_FULL=%d enrollments=%d outbox=%d; quota=%d requests=%d", ok, full, rows, events, quota, requests)
	}
	f.expectQuota(t, mentor, mentorQuota{Quota: quota, Version: 1, Enrolled: quota})
	t.Logf("201=%d 409 CATEGORY_FULL=%d enrolled_count=%d enrollments=%d outbox=%d", ok, full, quota, rows, events)
}
func TestEnroll_LastSlotRace(t *testing.T) { assertCapacityRace(t, 1, 10) }
func TestEnroll_Load50(t *testing.T)       { assertCapacityRace(t, 10, 50) }

func setupRedirect(t *testing.T, f *fixture, firstQuota, secondQuota int) (category, chosen, first, second int) {
	t.Helper()
	category = f.category(t, "Redirect Fixture")
	chosen, _ = f.mentor(t, "Requested Mentor", category, 1)
	first, _ = f.mentor(t, "First Alternative", category, firstQuota)
	second, _ = f.mentor(t, "Second Alternative", category, secondQuota)
	existing, _ := f.participant(t, "Existing Participant")
	f.seedEnrollment(t, existing, category, chosen)
	return
}
func assertRedirect(t *testing.T, firstQuota, secondQuota int, pickSecond bool) {
	t.Helper()
	f := newFixture(t)
	category, chosen, first, second := setupRedirect(t, f, firstQuota, secondQuota)
	_, token := f.participant(t, "Redirect Participant")
	r := f.enroll(category, chosen, token)
	r.expect(t, 201, "")
	assigned, quota := first, firstQuota
	if pickSecond {
		assigned, quota = second, secondQuota
	}
	data := dataOf[model.EnrollmentResult](t, r)
	if !data.Redirected || data.Mentor.ID != assigned || data.RequestedMentorID != chosen || data.Mentor.RemainingQuota != quota-1 {
		t.Fatalf("redirect result = %+v, want mentor %d", data, assigned)
	}
	if !scalar[bool](t, f, "SELECT redirected AND mentor_id=$2 AND requested_mentor_id=$3 FROM enrollments WHERE id=$1", data.EnrollmentID, assigned, chosen) {
		t.Fatal("persisted redirect differs")
	}
	f.expectQuota(t, assigned, mentorQuota{Quota: quota, Version: 1, Enrolled: 1})
}
func TestEnroll_RedirectsToMostRemaining(t *testing.T) { assertRedirect(t, 2, 5, true) }
func TestEnroll_RedirectsSmallestIdOnTie(t *testing.T) { assertRedirect(t, 5, 5, false) }

func TestEnroll_CategoryFull(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Full Category")
	first, _ := f.mentor(t, "First Full Mentor", cat, 1)
	other, _ := f.mentor(t, "Other Full Mentor", cat, 1)
	firstUser, _ := f.participant(t, "First Existing Participant")
	otherUser, _ := f.participant(t, "Other Existing Participant")
	f.seedEnrollment(t, firstUser, cat, first)
	f.seedEnrollment(t, otherUser, cat, other)
	rejected, token := f.participant(t, "Rejected Participant")
	f.enroll(cat, first, token).expect(t, 409, "CATEGORY_FULL")
	if scalar[int](t, f, "SELECT count(*) FROM enrollments WHERE participant_id=$1", rejected) != 0 || scalar[int](t, f, "SELECT count(*) FROM outbox") != 0 {
		t.Fatal("full category left enrollment or outbox data")
	}
}
func TestEnroll_NoActiveMentor(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Inactive Category")
	mentor, _ := f.mentor(t, "Inactive Mentor", cat, 10)
	execSQL(t, f, "UPDATE mentors SET is_active=false WHERE id=$1", mentor)
	_, token := f.participant(t, "Inactive Category Participant")
	f.enroll(cat, mentor, token).expect(t, 409, "NO_MENTOR_AVAILABLE")
	if scalar[int](t, f, "SELECT count(*) FROM outbox") != 0 {
		t.Fatal("rejection left outbox data")
	}
}
func TestEnroll_DuplicateInCategory(t *testing.T) {
	for _, parallel := range []bool{false, true} {
		t.Run(fmt.Sprintf("concurrent=%t", parallel), func(t *testing.T) {
			f := newFixture(t)
			cat := f.category(t, "Duplicate Category")
			mentor, _ := f.mentor(t, "Duplicate Mentor", cat, 10)
			participant, token := f.participant(t, "Duplicate Enrollment Participant")
			request := func(int) result { return f.enroll(cat, mentor, token) }
			var results []result
			if parallel {
				results = concurrentRequests(2, request)
			} else {
				results = []result{request(0), request(1)}
			}
			ok, duplicates := countEnrollmentResults(t, results, "ALREADY_ENROLLED_IN_CATEGORY")
			n := scalar[int](t, f, "SELECT count(*) FROM enrollments WHERE participant_id=$1 AND category_id=$2", participant, cat)
			if ok != 1 || duplicates != 1 || n != 1 || scalar[int](t, f, "SELECT count(*) FROM outbox") != 1 {
				t.Fatal("duplicate enrollment altered persistent state")
			}
		})
	}
}
func TestEnroll_WritesOutboxOnlyOnSuccess(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Outbox Category")
	mentor, _ := f.mentor(t, "Outbox Mentor", cat, 1)
	participant, token := f.participant(t, "Outbox Participant")
	r := f.enroll(cat, mentor, token)
	r.expect(t, 201, "")
	data := dataOf[model.EnrollmentResult](t, r)
	_, rejected := f.participant(t, "Outbox Rejected")
	f.enroll(cat, mentor, rejected).expect(t, 409, "CATEGORY_FULL")
	var eventType string
	var payload []byte
	if err := f.db.QueryRow(t.Context(), "SELECT event_type,payload FROM outbox WHERE published_at IS NULL").Scan(&eventType, &payload); err != nil {
		t.Fatal(err)
	}
	var event model.EnrollmentEvent
	err := json.Unmarshal(payload, &event)
	if err != nil || eventType != model.EventEnrollmentCreated || event.ParticipantID != participant || event.EnrollmentID != data.EnrollmentID || event.MentorID != mentor || event.CategoryID != cat {
		t.Fatalf("incorrect outbox event: %s %+v: %v", eventType, event, err)
	}
	if scalar[int](t, f, "SELECT count(*) FROM outbox") != 1 {
		t.Fatal("failed enrollment also created an event")
	}
}
func TestEnroll_QuotaLoweredDuringEnroll(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Quota Race Category")
	mentor, mentorToken := f.mentor(t, "Quota Race Mentor", cat, 6)
	for i := range 5 {
		participant, _ := f.participant(t, fmt.Sprintf("Quota Existing %d", i))
		f.seedEnrollment(t, participant, cat, mentor)
	}
	_, token := f.participant(t, "Quota Race Participant")
	responses := concurrentRequests(2, func(i int) result {
		if i == 0 {
			return f.changeQuota(mentor, mentorToken, 5, 1)
		}
		return f.enroll(cat, mentor, token)
	})
	if responses[0].status == 200 {
		responses[0].expect(t, 200, "")
		responses[1].expect(t, 409, "CATEGORY_FULL")
		f.expectQuota(t, mentor, mentorQuota{Quota: 5, Version: 2, Enrolled: 5})
	} else {
		responses[0].expect(t, 409, "QUOTA_BELOW_CURRENT")
		responses[1].expect(t, 201, "")
		f.expectQuota(t, mentor, mentorQuota{Quota: 6, Version: 1, Enrolled: 6})
	}
	q := f.quota(t, mentor)
	if q.Enrolled > q.Quota || scalar[int](t, f, "SELECT count(*) FROM enrollments WHERE mentor_id=$1", mentor) != q.Enrolled {
		t.Fatal("quota invariant violated")
	}
}
func TestEnrolledCountMatchesRows(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Counter Category")
	mentor, _ := f.mentor(t, "Counter Mentor", cat, 2)
	for i := range 3 {
		_, token := f.participant(t, fmt.Sprintf("Counter Participant %d", i))
		r := f.enroll(cat, mentor, token)
		if i < 2 {
			r.expect(t, 201, "")
		} else {
			r.expect(t, 409, "CATEGORY_FULL")
		}
	}
	if n := scalar[int](t, f, "SELECT count(*) FROM mentors m WHERE m.enrolled_count <> (SELECT count(*) FROM enrollments e WHERE e.mentor_id=m.id)"); n != 0 {
		t.Fatalf("%d mentor counters do not match enrollment rows", n)
	}
}
