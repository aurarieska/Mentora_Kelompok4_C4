package service

import (
	"context"
	"testing"

	"mentora/app/model"
	"mentora/app/repository"
)

type fakeMentorQuotaStore struct {
	mentors map[int]*model.Mentor
}

func (f *fakeMentorQuotaStore) FindByID(_ context.Context, id int) (*model.Mentor, error) {
	m, ok := f.mentors[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	cp := *m
	return &cp, nil
}

func (f *fakeMentorQuotaStore) UpdateQuota(_ context.Context, mentorID, newQuota, expectedVersion int) (*model.Mentor, error) {
	m, ok := f.mentors[mentorID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	if m.Version != expectedVersion {
		return nil, repository.ErrVersionConflict
	}
	if newQuota < m.EnrolledCount {
		return nil, repository.ErrQuotaBelowCurrent
	}
	m.Quota = newQuota
	m.Version++
	cp := *m
	return &cp, nil
}

func ptrInt(v int) *int { return &v }

func TestMentorService_UpdateQuota(t *testing.T) {
	store := &fakeMentorQuotaStore{
		mentors: map[int]*model.Mentor{
			1: {ID: 1, UserID: 10, Quota: 10, EnrolledCount: 6, Version: 1, IsActive: true},
		},
	}
	svc := NewMentorService(store)
	ctx := context.Background()

	_, err := svc.UpdateQuota(ctx, 1, 10, model.UpdateQuotaRequest{Quota: ptrInt(11), Version: ptrInt(1)})
	assertStatusCode(t, err, 422, "VALIDATION_FAILED")

	_, err = svc.UpdateQuota(ctx, 99, 10, model.UpdateQuotaRequest{Quota: ptrInt(8), Version: ptrInt(1)})
	assertStatusCode(t, err, 404, "MENTOR_NOT_FOUND")

	_, err = svc.UpdateQuota(ctx, 1, 99, model.UpdateQuotaRequest{Quota: ptrInt(8), Version: ptrInt(1)})
	assertStatusCode(t, err, 403, "NOT_OWNER")

	_, err = svc.UpdateQuota(ctx, 1, 10, model.UpdateQuotaRequest{Quota: ptrInt(4), Version: ptrInt(1)})
	assertStatusCode(t, err, 409, "QUOTA_BELOW_CURRENT")

	updated, err := svc.UpdateQuota(ctx, 1, 10, model.UpdateQuotaRequest{Quota: ptrInt(6), Version: ptrInt(1)})
	if err != nil {
		t.Fatalf("equal quota should succeed: %v", err)
	}
	if updated.Version != 2 || updated.Quota != 6 {
		t.Fatalf("got quota=%d version=%d, want 6/2", updated.Quota, updated.Version)
	}

	_, err = svc.UpdateQuota(ctx, 1, 10, model.UpdateQuotaRequest{Quota: ptrInt(7), Version: ptrInt(1)})
	assertStatusCode(t, err, 409, "VERSION_CONFLICT")
}
