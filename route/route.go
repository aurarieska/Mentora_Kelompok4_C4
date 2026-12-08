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

// Register mendaftarkan seluruh rute API v1.
//
// Push 4 menambahkan mentorSvc untuk /mentors/me, /mentors/:id, /mentors/:id/quota.
// Push 5 menambahkan adminMentorSvc + perms untuk /admin/mentors/* dengan
// middleware RequirePermission("mentor:manage") (MD §4 row 17–20).
//
// mentorSvc, adminMentorSvc, perms boleh nil pada test lama (Push 2) yang hanya
// menguji alur auth — handler terkait tidak akan dibind, tetapi Register tetap
// bekerja.
func Register(
	app *fiber.App,
	authSvc *service.AuthService,
	mentorSvc *service.MentorService,
	adminMentorSvc *service.AdminMentorService,
	perms *helper.PermissionSet,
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

	if mentorSvc != nil {
		// PATEN (MD §4 catatan routing): /mentors/me WAJIB didaftarkan SEBELUM
		// /mentors/:id karena Fiber mencocokkan rute pertama yang sesuai.
		mentors := api.Group("/mentors", requireAuth)
		mentors.Get("/me", mentorSvc.MeHandler)
		mentors.Get("/:id", mentorSvc.DetailHandler)
		mentors.Patch("/:id/quota", mentorSvc.UpdateQuotaHandler)
	}

	// Push 5 — Admin Mentor CRUD (MD §4 row 17–20).
	// Butuh izin "mentor:manage" (hanya admin). PermissionSet wajib tersedia;
	// bila perms nil (test lama) grup ini tidak dibind.
	if adminMentorSvc != nil && perms != nil {
		requireMentorManage := middleware.RequirePermission(perms, "mentor:manage")
		admin := api.Group("/admin", requireAuth, requireMentorManage)
		admin.Post("/mentors", adminMentorSvc.CreateHandler)
		admin.Get("/mentors", adminMentorSvc.ListHandler)
		admin.Patch("/mentors/:id", adminMentorSvc.UpdateHandler)
		admin.Delete("/mentors/:id", adminMentorSvc.DeleteHandler)
	}
}
