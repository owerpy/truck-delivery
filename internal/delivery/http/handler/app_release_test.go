package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type fakeReleases struct {
	AppReleaseStore
	latest *entity.AppRelease
	need   int // обязательная сборка
	err    error
	made   *entity.AppRelease
}

func (f *fakeReleases) Latest(context.Context, string) (*entity.AppRelease, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.latest == nil {
		return nil, pgx.ErrNoRows
	}
	return f.latest, nil
}
func (f *fakeReleases) RequiredAfter(_ context.Context, _ string, build int) (bool, error) {
	return f.need > build, nil
}
func (f *fakeReleases) Create(_ context.Context, a *entity.AppRelease) error { f.made = a; return nil }

func releaseCall(f *fakeReleases, method, path, body string) (int, map[string]any) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewAppReleaseHandler(f)
	r.GET("/v", h.Check)
	r.POST("/r", h.Create)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out.Data
}

func TestAppVersionCheck(t *testing.T) {
	rel := &entity.AppRelease{ID: uuid.New(), Platform: "android", Version: "1.0.4", BuildNumber: 6, FileURL: "https://a.uz/k.apk", Notes: "ру", NotesUz: "uz"}
	for _, c := range []struct {
		name      string
		f         *fakeReleases
		q         string
		avail, fc bool
	}{
		{"версий нет", &fakeReleases{}, "?build=5", false, false},
		{"стоит последняя", &fakeReleases{latest: rel, need: 6}, "?build=6", false, false},
		{"стоит новее", &fakeReleases{latest: rel, need: 6}, "?build=7", false, false},
		{"обычная", &fakeReleases{latest: rel}, "?build=5", true, false},
		{"обязательная", &fakeReleases{latest: rel, need: 6}, "?build=5", true, true},
		{"обязательной была прошлая", &fakeReleases{latest: rel, need: 5}, "?build=3", true, true},
		{"прошлая обязательная уже стоит", &fakeReleases{latest: rel, need: 5}, "?build=5", true, false},
		{"без номера сборки", &fakeReleases{latest: rel, need: 6}, "", false, false},
		{"мусор вместо номера", &fakeReleases{latest: rel, need: 6}, "?build=abc", false, false},
	} {
		code, d := releaseCall(c.f, http.MethodGet, "/v"+c.q, "")
		if code != 200 || d["update_available"] != c.avail || d["force"] != c.fc {
			t.Errorf("%s: %d %v", c.name, code, d)
		}
		if c.avail && (d["file_url"] != rel.FileURL || d["notes_uz"] != "uz" || d["build_number"] != 6.0) {
			t.Errorf("%s: неполный ответ %v", c.name, d)
		}
	}
	if code, _ := releaseCall(&fakeReleases{err: errors.New("db")}, http.MethodGet, "/v?build=1", ""); code != 500 {
		t.Errorf("ошибка базы: %d", code)
	}
}

func TestAppReleaseCreate(t *testing.T) {
	ok := `{"platform":"android","version":"1.0.4","build_number":6,"file_url":"https://a.uz/k.apk"}`
	for body, want := range map[string]int{
		ok: 201,
		strings.Replace(ok, "https:", "http:", 1):                           400,
		strings.Replace(ok, "https://a.uz/k.apk", "javascript:alert(1)", 1): 400,
		strings.Replace(ok, "https://a.uz/k.apk", "", 1):                    400,
		strings.Replace(ok, "1.0.4", "новая", 1):                            400,
		strings.Replace(ok, `:6`, `:0`, 1):                                  400,
		strings.Replace(ok, "android", "ios", 1):                            400, // файлом на iPhone не обновиться
		strings.Replace(ok, "android", "windows", 1):                        400,
		`{`: 400,
	} {
		if code, _ := releaseCall(&fakeReleases{}, http.MethodPost, "/r", body); code != want {
			t.Errorf("%s: %d, ждали %d", body, code, want)
		}
	}
	f := &fakeReleases{}
	releaseCall(f, http.MethodPost, "/r", strings.Replace(ok, "{", `{"required":true,`, 1))
	if f.made == nil || f.made.MinVersion != "6" || !f.made.IsPublished {
		t.Fatalf("обязательная: %+v", f.made)
	}
}

// 1.0.3 и 1.0.4 называют только номер сборки, и только в этом запросе.
func TestFirstAskingBuildsAreCounted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for q, want := range map[string]entity.Visit{
		"?platform=android&build=5": {Source: "app", Platform: "android", Version: "1.0.3", Build: 5},
		"?platform=android&build=6": {Source: "app", Platform: "android", Version: "1.0.4", Build: 6},
		"?platform=ios&build=6":     {},
		"?platform=android&build=9": {},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/v"+q, nil)
		NewAppReleaseHandler(&fakeReleases{}).Check(c)
		v, _ := c.Get(middleware.CtxApp)
		if got, _ := v.(entity.Visit); got != want {
			t.Errorf("%s: %+v", q, got)
		}
	}
}
