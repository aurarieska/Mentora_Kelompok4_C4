package helper

import "github.com/gofiber/fiber/v2"

const (
	localUserID    = "user_id"
	localUserRole  = "user_role"
	localRequestID = "requestid"
)

func SetAuthUser(c *fiber.Ctx, userID int, role string) {
	c.Locals(localUserID, userID)
	c.Locals(localUserRole, role)
}

func GetUserID(c *fiber.Ctx) int {
	v, _ := c.Locals(localUserID).(int)
	return v
}

func GetUserRole(c *fiber.Ctx) string {
	v, _ := c.Locals(localUserRole).(string)
	return v
}

func GetRequestID(c *fiber.Ctx) string {
	v, _ := c.Locals(localRequestID).(string)
	return v
}
