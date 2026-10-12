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
	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/transport/http/handler/agent"
	"github.com/800-lbs/smart-notes/internal/transport/http/handler/auth"
	"github.com/800-lbs/smart-notes/internal/transport/http/handler/files"
	"github.com/800-lbs/smart-notes/internal/transport/http/handler/graphs"
	"github.com/800-lbs/smart-notes/internal/transport/http/handler/notes"
	customMw "github.com/800-lbs/smart-notes/internal/transport/http/middleware"
)

// Server
// @title           Smart Notes API
// @version         1.0
// @description     Сервис заметок и аутентификации.
// @BasePath        /
// @securityDefinitions.apikey BearerAuth
// @in                         header
// @name                       Authorization
// @description                Введите "Bearer <JWT-токен>"
type Server struct {
	*echo.Echo

	requestDump   *customMw.RequestDump
	authMw        *customMw.AuthMiddleware
	authHandler   *auth.Handler
	filesHandler  *files.Handler
	notesHandler  *notes.Handler
	graphsHandler *graphs.Handler
	agentHandler  *agent.Handler
}

func New(requestDump *customMw.RequestDump, authMw *customMw.AuthMiddleware) *Server {
	return &Server{
		Echo: echo.New(),

		authMw:      authMw,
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

func (s *Server) WithFilesHandler(filesHandler *files.Handler) *Server {
	s.filesHandler = filesHandler

	return s
}

func (s *Server) WithNotesHandler(notesHandler *notes.Handler) *Server {
	s.notesHandler = notesHandler

	return s
}

func (s *Server) WithGraphsHandler(graphsHandler *graphs.Handler) *Server {
	s.graphsHandler = graphsHandler

	return s
}

func (s *Server) WithAgentHandler(agentHandler *agent.Handler) *Server {
	s.agentHandler = agentHandler

	return s
}

func (s *Server) Start(ctx context.Context, addr string, serverName string, shutdownTimeout time.Duration) error {
	s.Use(echootel.NewMiddleware(serverName))
	s.Use(echoprometheus.NewMiddleware(serverName))

	s.Use(middleware.RequestID())
	s.Use(s.requestDump.Middleware())
	s.Use(customMw.RecoverMiddleware)

	apiV1Group := s.Group("/api/v1")

	authGroup := apiV1Group.Group("/auth")
	{
		authGroup.POST("/login", s.authHandler.Login)
		authGroup.POST("/registration", s.authHandler.Registration)
		authGroup.POST("/telegram", s.authHandler.Telegram)
	}

	filesGroup := apiV1Group.Group("/files", s.authMw.Middleware([]domain.Role{domain.RoleUser}))
	{
		filesGroup.POST("", s.filesHandler.Upload)
		filesGroup.GET("/:id", s.filesHandler.Download)
	}

	notesGroup := apiV1Group.Group("/notes", s.authMw.Middleware([]domain.Role{domain.RoleUser}))
	{
		notesGroup.POST("", s.notesHandler.CreateNote)
		notesGroup.GET("", s.notesHandler.ListNotes)
		notesGroup.PATCH("/:noteID", s.notesHandler.UpdateNote)
		notesGroup.DELETE("/:noteID", s.notesHandler.DeleteNote)
	}

	graphsGroup := apiV1Group.Group("/graphs", s.authMw.Middleware([]domain.Role{domain.RoleUser}))
	{
		graphsGroup.GET("/entities", s.graphsHandler.Entities)
		graphsGroup.GET("/facts", s.graphsHandler.Facts)
	}

	agentGroup := apiV1Group.Group("/agent", s.authMw.Middleware([]domain.Role{domain.RoleUser}))
	{
		agentGroup.POST("/chat", s.agentHandler.Chat)
		agentGroup.GET("/messages", s.agentHandler.Messages)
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
