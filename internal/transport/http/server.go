package http

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"time"

	"github.com/labstack/echo-contrib/v5/echoprometheus"
	echootel "github.com/labstack/echo-opentelemetry"
	"github.com/labstack/echo/v5"
)

type Server struct {
	*echo.Echo
}

func New() *Server {
	return &Server{
		Echo: echo.New(),
	}
}

func (s *Server) Start(ctx context.Context, addr string, serverName string, shutdownTimeout time.Duration) error {
	s.Use(echootel.NewMiddleware(serverName))
	s.Use(echoprometheus.NewMiddleware(serverName))

	s.GET("/", func(c *echo.Context) error {
		if rand.Int()%2 == 0 {
			return c.String(http.StatusInternalServerError, "Hello, World!")
		}

		return c.String(http.StatusOK, "KIRCHIK SOSI")
	})

	sc := echo.StartConfig{
		Address:         addr,
		GracefulTimeout: shutdownTimeout,
		HideBanner:      true,
		HidePort:        true,
	}

	if err := sc.Start(ctx, s); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("sc.Start: %w", err)
	}

	return nil
}
