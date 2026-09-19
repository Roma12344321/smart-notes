package auth

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"golang.org/x/crypto/bcrypt"

	"github.com/Roma12344321/smart-notes/internal/domain"
	"github.com/Roma12344321/smart-notes/internal/jwt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Storage interface {
	GetByUsername(ctx context.Context, username string) (domain.User, error)
	CreateUser(ctx context.Context, user domain.User) error
}

type Service struct {
	jwtManager *jwt.Manager
	storage    Storage
}

func New(storage Storage) *Service {
	return &Service{storage: storage}
}

func (s *Service) Login(ctx context.Context, username, password string) (string, error) {
	user, err := s.storage.GetByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return "", ErrInvalidCredentials
		}

		return "", fmt.Errorf("storage.GetByUsername %w", err)
	}

	if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return "", ErrInvalidCredentials
	}

	token, err := s.jwtManager.GenerateToken(user)
	if err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}

	return token, nil
}

func (s *Service) Registration(ctx context.Context, username, password string) error {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("bcrypt.GenerateFromPassword: %w", err)
	}

	err = s.storage.CreateUser(ctx, domain.User{
		ID:       uuid.NewV7(),
		Username: username,
		Password: string(passwordHash),
		Role:     domain.RoleUser,
	})
	if err != nil {
		return fmt.Errorf("storage.CreateUser: %w", err)
	}

	return nil
}
