// Package webapp встраивает фронтенды прямо в бинарник:
//
//	/tma/   — собранный Telegram Mini App (dist/)
//	/admin/ — админ-панель (admin/index.html)
//
// Деплой фронта = деплой бэкенда: один образ, один pull.
package webapp

import (
	"embed"
	"html/template"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

//go:embed all:dist
var distFS embed.FS

//go:embed admin/index.html
var adminFS embed.FS

//go:embed pages/*.html
var pagesFS embed.FS

// Шрифт мини-аппа (Manrope) лежит рядом со сборкой; без этого тип угадывается как octet-stream.
func init() { _ = mime.AddExtensionType(".woff2", "font/woff2") }

// Register вешает маршруты мини-аппа, админ-панели и служебный /api/v1/meta.
func Register(e *gin.Engine, botUsername string) {
	registerAdmin(e)
	registerPublicPages(e)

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
				// Файлы сборки с хешем в имени не меняются — пусть Telegram держит их в кэше.
				if strings.HasPrefix(p, "assets/") {
					c.Header("Cache-Control", "public, max-age=31536000, immutable")
				}
				c.Request.URL.Path = "/" + p
				fileServer.ServeHTTP(c.Writer, c.Request)
				return
			}
		}
		// SPA fallback: любой внутренний маршрут → index.html.
		// index.html не кэшируем, иначе после выкладки Telegram показывает старую версию.
		c.Header("Cache-Control", "no-cache")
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

// registerPublicPages отдаёт страницы, ссылки на которые нужны Google Play:
// политику конфиденциальности и форму удаления аккаунта. Обе должны
// открываться без установки приложения и без входа.
//
// Реквизиты владельца берём из переменных окружения: менять их по закону
// приходится, а пересобирать ради этого образ незачем.
func registerPublicPages(e *gin.Engine) {
	tpl, err := template.ParseFS(pagesFS, "pages/*.html")
	if err != nil {
		return
	}
	data := map[string]string{
		"AppName": env("APP_PUBLIC_NAME", "Truck Delivery UZ"),
		"Owner":   env("LEGAL_OWNER", "Владелец приложения — физическое лицо"),
		"Email":   env("CONTACT_EMAIL", "support@example.com"),
		"Updated": env("PRIVACY_UPDATED", time.Now().Format("02.01.2006")),
		"GeoDays": env("GEO_RETENTION_DAYS", "30"),
	}
	page := func(name string) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Status(http.StatusOK)
			c.Header("Content-Type", "text/html; charset=utf-8")
			_ = tpl.ExecuteTemplate(c.Writer, name, data)
		}
	}
	e.GET("/privacy", page("privacy.html"))
	e.GET("/account-delete", page("delete.html"))
	// Короткие синонимы: на них проще сослаться в Play Console и в письмах.
	e.GET("/privacy-policy", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/privacy")
	})
	e.GET("/delete-account", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/account-delete")
	})
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
