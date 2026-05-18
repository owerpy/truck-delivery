package handler

import "github.com/gin-gonic/gin"

type SwaggerHandler struct{}

func NewSwaggerHandler() *SwaggerHandler { return &SwaggerHandler{} }

func (h *SwaggerHandler) Register(e *gin.Engine) {
	e.GET("/swagger/*any", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "Swagger UI - configure docs"})
	})
}
