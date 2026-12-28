package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/pkg/apk"
)

const (
	appPackage = "uz.truckdelivery"
	// Отпечаток сертификата, которым подписаны все наши сборки. Файл с другой
	// подписью телефон поверх старого приложения не поставит.
	appCertSHA = "f67db36c5fd2233f5fa4f1378f7bf6915e18ed573683524fc16096469aa2e281"
	// Больше 100 МБ не пропускает Cloudflare, через который идут запросы.
	appFileMax = 100 << 20
	appFileURL = "/download/"
)

// AppFileHandler хранит файлы приложения, пока его раздаём сами, и отдаёт их
// по постоянной ссылке. dir пуст – хранить негде, загрузка выключена.
type AppFileHandler struct {
	dir      string
	releases AppReleaseStore
	pkg, sha string
	mu       sync.Mutex // одна загрузка за раз
}

func NewAppFileHandler(dir string, releases AppReleaseStore) *AppFileHandler {
	return &AppFileHandler{dir: dir, releases: releases, pkg: appPackage, sha: appCertSHA}
}

// POST /admin/app/releases/file – тело запроса и есть файл.
func (h *AppFileHandler) Upload(c *gin.Context) {
	if h.dir == "" {
		dto.Fail(c, http.StatusServiceUnavailable, "На сервере не настроена папка для файлов.")
		return
	}
	if c.Request.ContentLength > appFileMax {
		dto.Fail(c, http.StatusRequestEntityTooLarge, "Файл больше 100 МБ, такой не загрузится.")
		return
	}
	if !h.mu.TryLock() {
		dto.Fail(c, http.StatusConflict, "Файл уже загружается. Подождите и попробуйте ещё раз.")
		return
	}
	defer h.mu.Unlock()
	// Обычный запрос живёт 15 секунд, большому файлу с телефона этого мало.
	rc := http.NewResponseController(c.Writer)
	_ = rc.SetReadDeadline(time.Now().Add(15 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(16 * time.Minute))

	if err := os.MkdirAll(h.dir, 0o755); err != nil {
		dto.Internal(c, err)
		return
	}
	h.clean(c)
	tmp, err := os.CreateTemp(h.dir, "upload-*")
	if err != nil {
		dto.Internal(c, err)
		return
	}
	defer os.Remove(tmp.Name()) // после переименования удалять уже нечего
	defer tmp.Close()

	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, sum), http.MaxBytesReader(c.Writer, c.Request.Body, appFileMax))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		dto.Fail(c, http.StatusRequestEntityTooLarge, "Файл больше 100 МБ, такой не загрузится.")
		return
	case err != nil:
		dto.BadRequest(c, "Файл не дошёл целиком. Проверьте интернет и попробуйте ещё раз.")
		return
	}
	info, err := apk.Read(tmp, size)
	switch {
	case err != nil:
		dto.BadRequest(c, "Это не файл приложения Android. Нужен файл .apk.")
		return
	case info.Package != h.pkg:
		dto.BadRequest(c, "Это другое приложение, не Karvon.")
		return
	case info.CertSHA != h.sha:
		dto.BadRequest(c, "Файл подписан другим ключом: поверх старого приложения он не встанет.")
		return
	case !releaseVersionRe.MatchString(info.Version):
		dto.BadRequest(c, "В файле непонятная версия. Она пишется цифрами через точку, например 1.0.3.")
		return
	}
	// Часть отпечатка в имени: другой файл – другая ссылка, старая копия из
	// промежуточного хранилища вместо него не придёт.
	name := fmt.Sprintf("Karvon-%s-%d-%s.apk", info.Version, info.Build, hex.EncodeToString(sum.Sum(nil))[:10])
	if err := errors.Join(tmp.Chmod(0o644), tmp.Sync(), os.Rename(tmp.Name(), filepath.Join(h.dir, name))); err != nil {
		dto.Internal(c, err)
		return
	}
	c.Set("audit_target", fmt.Sprintf("%s (%d)", info.Version, info.Build))
	dto.Created(c, gin.H{"version": info.Version, "build_number": info.Build, "size": size, "path": appFileURL + name})
}

// clean убирает файлы, которые загрузили и так и не показали, и файлы
// удалённых версий. Сутки даём на то, чтобы дозаполнить форму.
func (h *AppFileHandler) clean(c *gin.Context) {
	list, err := h.releases.List(c.Request.Context())
	if err != nil {
		return
	}
	files, _ := os.ReadDir(h.dir)
	for _, f := range files {
		st, err := f.Info()
		if err != nil || f.IsDir() || time.Since(st.ModTime()) < 24*time.Hour {
			continue
		}
		used := false
		for _, r := range list {
			used = used || strings.HasSuffix(r.FileURL, appFileURL+f.Name())
		}
		if !used {
			_ = os.Remove(filepath.Join(h.dir, f.Name()))
		}
	}
}

var appFileRe = regexp.MustCompile(`^Karvon-(\d+(?:\.\d+){1,3})-\d+-[0-9a-f]{10}\.apk$`)

// GET /download/:name – публичная раздача файла приложения.
func (h *AppFileHandler) Download(c *gin.Context) {
	m := appFileRe.FindStringSubmatch(c.Param("name"))
	if h.dir == "" || m == nil {
		dto.NotFound(c)
		return
	}
	f, err := os.Open(filepath.Join(h.dir, m[0]))
	if err != nil {
		dto.NotFound(c)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		dto.Internal(c, err)
		return
	}
	// Медленному интернету – час; оборвалось – телефон докачает с места.
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(time.Hour))
	c.Header("Content-Type", "application/vnd.android.package-archive")
	c.Header("Content-Disposition", `attachment; filename="Karvon-`+m[1]+`.apk"`)
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	// Без метки загрузчик Android не докачивает, а бросает файл после обрыва.
	// Имя содержит отпечаток содержимого, поэтому годится как метка.
	c.Header("ETag", `"`+strings.TrimSuffix(m[0], ".apk")+`"`)
	http.ServeContent(c.Writer, c.Request, m[0], st.ModTime(), f)
}
