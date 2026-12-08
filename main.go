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
// Dipisah dari main agar defer (pool.Close) tetap jalan saat terjadi error.
func run(logger *slog.Logger) error {
	jwtSecret := config.GetEnv("JWT_SECRET", "")
	if len(jwtSecret) < minJWTSecretLength {
		return errors.New("JWT_SECRET must be at least 32 characters")
	}
	jwtIssuer := config.GetEnv("JWT_ISSUER", "mentora")

	startCtx, cancelStart := context.WithTimeout(context.Background(), startupTimeout)
	defer cancelStart()

	pool, err := database.NewPool(startCtx)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	// --- Push 4: instantiasi TxManager & MentorRepository ---------------------
	// TxManager dipakai mulai Push 5 (admin create mentor dalam satu tx) dan
	// Push 7 (enrollment transactional). Diinstansiasi di sini agar perakitan
	// dependensi terpusat di main.go (MD §7 "Perakitan dependensi hanya di main.go").
	userRepo := repository.NewUserRepository(pool)
	tokenRepo := repository.NewTokenRepository(pool)
	mentorRepo := repository.NewMentorRepository(pool)
	_ = repository.NewTxManager(pool) // wiring untuk Push 5/7

	authSvc := service.NewAuthService(userRepo, tokenRepo, service.AuthConfig{
		JWTSecret:        jwtSecret,
		JWTIssuer:        jwtIssuer,
		AccessTTLMinutes: config.GetEnvInt("JWT_ACCESS_TTL_MINUTES", 15),
		RefreshTTLDays:   config.GetEnvInt("JWT_REFRESH_TTL_DAYS", 7),
	})
	mentorSvc := service.NewMentorService(mentorRepo)

	app := config.NewApp(logger, config.GetEnv("ALLOWED_ORIGINS", "http://localhost:5173"))
	route.Register(app, authSvc, mentorSvc, route.NewHealthHandler(pool.Ping, logger), jwtSecret, jwtIssuer)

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
