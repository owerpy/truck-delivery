package middleware

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/pkg/logger"
	"go.uber.org/zap"
)

// Logger логирует каждый запрос через zap
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		logger.L().Info("http",
			zap.Int("status", c.Writer.Status()),
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.Duration("latency", time.Since(start)),
			zap.String("ip", c.ClientIP()),
			// Мимо Cloudflare: так ходят старые сборки приложения и сканеры портов.
			// По этой отметке видно, можно ли закрыть порт 8080 снаружи.
			zap.Bool("direct", c.GetHeader("Cf-Ray") == ""),
		)
	}
}

// CORS разрешает кросс-доменные запросы (для Flutter Web и дашборда)
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type")
		// Без этого страница не видит Content-Disposition и сохраняет
		// выгруженный отчёт под именем «download» вместо «Пользователи <дата>.xlsx».
		c.Header("Access-Control-Expose-Headers", "Content-Disposition,X-Error-Ref")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}
