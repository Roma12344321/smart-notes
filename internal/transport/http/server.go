package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo-contrib/v5/echoprometheus"
	echootel "github.com/labstack/echo-opentelemetry"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	_ "github.com/800-lbs/smart-notes/docs"
	"github.com/800-lbs/smart-notes/internal/transport/http/handler/auth"
	customMw "github.com/800-lbs/smart-notes/internal/transport/http/middleware"
)

// Server
// @title           Smart Notes API
// @version         1.0
// @description     Сервис заметок и аутентификации.
// @BasePath        /
type Server struct {
	*echo.Echo

	requestDump *customMw.RequestDump

	authHandler *auth.Handler
}

func New(requestDump *customMw.RequestDump) *Server {
	return &Server{
		Echo: echo.New(),

		requestDump: requestDump,
	}
}

func (s *Server) WithSwagger() *Server {
	s.GET("/swagger/*", echo.WrapHandler(httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	)))

	return s
}

func (s *Server) WithAuthHandler(auth *auth.Handler) *Server {
	s.authHandler = auth

	return s
}

func (s *Server) Start(ctx context.Context, addr string, serverName string, shutdownTimeout time.Duration) error {
	s.Use(echootel.NewMiddleware(serverName))
	s.Use(echoprometheus.NewMiddleware(serverName))

	s.Use(middleware.RequestID())
	s.Use(middleware.CORS("https://myartifact.ru", "https://app.myartifact.ru", "https://web.telegram.org"))
	s.Use(s.requestDump.Middleware())
	s.Use(customMw.RecoverMiddleware)

	apiV1Group := s.Group("/api/v1")

	authGroup := apiV1Group.Group("/auth")
	{
		authGroup.POST("/login", s.authHandler.Login)
		authGroup.POST("/registration", s.authHandler.Registration)
		authGroup.POST("/telegram", s.authHandler.Telegram)
	}

	startConfig := echo.StartConfig{
		Address:         addr,
		GracefulTimeout: shutdownTimeout,
		HideBanner:      true,
		HidePort:        true,
	}

	if err := startConfig.Start(ctx, s); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("sc.Start: %w", err)
	}

	return nil
}
