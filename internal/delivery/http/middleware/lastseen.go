package middleware

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/jwt"
)

// touchInterval — чаще этого в базу не пишем: отметка нужна для админки,
// точность до нескольких минут достаточна, а запись на каждый запрос
// создавала бы лишнюю нагрузку.
const touchInterval = 5 * time.Minute

type seenMark struct {
	at    time.Time
	build int
}

type seenCache struct {
	mu   sync.Mutex
	last map[uuid.UUID]seenMark
}

// CtxApp — версия приложения, которую узнал сам обработчик (entity.Visit).
const CtxApp = "app_visit"

// LastSeen обновляет отметку активности пользователя.
// Запись идёт в фоне — ответ пользователю не ждёт базы.
func LastSeen(touch func(uuid.UUID, entity.Visit)) gin.HandlerFunc {
	cache := &seenCache{last: map[uuid.UUID]seenMark{}}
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
		visit := appVersion(c.GetHeader("X-App"))
		if known, ok := c.Get(CtxApp); ok && visit.Version == "" {
			visit, _ = known.(entity.Visit)
		}
		// Клиент сам сообщает, откуда пришёл: мини-апп или приложение.
		// Telegram такую информацию не отдаёт, поэтому полагаемся на заголовок.
		switch s := c.GetHeader("X-Client"); s {
		case "tma", "app":
			visit.Source = s
		}

		now := time.Now()
		cache.mu.Lock()
		// Обновил приложение — отмечаем сразу, не дожидаясь пяти минут.
		if m, seen := cache.last[id]; seen && now.Sub(m.at) < touchInterval && (visit.Build == 0 || visit.Build == m.build) {
			cache.mu.Unlock()
			return
		}
		build := visit.Build
		if build == 0 {
			build = cache.last[id].build
		}
		cache.last[id] = seenMark{at: now, build: build}
		cache.mu.Unlock()

		go touch(id, visit)
	}
}

// X-App: android/1.0.5+7
var appVersionRe = regexp.MustCompile(`^(android|ios)/(\d{1,4}(?:\.\d{1,4}){1,3})\+(\d{1,9})$`)

func appVersion(h string) entity.Visit {
	m := appVersionRe.FindStringSubmatch(h)
	if m == nil {
		return entity.Visit{}
	}
	build, _ := strconv.Atoi(m[3])
	if build == 0 {
		return entity.Visit{}
	}
	return entity.Visit{Platform: m[1], Version: m[2], Build: build}
}

// WhoAmI узнаёт человека на открытом адресе, никого не отклоняя. Подходит и
// просроченный токен: приложение спрашивает о новой версии раньше, чем продлит
// вход. Прав это не даёт — только отметка, кто заходил.
func WhoAmI(jwtSvc *jwt.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		if tok, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok {
			if claims, err := jwtSvc.ParseExpired(tok); err == nil {
				c.Set(CtxUserID, claims.UserID)
			}
		}
		c.Next()
	}
}
