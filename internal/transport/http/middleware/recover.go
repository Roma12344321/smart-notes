package middleware

import (
	"fmt"
	"runtime/debug"

	"github.com/labstack/echo/v5"

	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

func RecoverMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(ctx *echo.Context) (returnErr error) {
		defer func() {
			if err := recover(); err != nil {
				trace := fmt.Errorf("panic: %v, stack trace %s", err, debug.Stack())
				returnErr = common.InternalServerError(trace)
			}
		}()

		return next(ctx)
	}
}
