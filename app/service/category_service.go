package service

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

// CategoryStore adalah kontrak repository yang dipakai service. Membuka
// jalan untuk fake repo di component test (Push 11).
type CategoryStore interface {
	Create(ctx context.Context, name, description string) (*model.Category, error)
	FindByID(ctx context.Context, id int) (*model.Category, error)
	List(ctx context.Context) ([]model.Category, error)
	Update(ctx context.Context, id int, name, description string) (*model.Category, error)
	Delete(ctx context.Context, id int) error
}

type CategoryService struct {
	cats CategoryStore
}

func NewCategoryService(cats CategoryStore) *CategoryService {
	return &CategoryService{cats: cats}
}

// -----------------------------------------------------------------------------
// Service methods
// -----------------------------------------------------------------------------

func (s *CategoryService) Create(ctx context.Context, req model.CreateCategoryRequest) (*model.Category, error) {
	name := strings.TrimSpace(req.Name)
	desc := strings.TrimSpace(req.Description)

	c, err := s.cats.Create(ctx, name, desc)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, helper.NewError(fiber.StatusConflict, "CATEGORY_NAME_TAKEN", "nama kategori sudah dipakai")
		}
		return nil, err
	}
	return c, nil
}

func (s *CategoryService) List(ctx context.Context) ([]model.Category, error) {
	return s.cats.List(ctx)
}

func (s *CategoryService) Detail(ctx context.Context, id int) (*model.Category, error) {
	c, err := s.cats.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, helper.NewError(fiber.StatusNotFound, "CATEGORY_NOT_FOUND", "kategori tidak ditemukan")
		}
		return nil, err
	}
	return c, nil
}

func (s *CategoryService) Update(ctx context.Context, id int, req model.UpdateCategoryRequest) (*model.Category, error) {
	name := strings.TrimSpace(req.Name)
	desc := strings.TrimSpace(req.Description)

	c, err := s.cats.Update(ctx, id, name, desc)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, helper.NewError(fiber.StatusNotFound, "CATEGORY_NOT_FOUND", "kategori tidak ditemukan")
		}
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, helper.NewError(fiber.StatusConflict, "CATEGORY_NAME_TAKEN", "nama kategori sudah dipakai")
		}
		return nil, err
	}
	return c, nil
}

func (s *CategoryService) Delete(ctx context.Context, id int) error {
	err := s.cats.Delete(ctx, id)
	if err == nil {
		return nil
	}
	if errors.Is(err, repository.ErrNotFound) {
		return helper.NewError(fiber.StatusNotFound, "CATEGORY_NOT_FOUND", "kategori tidak ditemukan")
	}
	if errors.Is(err, repository.ErrInUse) {
		return helper.NewError(fiber.StatusConflict, "CATEGORY_IN_USE", "kategori masih dipakai oleh mentor atau pendaftaran")
	}
	return err
}

// -----------------------------------------------------------------------------
// Fiber handlers
// -----------------------------------------------------------------------------

func (s *CategoryService) CreateHandler(c *fiber.Ctx) error {
	var req model.CreateCategoryRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}
	cat, err := s.Create(c.UserContext(), req)
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusCreated, "kategori dibuat", cat)
}

func (s *CategoryService) ListHandler(c *fiber.Ctx) error {
	cats, err := s.List(c.UserContext())
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "", cats)
}

func (s *CategoryService) DetailHandler(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return err
	}
	cat, err := s.Detail(c.UserContext(), id)
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "", cat)
}

func (s *CategoryService) UpdateHandler(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return err
	}
	var req model.UpdateCategoryRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}
	cat, err := s.Update(c.UserContext(), id, req)
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "kategori diperbarui", cat)
}

func (s *CategoryService) DeleteHandler(c *fiber.Ctx) error {
	id, err := parseIDParam(c, "id")
	if err != nil {
		return err
	}
	if err := s.Delete(c.UserContext(), id); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// parseIDParam memulangkan 404 CATEGORY_NOT_FOUND untuk id non-integer
// atau <=0 agar selaras dengan perilaku "tidak ditemukan".
func parseIDParam(c *fiber.Ctx, name string) (int, error) {
	raw := c.Params(name)
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, helper.NewError(fiber.StatusNotFound, "CATEGORY_NOT_FOUND", "kategori tidak ditemukan")
	}
	return id, nil
}
