// Package watch следит, чтобы объявления из каналов не перестали приходить незаметно.
package watch

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// Source – что известно о доске и кого предупреждать.
type Source interface {
	LastAdAt(ctx context.Context) (*time.Time, error)
	AdsSilent(ctx context.Context) (bool, error)
	SetAdsSilent(ctx context.Context, v bool) error
	OwnerChats(ctx context.Context) ([]int64, error)
}

// Sender – бот.
type Sender interface {
	SendMessage(ctx context.Context, chatID int64, text string) error
}

const (
	// quiet – сколько доска может молчать. Обычные перерывы бывают до четырёх с половиной часов.
	quiet = 6 * time.Hour
	// Тревожим только днём.
	fromHour, toHour = 9, 22
	tick             = 10 * time.Minute
)

var tashkent = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Tashkent"); err == nil {
		return l
	}
	return time.FixedZone("UZT", 5*3600)
}()

// CheckAds – одна проверка: предупредить один раз и один раз сообщить, что всё снова идёт.
func CheckAds(ctx context.Context, src Source, bot Sender, now time.Time) error {
	if h := now.In(tashkent).Hour(); h < fromHour || h >= toHour {
		return nil
	}
	last, err := src.LastAdAt(ctx)
	if err != nil {
		return err
	}
	warned, err := src.AdsSilent(ctx)
	if err != nil {
		return err
	}
	silent := last == nil || now.Sub(*last) > quiet
	if silent == warned {
		return nil
	}
	text := "✅ Karvon: объявления из каналов снова приходят."
	if silent {
		text = "⚠️ Karvon: новых объявлений из каналов нет больше 6 часов."
		if last != nil {
			text += "\nПоследнее пришло " + last.In(tashkent).Format("02.01 в 15:04") + "."
		}
		text += "\nПохоже, остановился сборщик объявлений. Как только они пойдут снова, я напишу."
	}
	chats, err := src.OwnerChats(ctx)
	if err != nil {
		return err
	}
	if len(chats) == 0 {
		return nil // некому писать: отметку не ставим, предупредим, когда владелец появится
	}
	var sent bool
	for _, id := range chats {
		if e := bot.SendMessage(ctx, id, text); e != nil {
			err = e
		} else {
			sent = true
		}
	}
	if !sent {
		return err // повторим через десять минут
	}
	return src.SetAdsSilent(ctx, silent)
}

// StartAds – проверка каждые десять минут.
func StartAds(ctx context.Context, src Source, bot Sender, log *zap.Logger, every time.Duration) {
	if every <= 0 {
		every = tick
	}
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := CheckAds(ctx, src, bot, time.Now()); err != nil && log != nil {
					log.Warn("проверка, идут ли объявления", zap.Error(err))
				}
			}
		}
	}()
}
