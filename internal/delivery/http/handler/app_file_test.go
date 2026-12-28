package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type listReleases struct {
	AppReleaseStore
	list []*entity.AppRelease
}

func (l listReleases) List(context.Context) ([]*entity.AppRelease, error) { return l.list, nil }

func fileServer(h *AppFileHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/up", h.Upload)
	r.GET("/download/:name", h.Download)
	return r
}

func TestAppFileRejects(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	put := func(name string, at time.Time) string {
		p := filepath.Join(dir, name)
		if os.WriteFile(p, []byte("файл"), 0o644) != nil || os.Chtimes(p, at, at) != nil {
			t.Fatal(name)
		}
		return p
	}
	used := put("Karvon-1.0.3-5-0123456789.apk", old)
	orphan := put("Karvon-1.0.2-4-0123456789.apk", old)
	fresh := put("Karvon-1.0.4-6-0123456789.apk", time.Now())
	h := NewAppFileHandler(dir, listReleases{list: []*entity.AppRelease{{FileURL: "https://a.uz/download/Karvon-1.0.3-5-0123456789.apk"}}})
	r := fileServer(h)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/up", strings.NewReader("это не apk")))
	if w.Code != 400 {
		t.Fatalf("мусор: %d %s", w.Code, w.Body)
	}
	for p, want := range map[string]bool{used: true, orphan: false, fresh: true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s: остался=%v, ждали %v", filepath.Base(p), err == nil, want)
		}
	}
	if l, _ := filepath.Glob(filepath.Join(dir, "upload-*")); len(l) != 0 {
		t.Errorf("временные файлы: %v", l)
	}
	big := httptest.NewRequest(http.MethodPost, "/up", strings.NewReader("x"))
	big.ContentLength = appFileMax + 1
	w = httptest.NewRecorder()
	if r.ServeHTTP(w, big); w.Code != 413 {
		t.Errorf("большой: %d", w.Code)
	}
	w = httptest.NewRecorder()
	if fileServer(NewAppFileHandler("", h.releases)).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/up", nil)); w.Code != 503 {
		t.Errorf("без папки: %d", w.Code)
	}
}

func TestAppFileDownload(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "files")
	_ = os.Mkdir(dir, 0o755)
	_ = os.WriteFile(filepath.Join(root, "secret.apk"), []byte("секрет"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "Karvon-1.0.3-5-0123456789.apk"), []byte("0123456789"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "upload-1"), []byte("недокачано"), 0o644)
	r := fileServer(NewAppFileHandler(dir, listReleases{}))
	get := func(path, rng string) *httptest.ResponseRecorder {
		q := httptest.NewRequest(http.MethodGet, path, nil)
		if rng != "" {
			q.Header.Set("Range", rng)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		return w
	}
	w := get("/download/Karvon-1.0.3-5-0123456789.apk", "")
	if w.Code != 200 || w.Body.String() != "0123456789" || w.Header().Get("Content-Type") != "application/vnd.android.package-archive" ||
		w.Header().Get("Content-Disposition") != `attachment; filename="Karvon-1.0.3.apk"` {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if w = get("/download/Karvon-1.0.3-5-0123456789.apk", "bytes=4-"); w.Code != 206 || w.Body.String() != "456789" {
		t.Errorf("докачка: %d %s", w.Code, w.Body)
	}
	// Так докачивает загрузчик Android: продолжение только того же файла.
	for tag, want := range map[string]int{`"Karvon-1.0.3-5-0123456789"`: 206, `"другой"`: 412} {
		q := httptest.NewRequest(http.MethodGet, "/download/Karvon-1.0.3-5-0123456789.apk", nil)
		q.Header.Set("Range", "bytes=4-")
		q.Header.Set("If-Match", tag)
		w = httptest.NewRecorder()
		if r.ServeHTTP(w, q); w.Code != want || w.Header().Get("ETag") != `"Karvon-1.0.3-5-0123456789"` {
			t.Errorf("If-Match %s: %d %v", tag, w.Code, w.Header())
		}
	}
	for _, p := range []string{"/download/upload-1", "/download/..%2Fsecret.apk", "/download/Karvon-1.0.9-9-0123456789.apk", "/download/secret.apk"} {
		if w = get(p, ""); w.Code != 404 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}
