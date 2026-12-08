package config

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/helmet"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"

	"mentora/app/model"
	"mentora/helper"
	"mentora/middleware"
)

func NewApp(logger *slog.Logger, allowedOrigins string) *fiber.App {
	app := fiber.New(fiber.Config{
		BodyLimit:    1 * 1024 * 1024,
		ErrorHandler: newErrorHandler(logger),
	})

	app.Use(requestid.New())
	app.Use(recover.New())
	app.Use(helmet.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: sanitizeOrigins(allowedOrigins),
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
		AllowMethods: "GET, POST, PUT, PATCH, DELETE, OPTIONS",
	}))
	app.Use(middleware.RequestLogger(logger))

	return app
}

// sanitizeOrigins strips wildcard entries so Fiber CORS never defaults to "*".
func sanitizeOrigins(raw string) string {
	var safe []string
	for _, part := range strings.Split(raw, ",") {
		o := strings.TrimSpace(part)
		if o != "" && !strings.Contains(o, "*") {
			safe = append(safe, o)
		}
	}
	if len(safe) == 0 {
		return "http://localhost:5173"
	}
	return strings.Join(safe, ",")
}

func newErrorHandler(logger *slog.Logger) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		reqID := helper.GetRequestID(c)

		var appErr *helper.AppError
		if errors.As(err, &appErr) {
			return c.Status(appErr.Status).JSON(model.ErrorResponse{
				Success:   false,
				Code:      appErr.Code,
				Message:   appErr.Message,
				RequestID: reqID,
				Fields:    appErr.Fields,
			})
		}

		var fe *fiber.Error
		if errors.As(err, &fe) {
			code := "INTERNAL_ERROR"
			if fe.Code == fiber.StatusNotFound {
				code = "NOT_FOUND"
			} else if fe.Code == fiber.StatusMethodNotAllowed {
				code = "METHOD_NOT_ALLOWED"
			} else if fe.Code == fiber.StatusRequestEntityTooLarge {
				code = "PAYLOAD_TOO_LARGE"
			}
			return c.Status(fe.Code).JSON(model.ErrorResponse{
				Success:   false,
				Code:      code,
				Message:   fe.Message,
				RequestID: reqID,
			})
		}

		logger.Error("unhandled error", "request_id", reqID, "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(model.ErrorResponse{
			Success:   false,
			Code:      "INTERNAL_ERROR",
			Message:   "terjadi kesalahan pada server",
			RequestID: reqID,
		})
	}
}
