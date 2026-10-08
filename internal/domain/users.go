package domain

import (
	"errors"
	"time"
	"uuid"
)

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrUserAlreadyExists  = errors.New("user already exists")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

var BotID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

type User struct {
	ID           uuid.UUID
	Username     string
	Email        *string
	PasswordHash *string
	Role         Role
	CreatedAt    time.Time
}

const ProviderTelegram = "telegram"

type OAuthConnection struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Provider       string
	ProviderUserID string
	AccessToken    *string
	RefreshToken   *string
	CreatedAt      time.Time
}

type Role string

const RoleUser Role = "user"
