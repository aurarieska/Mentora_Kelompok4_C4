package route

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/swagger"

	"mentora/app/model"
	"mentora/app/service"
	"mentora/middleware"
)

type Pinger func(ctx context.Context) error

// NewHealthHandler returns a readiness handler checking PostgreSQL and Redis.
// @Summary     Health check
// @Description Memeriksa koneksi PostgreSQL dan Redis
// @Tags        health
// @Produce     json
// @Success     200 {object} model.SuccessResponse
// @Failure     503 {object} model.ErrorResponse
// @Router      /health [get]
func NewHealthHandler(pingDB, pingRedis Pinger, logger *slog.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()

		if err := pingDB(ctx); err != nil {
			logger.Error("health check db failed", "err", err)
			return c.Status(fiber.StatusServiceUnavailable).JSON(model.ErrorResponse{
				Success: false,
				Code:    "DB_DOWN",
			})
		}

		if err := pingRedis(ctx); err != nil {
			logger.Error("health check redis failed", "err", err)
			return c.Status(fiber.StatusServiceUnavailable).JSON(model.ErrorResponse{
				Success: false,
				Code:    "REDIS_DOWN",
			})
		}

		return c.Status(fiber.StatusOK).JSON(model.SuccessResponse{
			Success: true,
			Data:    fiber.Map{"db": "ok", "redis": "ok"},
		})
	}
}

func Register(
	app *fiber.App,
	authSvc *service.AuthService,
	mentorSvc *service.MentorService,
	quotaPerm fiber.Handler,
	healthHandler fiber.Handler,
	jwtSecret, jwtIssuer string,
	swaggerEnabled bool,
) {
	if swaggerEnabled {
		app.Get("/swagger/*", swagger.HandlerDefault)
	}

	api := app.Group("/api/v1")
	api.Get("/health", healthHandler)

	auth := api.Group("/auth")
	auth.Post("/register", authSvc.RegisterHandler)
	auth.Post("/login", middleware.LoginRateLimiter(), authSvc.LoginHandler)
	auth.Post("/refresh", authSvc.RefreshHandler)

	protectedAuth := auth.Group("", middleware.RequireAuth(jwtSecret, jwtIssuer))
	protectedAuth.Post("/logout", authSvc.LogoutHandler)
	protectedAuth.Get("/me", authSvc.MeHandler)

	if mentorSvc != nil && quotaPerm != nil {
		mentors := api.Group("/mentors", middleware.RequireAuth(jwtSecret, jwtIssuer))
		mentors.Patch("/:id/quota", quotaPerm, mentorSvc.UpdateQuotaHandler)
	}
}
