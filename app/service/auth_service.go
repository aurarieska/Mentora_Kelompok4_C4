package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type UserStore interface {
	Create(ctx context.Context, name, email, role, passwordHash string) (*model.User, error)
	FindByEmail(ctx context.Context, email string) (*model.User, error)
	FindByID(ctx context.Context, id int) (*model.User, error)
}

type TokenStore interface {
	Create(ctx context.Context, userID int, tokenHash string, expiresAt time.Time) error
	RevokeIfActive(ctx context.Context, tokenHash string) (*model.RefreshToken, error)
	RevokeByHashAndUser(ctx context.Context, tokenHash string, userID int) error
}

type AuthConfig struct {
	JWTSecret        string
	JWTIssuer        string
	AccessTTLMinutes int
	RefreshTTLDays   int
}

type AuthService struct {
	users  UserStore
	tokens TokenStore
	cfg    AuthConfig
}

func NewAuthService(users UserStore, tokens TokenStore, cfg AuthConfig) *AuthService {
	if cfg.AccessTTLMinutes <= 0 {
		cfg.AccessTTLMinutes = 15
	}
	if cfg.RefreshTTLDays <= 0 {
		cfg.RefreshTTLDays = 7
	}
	return &AuthService{users: users, tokens: tokens, cfg: cfg}
}

func (s *AuthService) Register(ctx context.Context, req model.RegisterRequest) (*model.User, error) {
	hash, err := helper.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))
	name := strings.TrimSpace(req.Name)

	u, err := s.users.Create(ctx, name, email, "peserta", hash)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, helper.NewError(fiber.StatusConflict, "EMAIL_TAKEN", "email sudah terdaftar")
		}
		return nil, err
	}
	return u, nil
}

func (s *AuthService) Login(ctx context.Context, req model.LoginRequest) (*model.AuthTokens, error) {
	email := strings.TrimSpace(strings.ToLower(req.Email))
	u, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			helper.VerifyDummyPassword(req.Password)
			return nil, helper.NewError(fiber.StatusUnauthorized, "INVALID_CREDENTIALS", "email atau kata sandi salah")
		}
		return nil, err
	}

	if !u.IsActive || !helper.VerifyPassword(u.PasswordHash, req.Password) {
		return nil, helper.NewError(fiber.StatusUnauthorized, "INVALID_CREDENTIALS", "email atau kata sandi salah")
	}

	return s.issueTokens(ctx, u)
}

func (s *AuthService) Refresh(ctx context.Context, req model.RefreshRequest) (*model.AuthTokens, error) {
	hash := helper.HashToken(req.RefreshToken)
	rt, err := s.tokens.RevokeIfActive(ctx, hash)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, helper.NewError(fiber.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "refresh token tidak valid atau kedaluwarsa")
		}
		return nil, err
	}

	u, err := s.users.FindByID(ctx, rt.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, helper.NewError(fiber.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "refresh token tidak valid atau kedaluwarsa")
		}
		return nil, err
	}
	if !u.IsActive {
		return nil, helper.NewError(fiber.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "akun tidak aktif")
	}

	return s.issueTokens(ctx, u)
}

func (s *AuthService) Logout(ctx context.Context, userID int, req model.LogoutRequest) error {
	hash := helper.HashToken(req.RefreshToken)
	if err := s.tokens.RevokeByHashAndUser(ctx, hash, userID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.NewError(fiber.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "refresh token tidak valid atau sudah dicabut")
		}
		return err
	}
	return nil
}

func (s *AuthService) Me(ctx context.Context, userID int) (*model.User, error) {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, helper.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "pengguna tidak ditemukan")
		}
		return nil, err
	}
	return u, nil
}

func (s *AuthService) issueTokens(ctx context.Context, u *model.User) (*model.AuthTokens, error) {
	access, err := helper.GenerateAccessToken(u.ID, u.Role, s.cfg.JWTSecret, s.cfg.JWTIssuer, s.cfg.AccessTTLMinutes)
	if err != nil {
		return nil, err
	}

	plain, hash, err := helper.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	expiresAt := time.Now().Add(time.Duration(s.cfg.RefreshTTLDays) * 24 * time.Hour)
	if err := s.tokens.Create(ctx, u.ID, hash, expiresAt); err != nil {
		return nil, err
	}

	return &model.AuthTokens{
		AccessToken:  access,
		RefreshToken: plain,
		TokenType:    "Bearer",
		ExpiresIn:    s.cfg.AccessTTLMinutes * 60,
	}, nil
}

// @Summary     Registrasi peserta
// @Tags        auth
// @Accept      json
// @Produce     json
// @Param       body body model.RegisterRequest true "Data registrasi peserta"
// @Success     201 {object} model.SuccessResponse
// @Failure     400 {object} model.ErrorResponse
// @Failure     409 {object} model.ErrorResponse
// @Failure     422 {object} model.ErrorResponse
// @Router      /auth/register [post]
func (s *AuthService) RegisterHandler(c *fiber.Ctx) error {
	var req model.RegisterRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}
	u, err := s.Register(c.UserContext(), req)
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusCreated, "registrasi berhasil", u)
}

// @Summary     Login pengguna
// @Tags        auth
// @Accept      json
// @Produce     json
// @Param       body body model.LoginRequest true "Kredensial login"
// @Success     200 {object} model.SuccessResponse
// @Failure     400 {object} model.ErrorResponse
// @Failure     401 {object} model.ErrorResponse
// @Failure     429 {object} model.ErrorResponse
// @Router      /auth/login [post]
func (s *AuthService) LoginHandler(c *fiber.Ctx) error {
	var req model.LoginRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}
	tokens, err := s.Login(c.UserContext(), req)
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "login berhasil", tokens)
}

// @Summary     Rotasi refresh token
// @Tags        auth
// @Accept      json
// @Produce     json
// @Param       body body model.RefreshRequest true "Refresh token"
// @Success     200 {object} model.SuccessResponse
// @Failure     401 {object} model.ErrorResponse
// @Router      /auth/refresh [post]
func (s *AuthService) RefreshHandler(c *fiber.Ctx) error {
	var req model.RefreshRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}
	tokens, err := s.Refresh(c.UserContext(), req)
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "token diperbarui", tokens)
}

// @Summary     Logout pengguna
// @Tags        auth
// @Security    BearerAuth
// @Accept      json
// @Param       body body model.LogoutRequest true "Refresh token untuk dicabut"
// @Success     204
// @Failure     401 {object} model.ErrorResponse
// @Router      /auth/logout [post]
func (s *AuthService) LogoutHandler(c *fiber.Ctx) error {
	var req model.LogoutRequest
	if err := helper.ParseAndValidate(c, &req); err != nil {
		return err
	}
	if err := s.Logout(c.UserContext(), helper.GetUserID(c), req); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// @Summary     Profil pengguna saat ini
// @Tags        auth
// @Security    BearerAuth
// @Produce     json
// @Success     200 {object} model.SuccessResponse
// @Failure     401 {object} model.ErrorResponse
// @Router      /auth/me [get]
func (s *AuthService) MeHandler(c *fiber.Ctx) error {
	u, err := s.Me(c.UserContext(), helper.GetUserID(c))
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "", u)
}
