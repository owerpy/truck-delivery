package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/jwt"
)

func TestLastSeenVersion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	got := make(chan entity.Visit, 10)
	svc := jwt.NewService("секрет")
	r := gin.New()
	r.Use(LastSeen(func(_ uuid.UUID, v entity.Visit) { got <- v }))
	r.GET("/open", WhoAmI(svc), func(c *gin.Context) { c.Status(200) })
	r.GET("/closed", Auth(svc), func(c *gin.Context) { c.Status(200) })
	id := uuid.New()
	live, _ := svc.Generate(id, entity.RoleDriver, time.Hour)
	stale, _ := svc.GenerateAt(uuid.New(), entity.RoleDriver, time.Now().Add(-48*time.Hour), time.Hour)
	alien, _ := jwt.NewService("чужой").Generate(uuid.New(), entity.RoleDriver, time.Hour)
	call := func(path, tok, app string) int {
		q := httptest.NewRequest(http.MethodGet, path, nil)
		q.Header.Set("X-Client", "app")
		q.Header.Set("X-App", app)
		if tok != "" {
			q.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		return w.Code
	}
	want := func(name string, v *entity.Visit) {
		t.Helper()
		select {
		case g := <-got:
			if v == nil || g != *v {
				t.Errorf("%s: записали %+v", name, g)
			}
		case <-time.After(150 * time.Millisecond):
			if v != nil {
				t.Errorf("%s: не записали", name)
			}
		}
	}
	v := func(s string, b int) *entity.Visit {
		return &entity.Visit{Source: "app", Platform: "android", Version: s, Build: b}
	}
	call("/closed", live, "android/1.0.5+7")
	want("первый заход", v("1.0.5", 7))
	call("/closed", live, "android/1.0.5+7")
	want("та же версия через секунду", nil)
	call("/closed", live, "")
	want("запрос без версии не сбивает", nil)
	call("/closed", live, "android/1.0.6+8")
	want("обновился", v("1.0.6", 8))
	if code := call("/open", stale, "android/1.0.5+7"); code != 200 {
		t.Errorf("открытый адрес: %d", code)
	}
	want("вход просрочен, но человека узнали", v("1.0.5", 7))
	if code := call("/closed", stale, "android/1.0.5+7"); code != 401 {
		t.Errorf("просроченный вход пустили: %d", code)
	}
	want("отказ", nil)
	if code := call("/open", alien, "android/1.0.5+7"); code != 200 {
		t.Errorf("чужая подпись на открытом адресе: %d", code)
	}
	want("чужая подпись", nil)
	call("/open", "", "android/1.0.5+7")
	want("без входа", nil)

	for h, ok := range map[string]bool{"android/1.0.5+7": true, "ios/2.1+10": true, "android/1.0.5": false, "win/1.0+1": false,
		"android/1.0.5+0": false, "android/<b>+7": false, "": false} {
		if g := appVersion(h); (g.Build > 0) != ok {
			t.Errorf("%q: %+v", h, g)
		}
	}
}
