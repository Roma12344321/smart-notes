package telegram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/800-lbs/smart-notes/internal/domain"
)

// User — объект `user` из initData мини-аппа.
type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	PhotoURL  string `json:"photo_url"`
}

// VerifyInitData проверяет подпись initData Telegram WebApp по токену бота
// и возвращает данные пользователя. Алгоритм:
// secret = HMAC_SHA256(key="WebAppData", data=BOT_TOKEN),
// check  = hex(HMAC_SHA256(key=secret, data=data_check_string)),
// data_check_string — пары k=v без hash, отсортированные по ключу, склеенные '\n'.
func VerifyInitData(initData, botToken string, maxAge time.Duration) (*User, error) {
	values, err := url.ParseQuery(initData)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", domain.ErrInvalidInitData, err)
	}

	if err = verifySignature(values, botToken); err != nil {
		return nil, err
	}

	if err = checkFreshness(values, maxAge); err != nil {
		return nil, err
	}

	return parseUser(values)
}

func verifySignature(values url.Values, botToken string) error {
	gotHash := values.Get("hash")
	if gotHash == "" {
		return domain.ErrInitDataNoHash
	}
	values.Del("hash")

	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var pairs []string
	for _, k := range keys {
		pairs = append(pairs, k+"="+values.Get(k))
	}
	dataCheckString := strings.Join(pairs, "\n")

	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	expected := hex.EncodeToString(hmacSHA256(secret, []byte(dataCheckString)))

	if !hmac.Equal([]byte(expected), []byte(gotHash)) {
		return domain.ErrInvalidInitData
	}

	return nil
}

func checkFreshness(values url.Values, maxAge time.Duration) error {
	if maxAge <= 0 {
		return nil
	}

	authDate, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil {
		return fmt.Errorf("%w: bad auth_date", domain.ErrInvalidInitData)
	}

	if time.Since(time.Unix(authDate, 0)) > maxAge {
		return domain.ErrInitDataExpired
	}

	return nil
}

func parseUser(values url.Values) (*User, error) {
	userJSON := values.Get("user")
	if userJSON == "" {
		return nil, domain.ErrInitDataNoUser
	}

	var user User
	if err := json.Unmarshal([]byte(userJSON), &user); err != nil {
		return nil, fmt.Errorf("%w: bad user json", domain.ErrInvalidInitData)
	}

	if user.ID == 0 {
		return nil, domain.ErrTelegramNoUserID
	}

	return &user, nil
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)

	return mac.Sum(nil)
}
