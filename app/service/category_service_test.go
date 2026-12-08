package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type categoryComponentStore struct {
	category *model.Category
	inUse    bool
}

func (s *categoryComponentStore) Create(_ context.Context, name, description string) (*model.Category, error) {
	if s.category != nil && strings.EqualFold(s.category.Name, name) {
		return nil, repository.ErrDuplicate
	}
	s.category = &model.Category{ID: 1, Name: name, Description: description}
	return s.category, nil
}
func (s *categoryComponentStore) FindByID(_ context.Context, id int) (*model.Category, error) {
	if s.category == nil || s.category.ID != id {
		return nil, repository.ErrNotFound
	}
	return s.category, nil
}
func (s *categoryComponentStore) List(context.Context) ([]model.Category, error) {
	if s.category == nil {
		return []model.Category{}, nil
	}
	return []model.Category{*s.category}, nil
}
func (s *categoryComponentStore) Update(ctx context.Context, id int, name, description string) (*model.Category, error) {
	category, err := s.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	category.Name, category.Description = name, description
	return category, nil
}
func (s *categoryComponentStore) Delete(ctx context.Context, id int) error {
	if _, err := s.FindByID(ctx, id); err != nil {
		return err
	}
	if s.inUse {
		return repository.ErrInUse
	}
	s.category = nil
	return nil
}
func expectCategoryError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var typed *helper.AppError
	if !errors.As(err, &typed) || typed.Status != status || typed.Code != code {
		t.Fatalf("error = %v, want %d %s", err, status, code)
	}
}
func TestCategoryService_CRUDAndConflict(t *testing.T) {
	ctx := t.Context()
	repo := &categoryComponentStore{}
	svc := NewCategoryService(repo)
	created, err := svc.Create(ctx, model.CreateCategoryRequest{Name: "  Robotics  ", Description: "  Practice  "})
	if err != nil || created.Name != "Robotics" || created.Description != "Practice" {
		t.Fatalf("create category = %+v, %v", created, err)
	}
	_, err = svc.Create(ctx, model.CreateCategoryRequest{Name: "robotics"})
	expectCategoryError(t, err, 409, "CATEGORY_NAME_TAKEN")
	detail, err := svc.Detail(ctx, created.ID)
	if err != nil || *detail != *created {
		t.Fatalf("detail = %+v, %v", detail, err)
	}
	updated, err := svc.Update(ctx, created.ID, model.UpdateCategoryRequest{Name: "  Design  ", Description: " Revised "})
	if err != nil || updated.Name != "Design" || updated.Description != "Revised" {
		t.Fatalf("update category = %+v, %v", updated, err)
	}
	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "Design" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	repo.inUse = true
	expectCategoryError(t, svc.Delete(ctx, created.ID), 409, "CATEGORY_IN_USE")
	repo.inUse = false
	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Detail(ctx, created.ID)
	expectCategoryError(t, err, 404, "CATEGORY_NOT_FOUND")
}
