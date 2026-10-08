package domain

import (
	"errors"
	"time"
	"uuid"
)

var (
	ErrInvalidInitData  = errors.New("invalid initData")
	ErrInitDataExpired  = errors.New("initData has expired")
	ErrInitDataNoUser   = errors.New("initData has no user")
	ErrInitDataNoHash   = errors.New("initData has no hash")
	ErrTelegramNoUserID = errors.New("telegram user has no id")
)

type Connection struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Provider       string
	ProviderUserID string
	AccessToken    *string
	RefreshToken   *string
	CreatedAt      time.Time
}
