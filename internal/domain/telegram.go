package domain

import "errors"

var (
	ErrInvalidInitData  = errors.New("invalid initData")
	ErrInitDataExpired  = errors.New("initData has expired")
	ErrInitDataNoUser   = errors.New("initData has no user")
	ErrInitDataNoHash   = errors.New("initData has no hash")
	ErrTelegramNoUserID = errors.New("telegram user has no id")
)

// TelegramUser — объект `user` из initData мини-аппа.
type TelegramUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	PhotoURL  string `json:"photo_url"`
}
