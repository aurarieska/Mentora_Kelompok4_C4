package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type fakeMentorFinder struct {
	mentors map[int]model.Mentor
}

func (f *fakeMentorFinder) FindByID(_ context.Context, id int) (model.Mentor, error) {
	m, ok := f.mentors[id]
	if !ok {
		return model.Mentor{}, repository.ErrNotFound
	}
	return m, nil
}

type fakeMenteesLister struct {
	byMentor map[int][]model.MenteeItem
}

func (f *fakeMenteesLister) ListMenteesByMentor(_ context.Context, mentorID int) ([]model.MenteeItem, error) {
	return f.byMentor[mentorID], nil
}

func TestMentorMenteesService(t *testing.T) {
	ctx := context.Background()
	mentors := &fakeMentorFinder{
		mentors: map[int]model.Mentor{
			1: {ID: 1, UserID: 10, CategoryID: 1},
			2: {ID: 2, UserID: 20, CategoryID: 1},
		},
	}
	mentees := &fakeMenteesLister{
		byMentor: map[int][]model.MenteeItem{
			1: {
				{
					EnrollmentID:  101,
					ParticipantID: 50,
					Name:          "Peserta 001",
					Email:         "peserta001@mentora.test",
					CategoryID:    1,
					Redirected:    false,
					EnrolledAt:    time.Now(),
				},
			},
		},
	}

	svc := NewMentorMenteesService(mentors, mentees)

	// 1. Pemilik sah -> 200 daftar peserta
	items, err := svc.ListMentees(ctx, 10, RoleMentor, 1)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 1 || items[0].ParticipantID != 50 {
		t.Fatalf("unexpected mentees: %+v", items)
	}

	// 2. Mentor lain -> 403 NOT_OWNER
	_, err = svc.ListMentees(ctx, 20, RoleMentor, 1)
	var appErr *helper.AppError
	if !errors.As(err, &appErr) || appErr.Status != 403 || appErr.Code != "NOT_OWNER" {
		t.Fatalf("got err = %v, want 403 NOT_OWNER", err)
	}

	// 3. Mentor tidak ada -> 404 MENTOR_NOT_FOUND
	_, err = svc.ListMentees(ctx, 10, RoleMentor, 999)
	if !errors.As(err, &appErr) || appErr.Status != 404 || appErr.Code != "MENTOR_NOT_FOUND" {
		t.Fatalf("got err = %v, want 404 MENTOR_NOT_FOUND", err)
	}
}
