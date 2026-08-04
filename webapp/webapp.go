// Package webapp встраивает фронтенды прямо в бинарник:
//   /tma/   — собранный Telegram Mini App (dist/)
//   /admin/ — админ-панель (admin/index.html)
// Деплой фронта = деплой бэкенда: один образ, один pull.
package webapp

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed all:dist
var distFS embed.FS

//go:embed admin/index.html
var adminFS embed.FS

// Register вешает маршруты мини-аппа, админ-панели и служебный /api/v1/meta.
func Register(e *gin.Engine, botUsername string) {
	registerAdmin(e)

	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return
	}
	fileServer := http.FileServer(http.FS(sub))

	e.GET("/tma", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/tma/") })
	e.GET("/tma/*any", func(c *gin.Context) {
		p := strings.TrimPrefix(c.Param("any"), "/")
		if p != "" {
			if f, openErr := sub.Open(p); openErr == nil {
				_ = f.Close()
				c.Request.URL.Path = "/" + p
				fileServer.ServeHTTP(c.Writer, c.Request)
				return
			}
		}
		// SPA fallback: любой внутренний маршрут → index.html
		c.Request.URL.Path = "/"
		fileServer.ServeHTTP(c.Writer, c.Request)
	})

	// Метаданные для мини-аппа (имя бота из env — фронт не пересобирается).
	e.GET("/api/v1/meta", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"bot_username": botUsername}})
	})
}

// registerAdmin отдаёт встроенную админ-панель по /admin/.
// Панель — один HTML-файл; вход в неё по OTP админа, данные тянет из /api/v1.
func registerAdmin(e *gin.Engine) {
	page, err := adminFS.ReadFile("admin/index.html")
	if err != nil {
		return
	}
	serve := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "text/html; charset=utf-8", page)
	}
	e.GET("/admin", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/admin/") })
	e.GET("/admin/", serve)
}
