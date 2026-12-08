package helper

import (
	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
)

// StatusError dipertahankan sebagai alias dari AppError agar test Push 2
// tetap kompatibel mundur sementara seluruh service mengembalikan *AppError.
type StatusError = AppError

func Success(c *fiber.Ctx, status int, msg string, data any) error {
	return c.Status(status).JSON(model.SuccessResponse{
		Success: true,
		Message: msg,
		Data:    data,
	})
}

func SuccessWithMeta(c *fiber.Ctx, status int, msg string, data any, meta any) error {
	return c.Status(status).JSON(model.SuccessResponse{
		Success: true,
		Message: msg,
		Data:    data,
		Meta:    meta,
	})
}

func Error(c *fiber.Ctx, status int, code, msg string) error {
	return c.Status(status).JSON(model.ErrorResponse{
		Success:   false,
		Code:      code,
		Message:   msg,
		RequestID: GetRequestID(c),
	})
}
