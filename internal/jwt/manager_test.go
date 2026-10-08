package jwt

import (
	"testing"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/800-lbs/smart-notes/internal/domain"
)

func ptr(s string) *string {
	return &s
}

func TestManagerGenerateToken(t *testing.T) {
	t.Parallel()
	secretKey := "test"

	tests := []struct {
		name string
		user domain.User
	}{
		{
			name: "success",
			user: domain.User{
				ID:           uuid.NewV7(),
				Username:     "test",
				Email:        ptr("test@example.com"),
				PasswordHash: ptr("test"),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Manager{
				secretKey: secretKey,
			}
			_, err := m.GenerateToken(tt.user)
			require.NoError(t, err)
		})
	}
}

func TestManagerParseToken(t *testing.T) {
	t.Parallel()
	uid := uuid.NewV7()
	secretKey := "test"
	tests := []struct {
		name string
		user domain.User
		want *UserClaims
	}{
		{
			name: "success",
			user: domain.User{
				ID:           uid,
				Username:     "test",
				Email:        ptr("test@example.com"),
				PasswordHash: ptr("test"),
				Role:         domain.RoleUser,
			},
			want: &UserClaims{
				UserID:           uid.String(),
				Username:         "test",
				Role:             string(domain.RoleUser),
				Email:            "test@example.com",
				RegisteredClaims: jwt.RegisteredClaims{Subject: uid.String()},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Manager{
				secretKey: secretKey,
			}
			token, err := m.GenerateToken(tt.user)
			require.NoError(t, err)
			got, err := m.ParseToken(token)
			require.NoError(t, err)

			require.Equal(t, tt.want.Subject, got.Subject)
			require.Equal(t, tt.want.UserID, got.UserID)
			require.Equal(t, tt.want.Username, got.Username)
			require.Equal(t, tt.want.Email, got.Email)
			require.Equal(t, tt.want.Role, got.Role)
		})
	}
}
