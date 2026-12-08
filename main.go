package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mentora/app/repository"
	"mentora/app/service"
	"mentora/config"
	"mentora/database"
	"mentora/helper"
	"mentora/route"
)

const (
	minJWTSecretLength = 32
	startupTimeout     = 5 * time.Second
	shutdownTimeout    = 10 * time.Second
)

func main() {
	if err := config.LoadEnv(); err != nil {
		fmt.Fprintln(os.Stderr, "load env failed:", err)
		os.Exit(1)
	}

	logger := config.NewLogger(config.GetEnv("LOG_LEVEL", "info"))
	if err := run(logger); err != nil {
		logger.Error("application stopped", "err", err)
		os.Exit(1)
	}
}

// run merakit dependensi dan menjalankan server sampai menerima SIGINT/SIGTERM.
func run(logger *slog.Logger) error {
	jwtSecret := config.GetEnv("JWT_SECRET", "")
	if len(jwtSecret) < minJWTSecretLength {
		return errors.New("JWT_SECRET must be at least 32 characters")
	}
	jwtIssuer := config.GetEnv("JWT_ISSUER", "mentora")

	// Push 6: daftarkan validator range kuota (1..service.MaxQuota).
	if err := helper.RegisterIntRange("quota", 1, service.MaxQuota); err != nil {
		return fmt.Errorf("register quota validator: %w", err)
	}

	startCtx, cancelStart := context.WithTimeout(context.Background(), startupTimeout)
	defer cancelStart()

	pool, err := database.NewPool(startCtx)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	// --- Repositories --------------------------------------------------------
	userRepo := repository.NewUserRepository(pool)
	tokenRepo := repository.NewTokenRepository(pool)
	mentorRepo := repository.NewMentorRepository(pool)
	categoryRepo := repository.NewCategoryRepository(pool)
	roleRepo := repository.NewRoleRepository(pool)
	enrollRepo := repository.NewEnrollmentRepository(pool)
	txManager := repository.NewTxManager(pool)

	// --- RBAC: load PermissionSet sekali saat startup, fail closed (MD §2) ---
	permsMap, err := roleRepo.LoadPermissions(startCtx)
	if err != nil {
		return fmt.Errorf("load permissions: %w", err)
	}
	permSet := helper.NewPermissionSet(permsMap)
	logger.Info("permissions loaded", "roles", permSet.Roles())

	// --- Services ------------------------------------------------------------
	authSvc := service.NewAuthService(userRepo, tokenRepo, service.AuthConfig{
		JWTSecret:        jwtSecret,
		JWTIssuer:        jwtIssuer,
		AccessTTLMinutes: config.GetEnvInt("JWT_ACCESS_TTL_MINUTES", 15),
		RefreshTTLDays:   config.GetEnvInt("JWT_REFRESH_TTL_DAYS", 7),
	})
	categorySvc := service.NewCategoryService(categoryRepo)
	mentorSvc := service.NewMentorService(mentorRepo)
	adminMentorSvc := service.NewAdminMentorService(txManager, userRepo, categoryRepo, mentorRepo)
	mentorListSvc := service.NewMentorListService(categoryRepo, mentorRepo)
	mentorMenteesSvc := service.NewMentorMenteesService(mentorRepo, mentorRepo)
	enrollmentSvc := service.NewEnrollmentService(txManager, userRepo, categoryRepo, mentorRepo, enrollRepo)

	app := config.NewApp(logger, config.GetEnv("ALLOWED_ORIGINS", "http://localhost:5173"))
	route.Register(
		app,
		authSvc,
		categorySvc,
		mentorSvc,
		adminMentorSvc,
		mentorListSvc,
		mentorMenteesSvc,
		enrollmentSvc,
		permSet,
		route.NewHealthHandler(pool.Ping, logger),
		jwtSecret,
		jwtIssuer,
	)

	stopCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		errCh <- app.Listen(":" + config.GetEnv("APP_PORT", "3000"))
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("listen: %w", err)
		}
		return nil
	case <-stopCtx.Done():
		logger.Info("shutting down")
		if err := app.ShutdownWithTimeout(shutdownTimeout); err != nil {
			return fmt.Errorf("shutdown server: %w", err)
		}
		return nil
	}
}
