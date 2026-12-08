package route

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/service"
	"mentora/middleware"
)

type Pinger func(ctx context.Context) error

// NewHealthHandler memeriksa koneksi PostgreSQL.
func NewHealthHandler(pingDB Pinger, logger *slog.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()

		if err := pingDB(ctx); err != nil {
			logger.Error("health check db failed", "err", err)
			return c.Status(fiber.StatusServiceUnavailable).JSON(model.ErrorResponse{
				Success:   false,
				Code:      "DB_DOWN",
				Message:   "database tidak dapat dihubungi",
				RequestID: c.GetRespHeader(fiber.HeaderXRequestID),
			})
		}

		return c.Status(fiber.StatusOK).JSON(model.SuccessResponse{
			Success: true,
			Data:    fiber.Map{"db": "ok"},
		})
	}
}

func Register(
	app *fiber.App,
	authSvc *service.AuthService,
	healthHandler fiber.Handler,
	jwtSecret, jwtIssuer string,
) {
	api := app.Group("/api/v1")
	api.Get("/health", healthHandler)

	requireAuth := middleware.RequireAuth(jwtSecret, jwtIssuer)

	auth := api.Group("/auth")
	auth.Post("/register", authSvc.RegisterHandler)
	auth.Post("/login", middleware.LoginRateLimiter(), authSvc.LoginHandler)
	auth.Post("/refresh", authSvc.RefreshHandler)
	auth.Post("/logout", requireAuth, authSvc.LogoutHandler)
	auth.Get("/me", requireAuth, authSvc.MeHandler)
}
