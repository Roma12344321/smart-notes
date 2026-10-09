package common

import (
	"errors"

	"github.com/labstack/echo/v5"
)

const AuthContextKey = "AuthContextKey"

var ErrEmptyAuthContext = errors.New("empty auth context")

type AuthContext struct {
	UserID   string
	Username string
	Email    *string
	Role     string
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
