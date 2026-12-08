package middleware

import (
	"github.com/gofiber/fiber/v2"

	"mentora/helper"
)

// RequirePermission adalah middleware factory yang mengizinkan request
// melaju hanya bila role dari JWT (helper.GetUserRole) memiliki
// permission yang diminta pada PermissionSet yang di-load saat startup.
//
// Gagal: 403 FORBIDDEN dengan format error seragam. Fail closed: bila
// set nil (startup tidak sempat memuat izin) semua request ditolak.
//
// Dipasang SETELAH RequireAuth sehingga c.Locals sudah berisi user_id
// dan user_role.
type PermissionSet = helper.PermissionSet

// RequireMentorProfilePermission mempertahankan 404 untuk non-mentor sesuai Push 4.
func RequireMentorProfilePermission(set *helper.PermissionSet) fiber.Handler {
	require := RequirePermission(set, "quota:update-own")
	return func(c *fiber.Ctx) error {
		if helper.GetUserRole(c) != "mentor" {
			return c.Next()
		}
		return require(c)
	}
}

func RequirePermission(set *helper.PermissionSet, permission string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role := helper.GetUserRole(c)
		if !set.Has(role, permission) {
			return helper.NewError(fiber.StatusForbidden, "FORBIDDEN", "izin tidak cukup untuk mengakses sumber daya ini")
		}
		return c.Next()
	}
}
