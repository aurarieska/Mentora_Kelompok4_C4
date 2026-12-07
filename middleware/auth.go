package middleware

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"

	"mentora/helper"
)

func RequireAuth(jwtSecret, jwtIssuer string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		auth := c.Get("Authorization")
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			c.Set("WWW-Authenticate", `Bearer error="UNAUTHORIZED"`)
			return helper.Error(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "token autentikasi tidak ditemukan")
		}

		claims, err := helper.ParseAccessToken(strings.TrimSpace(parts[1]), jwtSecret, jwtIssuer)
		if err != nil {
			if errors.Is(err, helper.ErrTokenExpired) {
				c.Set("WWW-Authenticate", `Bearer error="TOKEN_EXPIRED"`)
				return helper.Error(c, fiber.StatusUnauthorized, "TOKEN_EXPIRED", "access token kedaluwarsa")
			}
			c.Set("WWW-Authenticate", `Bearer error="UNAUTHORIZED"`)
			return helper.Error(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "access token tidak valid")
		}

		helper.SetAuthUser(c, claims.UserID, claims.Role)
		return c.Next()
	}
}

func LoginRateLimiter() fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        5,
		Expiration: 1 * time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			c.Set("Retry-After", "60")
			return helper.Error(c, fiber.StatusTooManyRequests, "TOO_MANY_REQUESTS", "terlalu banyak percobaan login, coba lagi dalam 1 menit")
		},
	})
}
