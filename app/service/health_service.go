package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"mentora/app/model"
	"mentora/helper"
)

type Pinger func(ctx context.Context) error

// NewHealthHandler memeriksa koneksi PostgreSQL dan Redis.
// @Summary Status PostgreSQL dan Redis
// @Tags health
// @Produce json
// @Success 200 {object} model.SuccessResponse{data=map[string]string}
// @Failure 503 {object} model.ErrorResponse
// @Router /health [get]
func NewHealthHandler(pingDB Pinger, logger *slog.Logger, redisPingers ...Pinger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()

		data := fiber.Map{"db": "ok"}
		if err := pingDB(ctx); err != nil {
			logger.Error("health check db failed", "err", err)
			reqID := helper.GetRequestID(c)
			if reqID == "" {
				reqID = c.GetRespHeader(fiber.HeaderXRequestID)
			}
			return c.Status(fiber.StatusServiceUnavailable).JSON(model.ErrorResponse{
				Success:   false,
				Code:      "DB_DOWN",
				Message:   "database tidak dapat dihubungi",
				RequestID: reqID,
			})
		}

		if len(redisPingers) > 0 {
			if err := redisPingers[0](ctx); err != nil {
				logger.Error("health check redis failed", "err", err)
				reqID := helper.GetRequestID(c)
				if reqID == "" {
					reqID = c.GetRespHeader(fiber.HeaderXRequestID)
				}
				return c.Status(fiber.StatusServiceUnavailable).JSON(model.ErrorResponse{
					Success: false, Code: "REDIS_DOWN", Message: "redis tidak dapat dihubungi", RequestID: reqID,
				})
			}
			data["redis"] = "ok"
		}
		return c.Status(fiber.StatusOK).JSON(model.SuccessResponse{Success: true, Data: data})
	}
}
