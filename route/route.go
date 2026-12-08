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
// Signature dipertahankan dari Push 2 agar route_test.go tidak rusak.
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
// Dipanggil terpisah dari Register agar rute Push 2 tetap kompatibel
// mundur dan main.go bisa merakit dependensi tambahan (PermissionSet,
// CategoryService) tanpa mengubah tanda tangan Register lama.
//
// Mapping izin paten (lihat MD Bagian I §2):
//   - GET  /categories        -> mentor:read     (admin + peserta)
//   - GET  /categories/:id    -> mentor:read     (admin + peserta)
//   - POST /categories        -> category:manage (admin)
//   - PUT  /categories/:id    -> category:manage (admin)
//   - DEL  /categories/:id    -> category:manage (admin)
//
// Mentor TIDAK memiliki mentor:read maupun category:manage, sehingga
// semua endpoint ini otomatis 403 bagi mentor — sesuai checklist Push 3.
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
