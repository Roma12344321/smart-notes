package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/jwt"
	"github.com/800-lbs/smart-notes/internal/service/auth/mocks"
)

const testBotToken = "test-bot-token"

func newService(storage *mocks.Storage, oauthStorage *mocks.OAuthStorage, txManager *mocks.TxManager) *Service {
	return New(jwt.New("secret"), storage, oauthStorage, txManager, &config.Config{
		TelegramBotToken: testBotToken,
		InitDataMaxAge:   24 * time.Hour,
	})
}

func TestLogin(t *testing.T) {
	t.Parallel()

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("pass"), bcrypt.DefaultCost)
	require.NoError(t, err)

	user := domain.User{Username: "alice", Password: string(passwordHash), Role: domain.RoleUser}

	tests := []struct {
		name      string
		username  string
		password  string
		setupMock func(*mocks.Storage)
		wantErr   error
	}{
		{
			name:     "success",
			username: "alice",
			password: "pass",
			setupMock: func(storage *mocks.Storage) {
				storage.On("GetByUsername", mock.Anything, "alice").Return(user, nil)
			},
			wantErr: nil,
		},
		{
			name:     "wrong password",
			username: "alice",
			password: "wrong",
			setupMock: func(storage *mocks.Storage) {
				storage.On("GetByUsername", mock.Anything, "alice").Return(user, nil)
			},
			wantErr: domain.ErrInvalidCredentials,
		},
		{
			name:     "user not found",
			username: "nobody",
			password: "pass",
			setupMock: func(storage *mocks.Storage) {
				storage.On("GetByUsername", mock.Anything, "nobody").Return(domain.User{}, domain.ErrUserNotFound)
			},
			wantErr: domain.ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			storage := mocks.NewStorage(t)
			oauthStorage := mocks.NewOAuthStorage(t)
			txManager := mocks.NewTxManager(t)
			tt.setupMock(storage)

			token, err := newService(storage, oauthStorage, txManager).Login(context.Background(), tt.username, tt.password)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Empty(t, token)

				return
			}

			require.NoError(t, err)
			require.NotEmpty(t, token)
		})
	}
}

func TestLoginByTelegram(t *testing.T) {
	t.Parallel()

	const tgUserID int64 = 123456789

	newInitData := func(botToken string, authDate int64) string {
		userJSON := fmt.Sprintf(`{"id":%d,"first_name":"A","username":"alice"}`, tgUserID)
		params := map[string]string{
			"auth_date": fmt.Sprintf("%d", authDate),
			"user":      userJSON,
		}

		pairs := make([]string, 0, len(params))
		for k, v := range params {
			pairs = append(pairs, k+"="+v)
		}
		sort.Strings(pairs)
		dataCheckString := strings.Join(pairs, "\n")

		secret := hmac.New(sha256.New, []byte("WebAppData"))
		secret.Write([]byte(botToken))

		sig := hmac.New(sha256.New, secret.Sum(nil))
		sig.Write([]byte(dataCheckString))

		params["hash"] = hex.EncodeToString(sig.Sum(nil))

		pairs = pairs[:0]
		for k, v := range params {
			pairs = append(pairs, k+"="+v)
		}
		sort.Strings(pairs)

		return strings.Join(pairs, "&")
	}

	existing := domain.User{Username: "alice", Role: domain.RoleUser}

	tests := []struct {
		name      string
		initData  string
		setupMock func(*mocks.Storage, *mocks.OAuthStorage, *mocks.TxManager)
		wantErr   error
	}{
		{
			name:     "existing oauth connection",
			initData: newInitData(testBotToken, time.Now().Unix()),
			setupMock: func(storage *mocks.Storage, _ *mocks.OAuthStorage, _ *mocks.TxManager) {
				storage.On("GetUserByOAuth", mock.Anything, domain.ProviderTelegram, fmt.Sprint(tgUserID)).
					Return(existing, nil)
			},
		},
		{
			name:     "new user creates user and connection in tx",
			initData: newInitData(testBotToken, time.Now().Unix()),
			setupMock: func(storage *mocks.Storage, oauthStorage *mocks.OAuthStorage, txManager *mocks.TxManager) {
				storage.On("GetUserByOAuth", mock.Anything, domain.ProviderTelegram, fmt.Sprint(tgUserID)).
					Return(domain.User{}, domain.ErrUserNotFound)
				txManager.On("Do", mock.Anything, mock.Anything).
					Run(func(args mock.Arguments) {
						fn, ok := args.Get(1).(func(context.Context) error)
						require.True(t, ok)
						require.NoError(t, fn(context.Background()))
					}).Return(nil)
				storage.On("CreateUser", mock.Anything, mock.MatchedBy(func(u domain.User) bool {
					return u.Username == "alice" && u.Role == domain.RoleUser
				})).Return(nil)
				oauthStorage.On("CreateConnection", mock.Anything, mock.Anything).Return(nil)
			},
		},
		{
			name:      "invalid signature",
			initData:  newInitData("other-token", time.Now().Unix()),
			setupMock: func(_ *mocks.Storage, _ *mocks.OAuthStorage, _ *mocks.TxManager) {},
			wantErr:   domain.ErrInvalidInitData,
		},
		{
			name:      "expired auth_date",
			initData:  newInitData(testBotToken, time.Now().Add(-48*time.Hour).Unix()),
			setupMock: func(_ *mocks.Storage, _ *mocks.OAuthStorage, _ *mocks.TxManager) {},
			wantErr:   domain.ErrInitDataExpired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			storage := mocks.NewStorage(t)
			oauthStorage := mocks.NewOAuthStorage(t)
			txManager := mocks.NewTxManager(t)
			tt.setupMock(storage, oauthStorage, txManager)

			result, err := newService(storage, oauthStorage, txManager).
				LoginByTelegram(context.Background(), tt.initData)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			require.NotEmpty(t, result.Token)
			require.NotNil(t, result.TelegramUser)
			require.Equal(t, tgUserID, result.TelegramUser.ID)
		})
	}
}
