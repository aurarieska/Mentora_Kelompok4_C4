package helper

import (
	"github.com/gofiber/fiber/v2"

	"mentora/app/model"
)

// StatusError carries an HTTP status and API error code through the centralized error handler.
type StatusError struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func (e *StatusError) Error() string {
	return e.Code + ": " + e.Message
}

func NewError(status int, code, msg string) *StatusError {
	return &StatusError{Status: status, Code: code, Message: msg}
}

func NewValidationError(fields map[string]string) *StatusError {
	return &StatusError{
		Status:  fiber.StatusUnprocessableEntity,
		Code:    "VALIDATION_FAILED",
		Message: "data tidak valid",
		Fields:  fields,
	}
}

func Success(c *fiber.Ctx, status int, msg string, data any) error {
	return c.Status(status).JSON(model.SuccessResponse{
		Success: true,
		Message: msg,
		Data:    data,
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
