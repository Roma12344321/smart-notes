package common

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

type Response struct {
	Data      any    `json:"data"`
	Error     bool   `json:"error"`
	ErrorText string `json:"errorText"`
}

func newHTTPError(code int, text string) *echo.HTTPError {
	return echo.NewHTTPError(code, text)
}

func BadRequestError(err error) error {
	return newHTTPError(http.StatusBadRequest, "invalid request body").Wrap(err)
}

func UnauthorizedError(err error) error {
	return newHTTPError(http.StatusUnauthorized, "auth Error").Wrap(err)
}

func ForbiddenError(err error) error {
	return newHTTPError(http.StatusForbidden, "auth Error").Wrap(err)
}

func InternalServerError(err error) error {
	return newHTTPError(http.StatusInternalServerError, "internal server error").Wrap(err)
}

func ConflictError(err error) error {
	return newHTTPError(http.StatusConflict, "conflict error").Wrap(err)
}
