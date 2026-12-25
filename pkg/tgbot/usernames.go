package tgbot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap"
)

// errNoChat — Telegram не знает такого чата: спрашивать снова сейчас незачем.
var errNoChat = errors.New("telegram: чат недоступен")

// UsernameStore — где храним ники людей, которые делились номером с ботом.
type UsernameStore interface {
	SaveUsername(ctx context.Context, telegramID int64, username string) error
	UsernamesToCheck(ctx context.Context, olderThan time.Duration, limit int) ([]int64, error)
	MarkUsernameChecked(ctx context.Context, telegramID int64) error
}

// Username спрашивает у Telegram текущий ник человека. Сообщений ему не шлёт.
func (b *Bot) Username(ctx context.Context, telegramID int64) (string, error) {
	body, _ := json.Marshal(map[string]any{"chat_id": telegramID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.api+"/getChat", bytes.NewReader(body))
	if err != nil {
		return "", errors.New("telegram getChat: запрос не собран")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		// Текст ошибки содержит адрес с токеном бота, наружу его не отдаём.
		return "", errors.New("telegram getChat: нет ответа")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest, http.StatusForbidden:
		return "", errNoChat
	default:
		return "", fmt.Errorf("telegram getChat: status=%d", resp.StatusCode)
	}
	var out struct {
		Result struct {
			Username string `json:"username"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.Result.Username, nil
}

const (
	usernameRecheck = 7 * 24 * time.Hour
	usernameBatch   = 200
)

// StartUsernameSync в фоне узнаёт ники тех, у кого их ещё нет, и раз в неделю
// сверяет остальные.
func (b *Bot) StartUsernameSync(ctx context.Context, store UsernameStore) {
	if !b.Enabled() {
		return
	}
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			// Пауза держит нас далеко от лимита Telegram.
			if n, err := b.syncUsernames(ctx, store, 200*time.Millisecond); b.log != nil && (n > 0 || err != nil) {
				b.log.Info("ники Telegram сверены", zap.Int("checked", n), zap.Error(err))
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (b *Bot) syncUsernames(ctx context.Context, store UsernameStore, pause time.Duration) (int, error) {
	ids, err := store.UsernamesToCheck(ctx, usernameRecheck, usernameBatch)
	if err != nil {
		return 0, err
	}
	for i, id := range ids {
		name, err := b.Username(ctx, id)
		switch {
		case errors.Is(err, errNoChat):
			err = store.MarkUsernameChecked(ctx, id)
		case err == nil:
			err = store.SaveUsername(ctx, id, name)
		}
		// Сеть или лимит: остальных спросим в следующий раз.
		if err != nil {
			return i, err
		}
		select {
		case <-ctx.Done():
			return i + 1, ctx.Err()
		case <-time.After(pause):
		}
	}
	return len(ids), nil
}
