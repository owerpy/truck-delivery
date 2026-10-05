package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/repository/postgres"
)

type AppReleaseHandler struct {
	repo *postgres.AppReleaseRepo
}

func NewAppReleaseHandler(repo *postgres.AppReleaseRepo) *AppReleaseHandler {
	return &AppReleaseHandler{repo: repo}
}

func releaseJSON(a *entity.AppRelease) gin.H {
	return gin.H{
		"id": a.ID.String(), "platform": a.Platform, "version": a.Version,
		"build_number": a.BuildNumber, "min_version": a.MinVersion,
		"store_url": a.StoreURL, "file_url": a.FileURL, "notes": a.Notes,
		"is_published": a.IsPublished,
		"created_at":   a.CreatedAt.Format(time.RFC3339),
	}
}

// GET /app/version?platform=android&build=12
// Публичный: приложение спрашивает при запуске, есть ли обновление.
func (h *AppReleaseHandler) Check(c *gin.Context) {
	platform := strings.ToLower(c.DefaultQuery("platform", "android"))
	if platform != "android" && platform != "ios" {
		platform = "android"
	}
	current, _ := strconv.Atoi(c.Query("build"))

	rel, err := h.repo.Latest(c.Request.Context(), platform)
	if err != nil {
		// Версия ещё не заведена — это не ошибка, просто обновлять нечего.
		dto.OK(c, gin.H{"update_available": false})
		return
	}
	out := releaseJSON(rel)
	out["update_available"] = current > 0 && rel.BuildNumber > current
	// Обязательное обновление: текущая сборка ниже минимально поддерживаемой.
	out["force"] = false
	if minBuild, e := strconv.Atoi(rel.MinVersion); e == nil && current > 0 {
		out["force"] = current < minBuild
	}
	dto.OK(c, out)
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

// POST /admin/app/releases
func (h *AppReleaseHandler) Create(c *gin.Context) {
	var req struct {
		Platform    string `json:"platform" binding:"required"`
		Version     string `json:"version" binding:"required"`
		BuildNumber int    `json:"build_number" binding:"required"`
		MinVersion  string `json:"min_version"`
		StoreURL    string `json:"store_url"`
		FileURL     string `json:"file_url"`
		Notes       string `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	rel := &entity.AppRelease{
		ID: uuid.New(), Platform: strings.ToLower(req.Platform), Version: req.Version,
		BuildNumber: req.BuildNumber, MinVersion: req.MinVersion,
		StoreURL: req.StoreURL, FileURL: req.FileURL, Notes: req.Notes,
		IsPublished: true,
	}
	if err := h.repo.Create(c.Request.Context(), rel); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	dto.Created(c, releaseJSON(rel))
}

// DELETE /admin/app/releases/:id
func (h *AppReleaseHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "bad id")
		return
	}
	if err := h.repo.Delete(c.Request.Context(), id); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	dto.OK(c, gin.H{"ok": true})
}
