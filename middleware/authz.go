package middleware

import (
	"github.com/gofiber/fiber/v2"

	"mentora/helper"
)

func RequirePermission(perms *helper.PermissionSet, perm string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if !perms.Has(helper.GetUserRole(c), perm) {
			return helper.Error(c, fiber.StatusForbidden, "FORBIDDEN", "akses ditolak")
		}
		return c.Next()
	}
}
