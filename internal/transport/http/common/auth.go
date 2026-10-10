package common

import (
	"errors"
	"uuid"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/domain"
)

const AuthContextKey = "AuthContextKey"

var ErrEmptyAuthContext = errors.New("empty auth context")

type AuthContext struct {
	UserID   uuid.UUID
	Username string
	Email    *string
	Role     domain.Role
}

func AuthFromContext(c *echo.Context) (*AuthContext, error) {
	authCtx := c.Get(AuthContextKey)
	if authCtx == nil {
		return nil, ErrEmptyAuthContext
	}

	result, ok := authCtx.(*AuthContext)
	if !ok {
		return nil, ErrEmptyAuthContext
	}

	return result, nil
}
