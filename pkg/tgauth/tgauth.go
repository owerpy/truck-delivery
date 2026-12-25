// Package tgauth валидирует initData Telegram Mini App (HMAC по токену бота).
package tgauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ErrInvalid = errors.New("invalid telegram init data")

// User — кто открыл мини-апп. Ника у человека может не быть.
type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// ValidateInitData проверяет подпись initData и возвращает telegram user id.
func ValidateInitData(initData, botToken string, maxAge time.Duration) (int64, error) {
	u, err := ValidateUser(initData, botToken, maxAge)
	return u.ID, err
}

// ValidateUser проверяет подпись initData и возвращает человека.
// Алгоритм: https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app
func ValidateUser(initData, botToken string, maxAge time.Duration) (User, error) {
	if initData == "" || botToken == "" {
		return User{}, ErrInvalid
	}
	values, err := url.ParseQuery(initData)
	if err != nil {
		return User{}, ErrInvalid
	}
	gotHash := values.Get("hash")
	if gotHash == "" {
		return User{}, ErrInvalid
	}
	// data_check_string: все пары кроме hash, отсортированы, k=v через \n.
	keys := make([]string, 0, len(values))
	for k := range values {
		if k != "hash" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+values.Get(k))
	}
	dataCheck := strings.Join(parts, "\n")

	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	calc := hex.EncodeToString(hmacSHA256(secret, []byte(dataCheck)))
	if !hmac.Equal([]byte(calc), []byte(gotHash)) {
		return User{}, ErrInvalid
	}

	// Свежесть (защита от повторов старых initData).
	if maxAge > 0 {
		if ad, err := strconv.ParseInt(values.Get("auth_date"), 10, 64); err == nil {
			if time.Since(time.Unix(ad, 0)) > maxAge {
				return User{}, fmt.Errorf("%w: expired", ErrInvalid)
			}
		}
	}

	var u User
	if err := json.Unmarshal([]byte(values.Get("user")), &u); err != nil || u.ID == 0 {
		return User{}, ErrInvalid
	}
	return u, nil
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}
