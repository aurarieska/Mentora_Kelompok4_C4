package helper

import "github.com/gofiber/fiber/v2"

// AppError membawa status HTTP, kode error katalog paten (MD §5),
// pesan ramah pengguna, serta detail validasi per field (khusus 422).
type AppError struct {
	Code    string
	Status  int
	Message string
	Fields  map[string]string
}

func (e *AppError) Error() string {
	return e.Code + ": " + e.Message
}

func NewError(status int, code, msg string) *AppError {
	return &AppError{
		Code:    code,
		Status:  status,
		Message: msg,
	}
}

func NewValidationError(fields map[string]string) *AppError {
	return &AppError{
		Code:    "VALIDATION_FAILED",
		Status:  fiber.StatusUnprocessableEntity,
		Message: "data tidak valid",
		Fields:  fields,
	}
}

func BadRequest(code, msg string) *AppError {
	return NewError(fiber.StatusBadRequest, code, msg)
}

func Unauthorized(code, msg string) *AppError {
	return NewError(fiber.StatusUnauthorized, code, msg)
}

func Forbidden(code, msg string) *AppError {
	return NewError(fiber.StatusForbidden, code, msg)
}

func NotFound(code, msg string) *AppError {
	return NewError(fiber.StatusNotFound, code, msg)
}

func NotAcceptable(msg string) *AppError {
	return NewError(fiber.StatusNotAcceptable, "NOT_ACCEPTABLE", msg)
}

func Conflict(code, msg string) *AppError {
	return NewError(fiber.StatusConflict, code, msg)
}

func InternalError(msg string) *AppError {
	return NewError(fiber.StatusInternalServerError, "INTERNAL_ERROR", msg)
}
