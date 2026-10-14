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

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/jwt"
	"github.com/800-lbs/smart-notes/internal/service/auth/mocks"
)

const testBotToken = "test-bot-token"

func newService(storage *mocks.MockStorage, oauthStorage *mocks.MockOAuthStorage, txManager *mocks.MockTxManager) *Service {
	return New(&config.Config{
		TelegramBotToken: testBotToken,
		InitDataMaxAge:   24 * time.Hour,
	}, jwt.New("secret"), storage, oauthStorage, txManager)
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
		setupMock func(*mocks.MockStorage)
		wantErr   error
	}{
		{
			name:     "success",
			username: "alice",
			password: "pass",
			setupMock: func(storage *mocks.MockStorage) {
				storage.EXPECT().
					GetByUsername(gomock.Any(), "alice").
					Return(user, nil)
			},
			wantErr: nil,
		},
		{
			name:     "wrong password",
			username: "alice",
			password: "wrong",
			setupMock: func(storage *mocks.MockStorage) {
				storage.EXPECT().
					GetByUsername(gomock.Any(), "alice").
					Return(user, nil)
			},
			wantErr: domain.ErrInvalidCredentials,
		},
		{
			name:     "user not found",
			username: "nobody",
			password: "pass",
			setupMock: func(storage *mocks.MockStorage) {
				storage.EXPECT().
					GetByUsername(gomock.Any(), "nobody").
					Return(domain.User{}, domain.ErrUserNotFound)
			},
			wantErr: domain.ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			storage := mocks.NewMockStorage(ctrl)
			oauthStorage := mocks.NewMockOAuthStorage(ctrl)
			txManager := mocks.NewMockTxManager(ctrl)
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
		setupMock func(*mocks.MockStorage, *mocks.MockOAuthStorage, *mocks.MockTxManager)
		wantErr   error
	}{
		{
			name:     "existing oauth connection",
			initData: newInitData(testBotToken, time.Now().Unix()),
			setupMock: func(storage *mocks.MockStorage, _ *mocks.MockOAuthStorage, _ *mocks.MockTxManager) {
				storage.EXPECT().
					GetUserByOAuth(gomock.Any(), domain.ProviderTelegram, fmt.Sprint(tgUserID)).
					Return(existing, nil)
			},
		},
		{
			name:     "new user creates user and connection in tx",
			initData: newInitData(testBotToken, time.Now().Unix()),
			setupMock: func(storage *mocks.MockStorage, oauthStorage *mocks.MockOAuthStorage, txManager *mocks.MockTxManager) {
				storage.EXPECT().
					GetUserByOAuth(gomock.Any(), domain.ProviderTelegram, fmt.Sprint(tgUserID)).
					Return(domain.User{}, domain.ErrUserNotFound)

				// удочерение ищет легаси-аккаунт по @username — сирот нет
				storage.EXPECT().
					FindOAuthlessByUsername(gomock.Any(), "alice").
					Return(nil, nil)

				txManager.EXPECT().
					Do(gomock.Any(), gomock.Any()).
					DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
						return fn(ctx)
					})

				storage.EXPECT().
					CreateUser(gomock.Any(), gomock.Cond(func(u domain.User) bool {
						return u.Username == "alice" && u.Role == domain.RoleUser
					})).
					Return(nil)

				oauthStorage.EXPECT().
					CreateConnection(gomock.Any(), gomock.Any()).
					Return(nil)
			},
		},
		{
			name:      "invalid signature",
			initData:  newInitData("other-token", time.Now().Unix()),
			setupMock: func(_ *mocks.MockStorage, _ *mocks.MockOAuthStorage, _ *mocks.MockTxManager) {},
			wantErr:   domain.ErrInvalidInitData,
		},
		{
			name:      "expired auth_date",
			initData:  newInitData(testBotToken, time.Now().Add(-48*time.Hour).Unix()),
			setupMock: func(_ *mocks.MockStorage, _ *mocks.MockOAuthStorage, _ *mocks.MockTxManager) {},
			wantErr:   domain.ErrInitDataExpired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			storage := mocks.NewMockStorage(ctrl)
			oauthStorage := mocks.NewMockOAuthStorage(ctrl)
			txManager := mocks.NewMockTxManager(ctrl)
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
