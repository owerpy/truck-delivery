package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type DocumentHandler struct {
	repo       repository.DocumentRepository
	driverRepo repository.DriverRepository
}

func NewDocumentHandler(repo repository.DocumentRepository, driverRepo repository.DriverRepository) *DocumentHandler {
	return &DocumentHandler{repo: repo, driverRepo: driverRepo}
}

func (h *DocumentHandler) ListMy(c *gin.Context) {
	profile, err := h.driverRepo.GetByUserID(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		dto.NotFound(c)
		return
	}
	docs, err := h.repo.ListByDriver(c.Request.Context(), profile.ID)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	out := make([]gin.H, 0, len(docs))
	for _, d := range docs {
		var expiry *string
		if d.ExpiryDate != nil {
			s := d.ExpiryDate.Format("2006-01-02")
			expiry = &s
		}
		out = append(out, gin.H{
			"id":          d.ID.String(),
			"doc_type":    d.DocType,
			"doc_number":  d.DocNumber,
			"expiry_date": expiry,
			"file_url":    d.FileURL,
			"status":      d.Status,
			"created_at":  d.CreatedAt.Format(time.RFC3339),
		})
	}
	dto.OK(c, out)
}

func (h *DocumentHandler) AddMy(c *gin.Context) {
	var req struct {
		DocType    string  `json:"doc_type"   binding:"required"`
		DocNumber  string  `json:"doc_number"`
		ExpiryDate *string `json:"expiry_date"`
		FileURL    *string `json:"file_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	profile, err := h.driverRepo.GetByUserID(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		dto.NotFound(c)
		return
	}
	var expiry *time.Time
	if req.ExpiryDate != nil && *req.ExpiryDate != "" {
		t, perr := time.Parse("2006-01-02", *req.ExpiryDate)
		if perr != nil {
			dto.BadRequest(c, "invalid expiry_date, use YYYY-MM-DD")
			return
		}
		expiry = &t
	}
	d := entity.NewDriverDocument(profile.ID, req.DocType, req.DocNumber, expiry, req.FileURL)
	if err := h.repo.Create(c.Request.Context(), d); err != nil {
		dto.Internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{"id": d.ID.String(), "status": d.Status}})
}
