//go:build integration

package integration

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
)

func TestAudit_ReadEndpointsAndSwagger(t *testing.T) {
	t.Setenv("SWAGGER_ENABLED", "true")
	f := newFixture(t)
	cat := f.category(t, "Audit Category")
	mentor, mentorToken := f.mentor(t, "Audit Mentor", cat, 2)
	otherMentor, otherToken := f.mentor(t, "Audit Other Mentor", cat, 3)
	user, userToken := f.participant(t, "Audit Participant")
	admin := f.adminToken(t)
	enroll := f.enroll(cat, mentor, userToken)
	enroll.expect(t, 201, "")
	enrollment := dataOf[model.EnrollmentResult](t, enroll)

	t.Run("auth-me", func(t *testing.T) {
		f.send("GET", "/auth/me", "", nil, "").expect(t, 401, "UNAUTHORIZED")
		r := f.send("GET", "/auth/me", userToken, nil, "")
		r.expect(t, 200, "")
		profile := dataOf[model.User](t, r)
		if profile.ID != user || profile.Role != "peserta" || strings.Contains(string(r.body), "password_hash") {
			t.Fatal("unexpected profile fields")
		}
	})
	t.Run("category-detail", func(t *testing.T) {
		r := f.send("GET", fmt.Sprintf("/categories/%d", cat), userToken, nil, "")
		r.expect(t, 200, "")
		if dataOf[model.Category](t, r).ID != cat {
			t.Fatal("wrong category")
		}
		f.send("GET", fmt.Sprintf("/categories/%d", cat), mentorToken, nil, "").expect(t, 403, "FORBIDDEN")
		f.send("GET", "/categories/999999", userToken, nil, "").expect(t, 404, "CATEGORY_NOT_FOUND")
	})
	t.Run("mentor-me", func(t *testing.T) {
		r := f.send("GET", "/mentors/me", mentorToken, nil, "")
		r.expect(t, 200, "")
		p := dataOf[model.Mentor](t, r)
		if p.ID != mentor || p.Quota != 2 || p.Version != 1 || p.EnrolledCount != 1 {
			t.Fatal("own mentor profile or enrollment version is incorrect")
		}
		f.send("GET", "/mentors/me", userToken, nil, "").expect(t, 404, "MENTOR_NOT_FOUND")
	})
	t.Run("mentor-detail", func(t *testing.T) {
		path := fmt.Sprintf("/mentors/%d", mentor)
		r := f.send("GET", path, userToken, nil, "")
		r.expect(t, 200, "")
		if dataOf[model.Mentor](t, r).ID != mentor {
			t.Fatal("wrong mentor")
		}
		f.send("GET", path, mentorToken, nil, "").expect(t, 403, "FORBIDDEN")
		execSQL(t, f, "UPDATE mentors SET is_active=false WHERE id=$1", otherMentor)
		f.send("GET", fmt.Sprintf("/mentors/%d", otherMentor), userToken, nil, "").expect(t, 404, "MENTOR_NOT_FOUND")
	})
	t.Run("mentees", func(t *testing.T) {
		path := fmt.Sprintf("/mentors/%d/mentees", mentor)
		r := f.send("GET", path, mentorToken, nil, "")
		r.expect(t, 200, "")
		notes := dataOf[[]model.MenteeItem](t, r)
		if len(notes) != 1 {
			t.Fatal("expected one owned mentee")
		}
		f.send("GET", path, otherToken, nil, "").expect(t, 403, "NOT_OWNER")
		f.send("GET", path, admin, nil, "").expect(t, 403, "FORBIDDEN")
	})
	t.Run("admin-mentor-list", func(t *testing.T) {
		path := fmt.Sprintf("/admin/mentors?category_id=%d&limit=1&sort=name", cat)
		one := f.send("GET", path, admin, nil, "")
		one.expect(t, 200, "")
		page := dataOf[struct{ Items []model.Mentor }](t, one)
		if len(page.Items) != 1 {
			t.Fatal("invalid admin page size")
		}
		f.send("GET", path, mentorToken, nil, "").expect(t, 403, "FORBIDDEN")
		f.send("GET", path+"&cursor=bad", admin, nil, "").expect(t, 400, "INVALID_JSON")
	})
	t.Run("enrollment-mine", func(t *testing.T) {
		r := f.send("GET", "/enrollments/mine", userToken, nil, "")
		r.expect(t, 200, "")
		rows := dataOf[[]model.MyEnrollmentItem](t, r)
		if len(rows) != 1 || rows[0].ID != enrollment.EnrollmentID {
			t.Fatal("enrollment ownership result mismatch")
		}
		_, outsider := f.participant(t, "Audit Outsider")
		r = f.send("GET", "/enrollments/mine", outsider, nil, "")
		r.expect(t, 200, "")
		if len(dataOf[[]model.MyEnrollmentItem](t, r)) != 0 {
			t.Fatal("foreign enrollment leaked")
		}
		f.send("GET", "/enrollments/mine", "", nil, "").expect(t, 401, "UNAUTHORIZED")
	})
	t.Run("admin-enrollment-list", func(t *testing.T) {
		path := fmt.Sprintf("/admin/enrollments?category_id=%d&mentor_id=%d&limit=1", cat, mentor)
		r := f.send("GET", path, admin, nil, "")
		r.expect(t, 200, "")
		rows := dataOf[[]model.AdminEnrollmentItem](t, r)
		if len(rows) != 1 || rows[0].ID != enrollment.EnrollmentID || rows[0].ParticipantID != user {
			t.Fatal("admin enrollment filters failed")
		}
		f.send("GET", path, userToken, nil, "").expect(t, 403, "FORBIDDEN")
		f.send("GET", path+"&cursor=bad", admin, nil, "").expect(t, 400, "INVALID_JSON")
	})
	t.Run("notifications-no-auth", func(t *testing.T) {
		f.send("GET", "/notifications/mine", "", nil, "").expect(t, 401, "UNAUTHORIZED")
		f.send("GET", "/notifications/mine", admin, nil, "").expect(t, 403, "FORBIDDEN")
	})
	t.Run("swagger", func(t *testing.T) {
		for _, path := range []string{"/swagger/index.html", "/swagger/doc.json"} {
			resp, err := f.app.Test(httptest.NewRequest("GET", path, nil))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Fatalf("%s: status %d", path, resp.StatusCode)
			}
		}
		t.Setenv("SWAGGER_ENABLED", "false")
		disabled := newFixture(t)
		resp, err := disabled.app.Test(httptest.NewRequest("GET", "/swagger/index.html", nil))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Fatalf("disabled Swagger: %d", resp.StatusCode)
		}
	})
}

func TestAudit_EnrollmentRetriesSerializationFailure(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Retry Category")
	mentor, _ := f.mentor(t, "Retry Mentor", cat, 1)
	_, token := f.participant(t, "Retry Participant")
	_, err := f.db.Exec(t.Context(), "CREATE SEQUENCE audit_retry; CREATE FUNCTION audit_force_retry() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF nextval('audit_retry') = 1 THEN RAISE EXCEPTION 'test serialization conflict' USING ERRCODE = '40001'; END IF; RETURN NEW; END $$; CREATE TRIGGER audit_retry_before_update BEFORE UPDATE OF enrolled_count ON mentors FOR EACH ROW EXECUTE FUNCTION audit_force_retry();", pgx.QueryExecModeSimpleProtocol)
	if err != nil {
		t.Fatal(err)
	}
	f.enroll(cat, mentor, token).expect(t, 201, "")
	if attempts := scalar[int64](t, f, "SELECT last_value FROM audit_retry"); attempts != 2 {
		t.Fatalf("expected one retry, got %d attempts", attempts)
	}
	f.expectQuota(t, mentor, mentorQuota{Quota: 1, Version: 1, Enrolled: 1})
	if scalar[int](t, f, "SELECT count(*) FROM outbox") != 1 {
		t.Fatal("retry created duplicate events")
	}
}

func TestAudit_CategoryChangeCannotRaceEnrollment(t *testing.T) {
	f := newFixture(t)
	source := f.category(t, "Audit Source Category")
	target := f.category(t, "Audit Target Category")
	mentor, _ := f.mentor(t, "Audit Moving Mentor", source, 2)
	user, _ := f.participant(t, "Audit Racing Participant")
	admin := f.adminToken(t)
	tx, err := f.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err = tx.Exec(t.Context(), "UPDATE mentors SET enrolled_count=1 WHERE id=$1", mentor); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(t.Context(), "INSERT INTO enrollments(participant_id,category_id,mentor_id,requested_mentor_id) VALUES($1,$2,$3,$3)", user, source, mentor); err != nil {
		t.Fatal(err)
	}
	done := make(chan result, 1)
	go func() {
		done <- f.send("PATCH", fmt.Sprintf("/admin/mentors/%d", mentor), admin, map[string]int{"category_id": target}, "")
	}()
	deadline := time.Now().Add(5 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		if scalar[bool](t, f, "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%UPDATE mentors%SET bio%')") {
			waiting = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if !waiting {
		t.Fatal("category UPDATE never reached the lock held by enrollment")
	}
	r.expect(t, 409, "MENTOR_HAS_MENTEES")
	if scalar[int](t, f, "SELECT category_id FROM mentors WHERE id=$1", mentor) != source {
		t.Fatal("enrolled mentor moved category")
	}
}
