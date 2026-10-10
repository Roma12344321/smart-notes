package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/rs/zerolog"

	"github.com/800-lbs/smart-notes/internal/transport/http/common"
)

const (
	maxBodyDumpSize = 1024 * 1024 // 1 MB
	filesUploadPath = "/api/v1/files"
)

type RequestDump struct {
	logger zerolog.Logger
}

func NewRequestDump(logger zerolog.Logger) *RequestDump {
	return &RequestDump{logger: logger.With().Str("component", "request_dump").Logger()}
}

//nolint:gocognit,cyclop,varnamelen
func (m *RequestDump) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			start := time.Now()

			var rawBody []byte
			// тело загрузки файла не буферизуем: дамп читает максимум maxBodyDumpSize
			// и подменяет тело, а обрезанный multipart не распарсится
			if c.Request().Body != nil && c.Request().URL.Path != filesUploadPath {
				rawBody, _ = io.ReadAll(io.LimitReader(c.Request().Body, maxBodyDumpSize))
				c.Request().Body = io.NopCloser(bytes.NewReader(rawBody))
			}

			err := next(c)
			if err == nil {
				return nil
			}

			var httpError *echo.HTTPError
			if !errors.As(err, &httpError) {
				return err
			}

			latency := time.Since(start)
			reqCtx := c.Request().Context()

			internalErr := httpError.Unwrap()
			if internalErr == nil {
				internalErr = httpError
			}

			queryParams := c.QueryParams()

			pathParams := make(map[string]string)
			for _, p := range c.PathValues() {
				pathParams[p.Name] = p.Value
			}

			var formParams map[string][]string
			if form, formErr := c.FormValues(); formErr == nil && len(form) > 0 {
				formParams = form
			}

			requestID := c.Response().Header().Get(echo.HeaderXRequestID)
			if requestID == "" {
				requestID = c.Request().Header.Get(echo.HeaderXRequestID)
			}

			logEvent := m.logger.Error().
				Ctx(reqCtx).
				Err(internalErr).
				Str("method", c.Request().Method).
				Str("path", c.Request().URL.Path).
				Int("status", httpError.Code).
				Str("ip", c.RealIP()).
				Str("latency", latency.String()).
				Str("user_agent", c.Request().UserAgent()).
				Str("x-request-id", requestID)

			if len(queryParams) > 0 {
				logEvent = logEvent.Any("query_params", queryParams)
			}

			if len(pathParams) > 0 {
				logEvent = logEvent.Any("path_params", pathParams)
			}

			if len(formParams) > 0 {
				logEvent = logEvent.Any("form_params", formParams)
			}

			if len(rawBody) > 0 {
				logEvent = logEvent.Str("request_body", compactBody(rawBody))
			}

			authCtx, err := common.AuthFromContext(c)
			if err == nil {
				logEvent = logEvent.Any("auth_ctx", authCtx)
			}

			logEvent.Msg("HTTP request failed")

			return c.JSON(httpError.Code, common.Response{
				Error:     true,
				ErrorText: httpError.Message,
			})
		}
	}
}

func compactBody(buf []byte) string {
	if len(buf) == 0 {
		return ""
	}

	compactBuffer := new(bytes.Buffer)

	if err := json.Compact(compactBuffer, buf); err == nil {
		return compactBuffer.String()
	}

	return string(buf)
}
