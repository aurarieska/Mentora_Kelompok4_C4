package route

import (
	"log/slog"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/swagger"
	"mentora/app/service"
	"mentora/middleware"
)

type Pinger = service.Pinger

// NewHealthHandler mempertahankan konstruktor handler untuk pemanggil route.
func NewHealthHandler(pingDB Pinger, logger *slog.Logger, redisPingers ...Pinger) fiber.Handler {
	return service.NewHealthHandler(pingDB, logger, redisPingers...)
}

// Register mendaftarkan seluruh rute API v1 (Push 1–8).
func Register(
	app *fiber.App,
	authSvc *service.AuthService,
	categorySvc *service.CategoryService,
	mentorSvc *service.MentorService,
	adminMentorSvc *service.AdminMentorService,
	mentorListSvc *service.MentorListService,
	mentorMenteesSvc *service.MentorMenteesService,
	enrollmentSvc *service.EnrollmentService,
	notificationSvc *service.NotificationService,
	perms *middleware.PermissionSet,
	healthHandler fiber.Handler,
	jwtSecret, jwtIssuer string,
) {
	if strings.EqualFold(os.Getenv("SWAGGER_ENABLED"), "true") {
		app.Get("/swagger/*", swagger.HandlerDefault)
	}
	api := app.Group("/api/v1")
	api.Get("/health", healthHandler)

	requireAuth := middleware.RequireAuth(jwtSecret, jwtIssuer)

	auth := api.Group("/auth")
	auth.Post("/register", authSvc.RegisterHandler)
	auth.Post("/login", middleware.LoginRateLimiter(), authSvc.LoginHandler)
	auth.Post("/refresh", authSvc.RefreshHandler)
	auth.Post("/logout", requireAuth, authSvc.LogoutHandler)
	auth.Get("/me", requireAuth, authSvc.MeHandler)

	// Push 3 & Push 6 — Categories + Mentor List per Kategori.
	if perms != nil && (categorySvc != nil || mentorListSvc != nil) {
		requireMentorRead := middleware.RequirePermission(perms, "mentor:read")
		requireCategoryManage := middleware.RequirePermission(perms, "category:manage")

		categories := api.Group("/categories", requireAuth)
		if categorySvc != nil {
			categories.Get("/", requireMentorRead, categorySvc.ListHandler)
			categories.Get("/:id", requireMentorRead, categorySvc.DetailHandler)
			categories.Post("/", requireCategoryManage, categorySvc.CreateHandler)
			categories.Put("/:id", requireCategoryManage, categorySvc.UpdateHandler)
			categories.Delete("/:id", requireCategoryManage, categorySvc.DeleteHandler)
		}
		if mentorListSvc != nil {
			categories.Get("/:id/mentors", requireMentorRead, mentorListSvc.ListByCategoryHandler)
		}
	}

	// Push 4 & Push 6 — Mentor profile, quota, dan daftar peserta bimbingan.
	if mentorSvc != nil || (mentorMenteesSvc != nil && perms != nil) {
		// PATEN (MD §4): /mentors/me WAJIB didaftarkan SEBELUM /mentors/:id.
		mentors := api.Group("/mentors", requireAuth)
		if mentorSvc != nil {
			mentors.Get("/me", middleware.RequireMentorProfilePermission(perms), mentorSvc.MeHandler)
			mentors.Get("/:id", middleware.RequirePermission(perms, "mentor:read"), mentorSvc.DetailHandler)
			mentors.Patch("/:id/quota", middleware.RequirePermission(perms, "quota:update-own"), mentorSvc.UpdateQuotaHandler)
		}
		if mentorMenteesSvc != nil && perms != nil {
			requireReadMentees := middleware.RequirePermission(perms, "enrollment:read-mentees")
			mentors.Get("/:id/mentees", requireReadMentees, mentorMenteesSvc.MenteesHandler)
		}
	}

	// Push 5 — Admin Mentor CRUD.
	if adminMentorSvc != nil && perms != nil {
		requireMentorManage := middleware.RequirePermission(perms, "mentor:manage")
		admin := api.Group("/admin", requireAuth, requireMentorManage)
		admin.Post("/mentors", adminMentorSvc.CreateHandler)
		admin.Get("/mentors", adminMentorSvc.ListHandler)
		admin.Patch("/mentors/:id", adminMentorSvc.UpdateHandler)
		admin.Delete("/mentors/:id", adminMentorSvc.DeleteHandler)
	}

	// Push 7 — Enrollment (peserta pilih mentor, lihat milik sendiri, admin lihat semua).
	if enrollmentSvc != nil && perms != nil {
		enrollments := api.Group("/enrollments", requireAuth)
		enrollments.Post("/", middleware.RequirePermission(perms, "enrollment:create"), enrollmentSvc.EnrollHandler)
		enrollments.Get("/mine", middleware.RequirePermission(perms, "enrollment:read-own"), enrollmentSvc.MineHandler)

		adminEnroll := api.Group("/admin/enrollments", requireAuth, middleware.RequirePermission(perms, "enrollment:read-all"))
		adminEnroll.Get("/", enrollmentSvc.AdminListHandler)
	}

	// Push 8 — Notifikasi milik pengguna.
	if notificationSvc != nil && perms != nil {
		notifications := api.Group("/notifications", requireAuth)
		notifications.Get("/mine", middleware.RequirePermission(perms, "notification:read-own"), notificationSvc.MineHandler)
	}
}
