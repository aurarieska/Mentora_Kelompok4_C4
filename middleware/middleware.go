package middleware

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"

	"mentora/helper"
)

func RequestLogger(logger *slog.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()

		// Error handler dijalankan di sini agar status yang dicatat adalah status
		// akhir (409, 422, 500, dst), bukan 200 bawaan.
		if err := c.Next(); err != nil {
			if handlerErr := c.App().ErrorHandler(c, err); handlerErr != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
		}

		logger.Info("http request",
			"request_id", helper.GetRequestID(c),
			"method", c.Method(),
			"path", c.Path(),
			"status", c.Response().StatusCode(),
			"latency_ms", time.Since(start).Milliseconds(),
			"ip", c.IP(),
		)
		return nil
	}
}
