package service

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type MentorFinder interface {
	FindByID(ctx context.Context, id int) (model.Mentor, error)
}

type MentorMenteesLister interface {
	ListMenteesByMentor(ctx context.Context, mentorID int) ([]model.MenteeItem, error)
}

// MentorMenteesService menangani GET /mentors/:id/mentees (Push 6, MD §4 row 16).
type MentorMenteesService struct {
	mentors MentorFinder
	mentees MentorMenteesLister
}

func NewMentorMenteesService(mentors MentorFinder, mentees MentorMenteesLister) *MentorMenteesService {
	return &MentorMenteesService{
		mentors: mentors,
		mentees: mentees,
	}
}

func (s *MentorMenteesService) ListMentees(
	ctx context.Context,
	jwtUserID int,
	jwtRole string,
	mentorID int,
) ([]model.MenteeItem, error) {
	m, err := s.mentors.FindByID(ctx, mentorID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
		}
		return nil, err
	}

	if !IsMentorOwner(jwtUserID, jwtRole, m.UserID) {
		return nil, helper.Forbidden("NOT_OWNER", "anda bukan pemilik mentor ini")
	}

	items, err := s.mentees.ListMenteesByMentor(ctx, mentorID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.MenteeItem{}
	}
	return items, nil
}

// MenteesHandler → GET /mentors/:id/mentees
func (s *MentorMenteesService) MenteesHandler(c *fiber.Ctx) error {
	mentorID, ok := parseMentorIDParam(c.Params("id"))
	if !ok {
		return helper.NotFound("MENTOR_NOT_FOUND", "mentor tidak ditemukan")
	}

	items, err := s.ListMentees(
		c.UserContext(),
		helper.GetUserID(c),
		helper.GetUserRole(c),
		mentorID,
	)
	if err != nil {
		return err
	}

	return helper.Success(c, fiber.StatusOK, "", items)
}
