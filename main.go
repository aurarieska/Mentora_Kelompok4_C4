package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
	"mentora/config"
	"mentora/database"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := config.LoadEnv(); err != nil {
		logger.Error("load env failed", "err", err)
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

	app := fiber.New()
	api := app.Group("/api/v1")

	api.Get("/health", func(c *fiber.Ctx) error {
		pingCtx, pingCancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer pingCancel()

		if err := pool.Ping(pingCtx); err != nil {
			logger.Error("health check db failed", "err", err)
			return c.Status(fiber.StatusServiceUnavailable).JSON(model.ErrorResponse{
				Success: false,
				Code:    "DB_DOWN",
			})
		}

		return c.Status(fiber.StatusOK).JSON(model.SuccessResponse{
			Success: true,
			Data:    fiber.Map{"db": "ok"},
		})
	})

	port := config.GetEnv("APP_PORT", "3000")
	if err := app.Listen(":" + port); err != nil {
		logger.Error("server failed", "err", err)
		os.Exit(1)
	}
}
