package entity

import (
	"errors"
	"regexp"
	"strings"
)

// AdMessage — готовое первое сообщение автору объявления из Telegram. Его правят
// в админке; отправляет водитель из своего аккаунта, мы только подставляем текст.
type AdMessage struct {
	RU   string `json:"text_ru"`
	UZ   string `json:"text_uz"`
	Link string `json:"link"` // @ник канала или бота, https://t.me/+… либо пусто – без ссылки
}

// Что подставляется в текст.
const (
	AdMessageRoute = "{маршрут}"
	AdMessageLink  = "{ссылка}"
	adMessageMax   = 600
)

// DefaultAdMessage — текст, пока в админке не вписали свой.
func DefaultAdMessage(botUsername string) AdMessage {
	m := AdMessage{
		RU: "Здравствуйте! Увидел ваше объявление в Karvon ({ссылка}): {маршрут}. Заявка ещё актуальна?",
		UZ: "Assalomu alaykum! E’loningizni Karvonda ({ссылка}) ko‘rdim: {маршрут}. Yuk hali ham bormi?",
	}
	if b := strings.TrimPrefix(strings.TrimSpace(botUsername), "@"); b != "" {
		m.Link = "@" + b
	}
	return m
}

var (
	tgNick   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{3,31}$`)
	tgInvite = regexp.MustCompile(`^\+[A-Za-z0-9_-]{10,40}$`)
	braces   = regexp.MustCompile(`\{[^{}]*\}`)
)

// Normalize проверяет текст и приводит ссылку к одному виду. Ошибку показываем человеку как есть.
func (m AdMessage) Normalize() (AdMessage, error) {
	m.RU, m.UZ = strings.TrimSpace(m.RU), strings.TrimSpace(m.UZ)
	if m.RU == "" || m.UZ == "" {
		return m, errors.New("Заполните текст на русском и на узбекском.")
	}
	for _, t := range []string{m.RU, m.UZ} {
		if len([]rune(t)) > adMessageMax {
			return m, errors.New("Текст длиннее 600 знаков, сократите его.")
		}
		for _, b := range braces.FindAllString(t, -1) {
			if b != AdMessageRoute && b != AdMessageLink {
				return m, errors.New("Не знаю, что подставить вместо " + b + ". Можно {маршрут} и {ссылка}.")
			}
		}
	}
	link := strings.TrimSpace(m.Link)
	for _, p := range []string{"https://", "http://", "www.", "t.me/", "telegram.me/", "@"} {
		link = strings.TrimPrefix(link, p)
	}
	link = strings.TrimSuffix(link, "/")
	switch {
	case link == "":
		m.Link = ""
	case tgInvite.MatchString(link):
		m.Link = "https://t.me/" + link
	case tgNick.MatchString(link):
		m.Link = "@" + link
	default:
		return m, errors.New("Ссылка должна вести в Telegram: @ник канала или https://t.me/…")
	}
	return m, nil
}
