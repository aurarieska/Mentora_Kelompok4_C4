package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"

	"mentora/app/repository"
	"mentora/app/service"
	"mentora/config"
	"mentora/database"
	_ "mentora/docs"
	"mentora/helper"
	"mentora/route"
)

const (
	minJWTSecretLength = 32
	startupTimeout     = 5 * time.Second
	shutdownTimeout    = 10 * time.Second
)

// @title       Mentora API
// @version     1.0
// @description API pemilihan mentor lomba berbasis kuota dengan pengalihan otomatis.
// @BasePath    /api/v1
// @securityDefinitions.apikey BearerAuth
// @in          header
// @name        Authorization
func main() {
	if err := config.LoadEnv(); err != nil {
		fmt.Fprintln(os.Stderr, "load env failed:", err)
		os.Exit(1)
	}

	roleFlag := flag.String("role", config.GetEnv("APP_ROLE", "all"), "mode jalan: api, worker, atau all")
	flag.Parse()

	logger := config.NewLogger(config.GetEnv("LOG_LEVEL", "info"))
	if err := run(logger, strings.ToLower(strings.TrimSpace(*roleFlag))); err != nil {
		logger.Error("application stopped", "err", err)
		os.Exit(1)
	}
}

// run merakit dependensi dan menjalankan server API dan/atau worker sampai menerima SIGINT/SIGTERM.
func run(logger *slog.Logger, role string) error {
	switch role {
	case "api", "worker", "all":
	default:
		return fmt.Errorf("role tidak valid: %q (gunakan api, worker, atau all)", role)
	}

	jwtSecret := config.GetEnv("JWT_SECRET", "")
	if !utf8.ValidString(jwtSecret) || utf8.RuneCountInString(jwtSecret) < minJWTSecretLength {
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
	outboxRepo := repository.NewOutboxRepository(pool)
	notifRepo := repository.NewNotificationRepository(pool)
	txManager := repository.NewTxManager(pool)

	stopCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()
	workerDone := make(chan error, 1)
	runWorkers := role == "worker" || role == "all"
	queueConfig := config.LoadQueueConfig()
	if err := queueConfig.Validate(int(pool.Config().MaxConns)); err != nil {
		return err
	}
	if runWorkers {
		defer func() { cancelWorker(); <-workerDone }()
		go func() {
			defer close(workerDone)
			workerDone <- runWorker(workerCtx, logger, queueConfig, txManager, outboxRepo, notifRepo, userRepo)
		}()
	}

	runAPI := role == "api" || role == "all"
	errCh := make(chan error, 1)
	var app = config.NewApp(logger, config.GetEnv("ALLOWED_ORIGINS", "http://localhost:5173"))

	if runAPI {
		redisClient := redis.NewClient(&redis.Options{
			Addr:                  queueConfig.Redis.Addr,
			Password:              queueConfig.Redis.Password,
			DB:                    queueConfig.Redis.DB,
			MaxRetries:            -1,
			ContextTimeoutEnabled: true,
		})
		defer redisClient.Close()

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
		enrollmentSvc := service.NewEnrollmentService(txManager, userRepo, categoryRepo, mentorRepo, enrollRepo, outboxRepo)
		notificationSvc := service.NewNotificationService(notifRepo)

		route.Register(
			app,
			authSvc,
			categorySvc,
			mentorSvc,
			adminMentorSvc,
			mentorListSvc,
			mentorMenteesSvc,
			enrollmentSvc,
			notificationSvc,
			permSet,
			route.NewHealthHandler(pool.Ping, logger, func(ctx context.Context) error {
				return redisClient.Ping(ctx).Err()
			}),
			jwtSecret,
			jwtIssuer,
		)

		go func() {
			errCh <- app.Listen(":" + config.GetEnv("APP_PORT", "3000"))
		}()
	}

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("listen: %w", err)
		}
		return nil
	case err := <-workerDone:
		if err != nil {
			return fmt.Errorf("worker: %w", err)
		}
		return nil
	case <-stopCtx.Done():
		logger.Info("shutting down", "role", role)
		if runAPI {
			if err := app.ShutdownWithTimeout(shutdownTimeout); err != nil {
				return fmt.Errorf("shutdown server: %w", err)
			}
		}
		if runWorkers {
			cancelWorker()
			if err := <-workerDone; err != nil {
				return fmt.Errorf("worker stop: %w", err)
			}
		}
		return nil
	}
}
