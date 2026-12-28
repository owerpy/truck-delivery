package handler

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type AppReleaseStore interface {
	Latest(ctx context.Context, platform string) (*entity.AppRelease, error)
	RequiredAfter(ctx context.Context, platform string, build int) (bool, error)
	List(ctx context.Context) ([]*entity.AppRelease, error)
	Create(ctx context.Context, a *entity.AppRelease) error
	SetFlags(ctx context.Context, id uuid.UUID, published, required bool) (*entity.AppRelease, error)
	Delete(ctx context.Context, id uuid.UUID) error
	Usage(ctx context.Context, days int) (*entity.AppUsage, error)
}

type AppReleaseHandler struct {
	repo AppReleaseStore
}

func NewAppReleaseHandler(repo AppReleaseStore) *AppReleaseHandler {
	return &AppReleaseHandler{repo: repo}
}

func releaseJSON(a *entity.AppRelease) gin.H {
	return gin.H{
		"id": a.ID.String(), "platform": a.Platform, "version": a.Version,
		"build_number": a.BuildNumber, "required": a.MinVersion == strconv.Itoa(a.BuildNumber),
		"store_url": a.StoreURL, "file_url": a.FileURL, "notes": a.Notes, "notes_uz": a.NotesUz,
		"is_published": a.IsPublished,
		"created_at":   a.CreatedAt.Format(time.RFC3339),
	}
}

// Эти сборки уже спрашивают об обновлении, но версию в каждом запросе ещё не
// называют. С 1.0.5 приложение само шлёт заголовок X-App.
var firstAsking = map[int]string{5: "1.0.3", 6: "1.0.4"}

// GET /admin/app/usage – сколько людей на какой версии за последние 30 дней.
func (h *AppReleaseHandler) Usage(c *gin.Context) {
	u, err := h.repo.Usage(c.Request.Context(), 30)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, u)
}

// GET /app/version?platform=android&build=12
// Публичный: приложение спрашивает при запуске, есть ли обновление.
func (h *AppReleaseHandler) Check(c *gin.Context) {
	platform := strings.ToLower(c.DefaultQuery("platform", "android"))
	if platform != "ios" {
		platform = "android"
	}
	none := gin.H{"update_available": false, "force": false}
	current, _ := strconv.Atoi(c.Query("build"))
	if current <= 0 {
		dto.OK(c, none)
		return
	}
	if v, ok := firstAsking[current]; ok && platform == "android" {
		c.Set(middleware.CtxApp, entity.Visit{Source: "app", Platform: platform, Version: v, Build: current})
	}
	rel, err := h.repo.Latest(c.Request.Context(), platform)
	if errors.Is(err, pgx.ErrNoRows) {
		dto.OK(c, none) // версий ещё нет — обновлять нечего
		return
	}
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if rel.BuildNumber <= current {
		dto.OK(c, none)
		return
	}
	force, err := h.repo.RequiredAfter(c.Request.Context(), platform, current)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{
		"update_available": true, "force": force,
		"version": rel.Version, "build_number": rel.BuildNumber,
		"store_url": rel.StoreURL, "file_url": rel.FileURL,
		"notes": rel.Notes, "notes_uz": rel.NotesUz,
	})
}

// GET /admin/app/releases
func (h *AppReleaseHandler) List(c *gin.Context) {
	list, err := h.repo.List(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, a := range list {
		out = append(out, releaseJSON(a))
	}
	dto.OK(c, out)
}

var releaseVersionRe = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){1,3}$`)

type releaseInput struct {
	Platform    string `json:"platform"`
	Version     string `json:"version"`
	BuildNumber int    `json:"build_number"`
	Required    bool   `json:"required"`
	StoreURL    string `json:"store_url"`
	FileURL     string `json:"file_url"`
	Notes       string `json:"notes"`
	NotesUz     string `json:"notes_uz"`
}

// check — ссылки только https: окно с нерабочей ссылкой, да ещё обязательное,
// заперло бы людей в приложении.
func (r *releaseInput) check() string {
	for _, p := range []*string{&r.Platform, &r.Version, &r.StoreURL, &r.FileURL, &r.Notes, &r.NotesUz} {
		*p = strings.TrimSpace(*p)
	}
	link := func(s string) bool {
		u, err := url.Parse(s)
		return err == nil && u.Scheme == "https" && strings.Contains(u.Host, ".") && len(s) <= 1000
	}
	switch {
	case r.Platform != "android" && r.Platform != "ios":
		return "Выберите Android или iPhone."
	case !releaseVersionRe.MatchString(r.Version):
		return "Версия пишется цифрами через точку, например 1.0.3."
	case r.BuildNumber < 1 || r.BuildNumber > 2_000_000_000:
		return "Укажите номер сборки: целое число больше нуля."
	case r.StoreURL == "" && r.FileURL == "":
		return "Нужна ссылка, откуда обновляться."
	case r.Platform == "ios" && r.StoreURL == "":
		return "Для iPhone нужна ссылка в App Store: файлом там не обновиться."
	case r.StoreURL != "" && !link(r.StoreURL), r.FileURL != "" && !link(r.FileURL):
		return "Ссылка должна начинаться с https://"
	case utf8.RuneCountInString(r.Notes) > 600 || utf8.RuneCountInString(r.NotesUz) > 600:
		return "Слишком длинный список нового: до 600 символов на каждом языке."
	}
	return ""
}

// POST /admin/app/releases
func (h *AppReleaseHandler) Create(c *gin.Context) {
	var req releaseInput
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "Проверьте поля версии.")
		return
	}
	if msg := req.check(); msg != "" {
		dto.BadRequest(c, msg)
		return
	}
	rel := &entity.AppRelease{
		ID: uuid.New(), Platform: req.Platform, Version: req.Version, BuildNumber: req.BuildNumber,
		StoreURL: req.StoreURL, FileURL: req.FileURL, Notes: req.Notes, NotesUz: req.NotesUz,
		IsPublished: true, CreatedAt: time.Now(),
	}
	if req.Required {
		rel.MinVersion = strconv.Itoa(req.BuildNumber)
	}
	if err := h.repo.Create(c.Request.Context(), rel); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			dto.BadRequest(c, "Сборка с таким номером уже добавлена.")
			return
		}
		dto.Internal(c, err)
		return
	}
	dto.Created(c, releaseJSON(rel))
}

// PATCH /admin/app/releases/:id {is_published, required}
func (h *AppReleaseHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	var req struct {
		Published *bool `json:"is_published"`
		Required  *bool `json:"required"`
	}
	if err != nil || c.ShouldBindJSON(&req) != nil || req.Published == nil || req.Required == nil {
		dto.BadRequest(c, "Не понял, что изменить у версии.")
		return
	}
	rel, err := h.repo.SetFlags(c.Request.Context(), id, *req.Published, *req.Required)
	if errors.Is(err, pgx.ErrNoRows) {
		dto.BadRequest(c, "Такой версии уже нет. Обновите страницу.")
		return
	}
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, releaseJSON(rel))
}

// DELETE /admin/app/releases/:id
func (h *AppReleaseHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "bad id")
		return
	}
	if err := h.repo.Delete(c.Request.Context(), id); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"ok": true})
}
