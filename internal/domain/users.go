package domain

import (
	"errors"
	"uuid"
)

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrUserAlreadyExists = errors.New("user already exists")
)

var BotID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

type User struct {
	ID       uuid.UUID
	Username string
	Email    string
	Password string
	Role     Role
}

type Role string

const RoleUser Role = "user"
