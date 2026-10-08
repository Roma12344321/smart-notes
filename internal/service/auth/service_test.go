package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/jwt"
)

const testBotToken = "123456:AAAtestBotToken"

type fakeStorage struct {
	byOAuth      map[string]domain.User
	oauthCreated int
	created      domain.User
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{byOAuth: make(map[string]domain.User)}
}

func (f *fakeStorage) GetByUsername(context.Context, string) (domain.User, error) {
	return domain.User{}, domain.ErrUserNotFound
}

func (f *fakeStorage) GetUserByOAuth(_ context.Context, provider, providerUserID string) (domain.User, error) {
	user, ok := f.byOAuth[provider+":"+providerUserID]
	if !ok {
		return domain.User{}, domain.ErrUserNotFound
	}

	return user, nil
}

func (f *fakeStorage) CreateUser(context.Context, domain.User) error {
	return nil
}

func (f *fakeStorage) CreateUserWithOAuthConnection(_ context.Context, user domain.User, connection domain.OAuthConnection) error {
	f.byOAuth[connection.Provider+":"+connection.ProviderUserID] = user
	f.created = user
	f.oauthCreated++

	return nil
}

// signInitData подписывает параметры тем же алгоритмом, что Telegram.
func signInitData(t *testing.T, botToken string, params map[string]string) string {
	t.Helper()

	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var pairs []string
	for _, k := range keys {
		pairs = append(pairs, k+"="+params[k])
	}
	dataCheckString := strings.Join(pairs, "\n")

	macSecret := hmac.New(sha256.New, []byte("WebAppData"))
	macSecret.Write([]byte(botToken))
	secret := macSecret.Sum(nil)

	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(dataCheckString))
	params["hash"] = hex.EncodeToString(mac.Sum(nil))

	values := url.Values{}
	for k, v := range params {
		values.Set(k, v)
	}

	return values.Encode()
}

func validInitData(t *testing.T) string {
	t.Helper()

	return signInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(time.Now().Unix(), 10),
		"query_id":  "AAtest123",
		"user":      `{"id":777,"first_name":"Vasya","username":"vasya","photo_url":"https://t.me/i/u.jpg"}`,
	})
}

func TestLoginByTelegram_NewUser(t *testing.T) {
	t.Parallel()

	storage := newFakeStorage()
	svc := New(jwt.New("secret"), storage, testBotToken, 24*time.Hour)

	token, user, tgUser, err := svc.LoginByTelegram(context.Background(), validInitData(t))
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Equal(t, domain.RoleUser, user.Role)
	require.Equal(t, "vasya", user.Username)
	require.Nil(t, user.Email)
	require.Nil(t, user.PasswordHash)
	require.Equal(t, int64(777), tgUser.ID)
	require.Equal(t, 1, storage.oauthCreated)
}

func TestLoginByTelegram_ExistingUser(t *testing.T) {
	t.Parallel()

	storage := newFakeStorage()
	existing := domain.User{ID: uuid.NewV7(), Username: "vasya", Role: domain.RoleUser}
	storage.byOAuth[domain.ProviderTelegram+":777"] = existing

	svc := New(jwt.New("secret"), storage, testBotToken, 24*time.Hour)

	token, user, _, err := svc.LoginByTelegram(context.Background(), validInitData(t))
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Equal(t, existing.ID, user.ID)
	require.Equal(t, 0, storage.oauthCreated)
}

func TestLoginByTelegram_BadSignature(t *testing.T) {
	t.Parallel()

	storage := newFakeStorage()
	svc := New(jwt.New("secret"), storage, testBotToken, 24*time.Hour)

	_, _, _, err := svc.LoginByTelegram(context.Background(), strings.ReplaceAll(validInitData(t), "Vasya", "Hacker"))
	require.ErrorIs(t, err, domain.ErrInvalidInitData)
	require.Equal(t, 0, storage.oauthCreated)
}

func TestLoginByTelegram_NoUsernameFallback(t *testing.T) {
	t.Parallel()

	storage := newFakeStorage()
	svc := New(jwt.New("secret"), storage, testBotToken, 24*time.Hour)

	initData := signInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(time.Now().Unix(), 10),
		"user":      `{"id":999,"first_name":"Petya"}`,
	})

	_, user, _, err := svc.LoginByTelegram(context.Background(), initData)
	require.NoError(t, err)
	require.Equal(t, "tg_999", user.Username)
}
