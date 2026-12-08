package route

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/app/service"
	"mentora/helper"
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

// Register memasang rute Push 1 (health) dan Push 2 (auth).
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

// RegisterCategoryRoutes memasang endpoint /categories (Push 3).
func RegisterCategoryRoutes(
	app *fiber.App,
	categorySvc *service.CategoryService,
	permSet *helper.PermissionSet,
	jwtSecret, jwtIssuer string,
) {
	api := app.Group("/api/v1")
	requireAuth := middleware.RequireAuth(jwtSecret, jwtIssuer)

	categories := api.Group("/categories", requireAuth)

	read := middleware.RequirePermission(permSet, "mentor:read")
	manage := middleware.RequirePermission(permSet, "category:manage")

	categories.Get("/", read, categorySvc.ListHandler)
	categories.Get("/:id", read, categorySvc.DetailHandler)
	categories.Post("/", manage, categorySvc.CreateHandler)
	categories.Put("/:id", manage, categorySvc.UpdateHandler)
	categories.Delete("/:id", manage, categorySvc.DeleteHandler)
}

// RegisterMentorRoutes memasang endpoint /mentors (Push 4).
// /mentors/me WAJIB didaftarkan sebelum /mentors/:id.
func RegisterMentorRoutes(
	app *fiber.App,
	mentorSvc *service.MentorService,
	permSet *helper.PermissionSet,
	jwtSecret, jwtIssuer string,
) {
	api := app.Group("/api/v1")
	requireAuth := middleware.RequireAuth(jwtSecret, jwtIssuer)

	mentors := api.Group("/mentors", requireAuth)

	read := middleware.RequirePermission(permSet, "mentor:read")
	quotaOwn := middleware.RequirePermission(permSet, "quota:update-own")

	mentors.Get("/me", quotaOwn, mentorSvc.MeHandler)
	mentors.Get("/:id", read, mentorSvc.DetailHandler)
	mentors.Patch("/:id/quota", quotaOwn, mentorSvc.UpdateQuotaHandler)
}
