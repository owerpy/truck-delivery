package middleware

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// touchInterval — чаще этого в базу не пишем: отметка нужна для админки,
// точность до нескольких минут достаточна, а запись на каждый запрос
// создавала бы лишнюю нагрузку.
const touchInterval = 5 * time.Minute

type seenCache struct {
	mu   sync.Mutex
	last map[uuid.UUID]time.Time
}

// LastSeen обновляет отметку активности пользователя.
// Запись идёт в фоне — ответ пользователю не ждёт базы.
func LastSeen(touch func(uuid.UUID, string)) gin.HandlerFunc {
	cache := &seenCache{last: map[uuid.UUID]time.Time{}}
	return func(c *gin.Context) {
		c.Next()

		v, ok := c.Get(CtxUserID)
		if !ok {
			return
		}
		id, ok := v.(uuid.UUID)
		if !ok {
			return
		}
		// Клиент сам сообщает, откуда пришёл: мини-апп или приложение.
		// Telegram такую информацию не отдаёт, поэтому полагаемся на заголовок.
		source := c.GetHeader("X-Client")
		switch source {
		case "tma", "app":
		default:
			source = ""
		}

		now := time.Now()
		cache.mu.Lock()
		if t, seen := cache.last[id]; seen && now.Sub(t) < touchInterval {
			cache.mu.Unlock()
			return
		}
		cache.last[id] = now
		cache.mu.Unlock()

		go touch(id, source)
	}
}
