package main

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"

	"mentora/app/repository"
	"mentora/app/service"
	"mentora/config"
	"mentora/database"
	_ "mentora/docs"
	"mentora/helper"
	"mentora/middleware"
	"mentora/route"
)

// @title                      Mentora API
// @version                    1.0
// @description                API pemilihan mentor lomba berbasis kuota dengan pengalihan otomatis.
// @BasePath                   /api/v1
// @securityDefinitions.apikey BearerAuth
// @in                         header
// @name                       Authorization
func main() {
	role := flag.String("role", "api", "service role: api|worker|all")
	flag.Parse()

	if err := config.LoadEnv(); err != nil {
		os.Stderr.WriteString("load env failed: " + err.Error() + "\n")
		os.Exit(1)
	}

	logger := config.NewLogger(config.GetEnv("LOG_LEVEL", "info"))

	if *role != "api" && *role != "worker" && *role != "all" {
		logger.Error("invalid -role flag", "role", *role)
		os.Exit(1)
	}

	if err := helper.RegisterIntRange("quota", 1, service.MaxQuota); err != nil {
		logger.Error("register quota validator failed", "err", err)
		os.Exit(1)
	}

	jwtSecret := config.GetEnv("JWT_SECRET", "")
	if len(jwtSecret) < 32 {
		logger.Error("JWT_SECRET must be at least 32 characters")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := database.NewPool(ctx)
	if err != nil {
		logger.Error("connect db failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	redisAddr := config.GetEnv("REDIS_ADDR", "localhost:6379")
	redisPass := config.GetEnv("REDIS_PASSWORD", "")
	redisDB := config.GetEnvInt("REDIS_DB", 0)

	var app *fiber.App
	var rdb *redis.Client

	errCh := make(chan error, 2)

	if *role == "api" || *role == "all" {
		roleRepo := repository.NewRoleRepository(pool)
		permMap, err := roleRepo.LoadPermissions(ctx)
		if err != nil {
			logger.Error("load permissions failed", "err", err)
			os.Exit(1)
		}
		perms := helper.NewPermissionSet(permMap)

		rdb = redis.NewClient(&redis.Options{
			Addr:     redisAddr,
			Password: redisPass,
			DB:       redisDB,
		})
		defer rdb.Close()

		userRepo := repository.NewUserRepository(pool)
		tokenRepo := repository.NewTokenRepository(pool)
		mentorRepo := repository.NewMentorRepository(pool)

		authSvc := service.NewAuthService(userRepo, tokenRepo, service.AuthConfig{
			JWTSecret:        jwtSecret,
			JWTIssuer:        config.GetEnv("JWT_ISSUER", "mentora"),
			AccessTTLMinutes: config.GetEnvInt("JWT_ACCESS_TTL_MINUTES", 15),
			RefreshTTLDays:   config.GetEnvInt("JWT_REFRESH_TTL_DAYS", 7),
		})
		mentorSvc := service.NewMentorService(mentorRepo)

		app = config.NewApp(logger, config.GetEnv("ALLOWED_ORIGINS", "http://localhost:5173"))
		healthHandler := route.NewHealthHandler(
			func(c context.Context) error { return pool.Ping(c) },
			func(c context.Context) error { return rdb.Ping(c).Err() },
			logger,
		)
		swaggerEnabled := strings.EqualFold(config.GetEnv("SWAGGER_ENABLED", "false"), "true")
		route.Register(
			app,
			authSvc,
			mentorSvc,
			middleware.RequirePermission(perms, "quota:update-own"),
			healthHandler,
			jwtSecret,
			config.GetEnv("JWT_ISSUER", "mentora"),
			swaggerEnabled,
		)

		port := config.GetEnv("APP_PORT", "3000")
		go func() {
			errCh <- app.Listen(":" + port)
		}()
	}

	var workerCancel context.CancelFunc
	var workerWG sync.WaitGroup
	if *role == "worker" || *role == "all" {
		var workerCtx context.Context
		workerCtx, workerCancel = context.WithCancel(context.Background())
		redisOpt := config.NewAsynqRedisOpt(redisAddr, redisPass, redisDB)
		concurrency := config.GetEnvInt("WORKER_CONCURRENCY", 5)
		dbMaxConns := config.GetEnvInt("DB_MAX_CONNS", 10)

		workerWG.Add(1)
		go func() {
			defer workerWG.Done()
			if err := startWorker(workerCtx, logger, redisOpt, concurrency, dbMaxConns); err != nil {
				errCh <- err
			}
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("service failed", "err", err)
			if workerCancel != nil {
				workerCancel()
				workerWG.Wait()
			}
			os.Exit(1)
		}
	case sig := <-sigCh:
		logger.Info("shutting down", "signal", sig.String())
		if app != nil {
			if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
				logger.Error("server shutdown failed", "err", err)
			}
		}
		if workerCancel != nil {
			workerCancel()
			workerWG.Wait()
		}
	}
}
