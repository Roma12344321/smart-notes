package middleware

import (
	"errors"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/jwt"
	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

var errBearerHeaderIsEmpty = errors.New("bearer header is empty")

type AuthMiddleware struct {
	jwtManager *jwt.Manager
}

func NewAuthMiddleware(manager *jwt.Manager) *AuthMiddleware {
	return &AuthMiddleware{jwtManager: manager}
}

func (m *AuthMiddleware) Middleware() echo.MiddlewareFunc {
	return m.middleware
}

//nolint:varnamelen
func (m *AuthMiddleware) middleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		bearerToken := c.Request().Header.Get(echo.HeaderAuthorization)
		if bearerToken == "" {
			return common.UnauthorizedError(errBearerHeaderIsEmpty)
		}

		token, ok := strings.CutPrefix(bearerToken, "Bearer ")
		if !ok {
			return common.UnauthorizedError(errBearerHeaderIsEmpty)
		}

		claims, err := m.jwtManager.ParseToken(token)
		if err != nil {
			return common.UnauthorizedError(err)
		}

		c.Set(common.AuthContextKey, &common.AuthContext{
			UserID:   claims.UserID,
			Username: claims.Username,
			Email:    claims.Email,
			Role:     claims.Role,
		})

		return next(c)
	}
}
