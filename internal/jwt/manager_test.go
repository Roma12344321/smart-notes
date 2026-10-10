package jwt

import (
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/800-lbs/smart-notes/internal/domain"
)

func TestManagerGenerateToken(t *testing.T) {
	t.Parallel()
	secretKey := "test"
	email := "test@example.com"

	tests := []struct {
		name string
		user domain.User
	}{
		{
			name: "success",
			user: domain.User{
				ID:       uuid.NewV7(),
				Username: "test",
				Email:    &email,
				Password: "test",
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
	email := "test@example.com"
	tests := []struct {
		name string
		user domain.User
		want *UserClaims
	}{
		{
			name: "success",
			user: domain.User{
				ID:       uid,
				Username: "test",
				Email:    &email,
				Password: "test",
				Role:     domain.RoleUser,
			},
			want: &UserClaims{
				UserID:   uid,
				Username: "test",
				Role:     string(domain.RoleUser),
				Email:    &email,
				Subject:  uid.String(),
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
