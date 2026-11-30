package middleware

import (
	"slices"
	"strings"

	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/gofiber/fiber/v2"
)

const (
	localUserID    = "auth_user_id"
	localUserEmail = "auth_user_email"
	localUserRole  = "auth_user_role"
	localTokenJTI  = "auth_token_jti"
)

// AuthRequired validates the Bearer access token and stores user claims in Fiber locals.
func AuthRequired(jwtManager *jwt.Manager) fiber.Handler {
	return func(c *fiber.Ctx) error {
		authHeader := strings.TrimSpace(c.Get("Authorization"))
		if authHeader == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "missing authorization header")
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid authorization header format")
		}

		claims, err := jwtManager.VerifyAccessToken(strings.TrimSpace(parts[1]))
		if err != nil {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid or expired access token")
		}

		c.Locals(localUserID, claims.UserID)
		c.Locals(localUserEmail, claims.Email)
		c.Locals(localUserRole, claims.Role)
		c.Locals(localTokenJTI, claims.ID)

		return c.Next()
	}
}

// RequireRoles ensures the authenticated user holds one of the allowed roles.
func RequireRoles(allowedRoles ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role := GetUserRole(c)
		if role == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
		}

		if !slices.Contains(allowedRoles, role) {
			return fiber.NewError(fiber.StatusForbidden, "insufficient permissions")
		}

		return c.Next()
	}
}

// GetUserID returns the authenticated user's ID from Fiber locals.
func GetUserID(c *fiber.Ctx) string {
	val, _ := c.Locals(localUserID).(string)
	return val
}

// GetUserEmail returns the authenticated user's email from Fiber locals.
func GetUserEmail(c *fiber.Ctx) string {
	val, _ := c.Locals(localUserEmail).(string)
	return val
}

// GetUserRole returns the authenticated user's role from Fiber locals.
func GetUserRole(c *fiber.Ctx) string {
	val, _ := c.Locals(localUserRole).(string)
	return val
}

// GetTokenJTI returns the authenticated access token JTI from Fiber locals.
func GetTokenJTI(c *fiber.Ctx) string {
	val, _ := c.Locals(localTokenJTI).(string)
	return val
}
