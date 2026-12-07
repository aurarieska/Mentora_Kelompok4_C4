package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	"mentora/helper"
)

func TestRequirePermission(t *testing.T) {
	perms := helper.NewPermissionSet(map[string]map[string]bool{
		"mentor": {"quota:update-own": true},
	})

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		if role := c.Get("X-Test-Role"); role != "" {
			helper.SetAuthUser(c, 1, role)
		}
		return c.Next()
	})
	app.Patch("/quota", RequirePermission(perms, "quota:update-own"), func(c *fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	req1 := httptest.NewRequest(http.MethodPatch, "/quota", nil)
	req1.Header.Set("X-Test-Role", "peserta")
	resp1, err := app.Test(req1)
	if err != nil {
		t.Fatal(err)
	}
	if resp1.StatusCode != http.StatusForbidden {
		t.Fatalf("peserta status = %d, want 403", resp1.StatusCode)
	}

	req2 := httptest.NewRequest(http.MethodPatch, "/quota", nil)
	req2.Header.Set("X-Test-Role", "mentor")
	resp2, err := app.Test(req2)
	if err != nil {
		t.Fatal(err)
	}
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("mentor status = %d, want 200", resp2.StatusCode)
	}
}
