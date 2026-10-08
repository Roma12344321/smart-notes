package telegram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/800-lbs/smart-notes/internal/domain"
)

const testBotToken = "123456:AAAtestBotToken"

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

func validParams() map[string]string {
	return map[string]string{
		"auth_date": strconv.FormatInt(time.Now().Unix(), 10),
		"query_id":  "AAtest123",
		"user":      `{"id":123456789,"first_name":"Vasya","last_name":"P","username":"vasya","photo_url":"https://t.me/i/u.jpg"}`,
	}
}

func TestVerifyInitData(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		mutate     func(params map[string]string)
		botToken   string
		maxAge     time.Duration
		wantError  error
		wantUserID int64
		wantNick   string
	}{
		{
			name:       "success",
			wantUserID: 123456789,
			wantNick:   "vasya",
		},
		{
			name: "expired",
			mutate: func(params map[string]string) {
				params["auth_date"] = strconv.FormatInt(time.Now().Add(-48*time.Hour).Unix(), 10)
			},
			maxAge:    time.Hour,
			wantError: domain.ErrInitDataExpired,
		},
		{
			name:      "bad signature", // меняем поле в строке ПОСЛЕ подписи
			wantError: domain.ErrInvalidInitData,
		},
		{
			name:      "corrupted hash", // портим hash в строке ПОСЛЕ подписи
			wantError: domain.ErrInvalidInitData,
		},
		{
			name: "no user",
			mutate: func(params map[string]string) {
				delete(params, "user")
			},
			wantError: domain.ErrInitDataNoUser,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			params := validParams()
			botToken := tt.botToken
			if botToken == "" {
				botToken = testBotToken
			}

			if tt.mutate != nil {
				tt.mutate(params)
			}

			initData := signInitData(t, botToken, params)

			// Портим строку ПОСЛЕ подписи: подпись была валидной для исходных данных.
			switch tt.name {
			case "bad signature":
				initData = strings.ReplaceAll(initData, "Vasya", "Hacker")
			case "corrupted hash":
				initData = strings.Replace(initData, "hash="+params["hash"], "hash="+strings.Repeat("0", 64), 1)
			}

			maxAge := tt.maxAge
			if maxAge == 0 {
				maxAge = 24 * time.Hour
			}

			user, err := VerifyInitData(initData, botToken, maxAge)

			if tt.wantError != nil {
				require.ErrorIs(t, err, tt.wantError)
				require.Nil(t, user)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, user)
			require.Equal(t, tt.wantUserID, user.ID)
			require.Equal(t, tt.wantNick, user.Username)
			require.Equal(t, "Vasya", user.FirstName)
			require.Equal(t, "P", user.LastName)
			require.Equal(t, "https://t.me/i/u.jpg", user.PhotoURL)
		})
	}
}

func TestVerifyInitData_Malformed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		initData  string
		wantError error
	}{
		{
			name:      "empty string",
			initData:  "",
			wantError: domain.ErrInitDataNoHash,
		},
		{
			name:      "no hash param",
			initData:  "auth_date=123&user={}",
			wantError: domain.ErrInitDataNoHash,
		},
		{
			name:      "hash but no user",
			initData:  "",
			wantError: domain.ErrInitDataNoUser,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			initData := tt.initData
			if tt.name == "hash but no user" {
				initData = signInitData(t, testBotToken, map[string]string{
					"auth_date": strconv.FormatInt(time.Now().Unix(), 10),
				})
			}

			_, err := VerifyInitData(initData, testBotToken, time.Hour)
			require.ErrorIs(t, err, tt.wantError)
		})
	}
}
