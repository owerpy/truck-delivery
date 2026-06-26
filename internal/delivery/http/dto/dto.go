package dto

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ─── Generic response helpers ─────────────────────────────────────────────────

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"data": data})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, gin.H{"data": data})
}

func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func Fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg})
}

func BadRequest(c *gin.Context, msg string)  { Fail(c, http.StatusBadRequest, msg) }
func Unauthorized(c *gin.Context)            { Fail(c, http.StatusUnauthorized, "unauthorized") }
func Forbidden(c *gin.Context)               { Fail(c, http.StatusForbidden, "forbidden") }
func NotFound(c *gin.Context)                { Fail(c, http.StatusNotFound, "not found") }
func Internal(c *gin.Context, err error)     { Fail(c, http.StatusInternalServerError, err.Error()) }

// ─── Auth DTOs ────────────────────────────────────────────────────────────────

type SendOTPRequest struct {
	Phone string `json:"phone" binding:"required,min=9,max=20"`
}

type VerifyOTPRequest struct {
	Phone string `json:"phone" binding:"required"`
	Code  string `json:"code"  binding:"required,len=6"`
}

type RegisterCustomerRequest struct {
	Phone       string  `json:"phone"        binding:"required"`
	FullName    string  `json:"full_name"    binding:"required"`
	CompanyName *string `json:"company_name"`
	Region      string  `json:"region"       binding:"required"`
	UserType    string  `json:"user_type"    binding:"required,oneof=individual legal"`
}

type RegisterDriverRequest struct {
	Phone       string  `json:"phone"        binding:"required"`
	FullName    string  `json:"full_name"    binding:"required"`
	Region      string  `json:"region"       binding:"required"`
	LicenseNo   string  `json:"license_no"   binding:"required"`
	VehicleType string  `json:"vehicle_type" binding:"required"`
	CapacityKg  float64 `json:"capacity_kg"  binding:"required,gt=0"`
	VolumeM3    float64 `json:"volume_m3"    binding:"required,gt=0"`
	PlateNumber string  `json:"plate_number" binding:"required"`
	Model       string  `json:"model"        binding:"required"`
}

type RegisterFleetOwnerRequest struct {
	Phone       string `json:"phone"        binding:"required"`
	FullName    string `json:"full_name"    binding:"required"`
	CompanyName string `json:"company_name" binding:"required"`
	Region      string `json:"region"       binding:"required"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// ─── Order DTOs ───────────────────────────────────────────────────────────────

type CreateOrderRequest struct {
	LoadAddress    string  `json:"load_address"    binding:"required"`
	UnloadAddress  string  `json:"unload_address"  binding:"required"`
	CargoDesc      string  `json:"cargo_desc"`
	WeightKg       float64 `json:"weight_kg"       binding:"required,gt=0"`
	VolumeM3       float64 `json:"volume_m3"       binding:"required,gt=0"`
	VehicleTypeReq string  `json:"vehicle_type"    binding:"required"`
	DeliveryType   string  `json:"delivery_type"   binding:"required,oneof=local international"`
	ScheduledAt    *string `json:"scheduled_at"`   // ISO8601, nil для международных без даты
}

type OrderResponse struct {
	ID             string  `json:"id"`
	CustomerID     string  `json:"customer_id"`
	LoadAddress    string  `json:"load_address"`
	UnloadAddress  string  `json:"unload_address"`
	CargoDesc      string  `json:"cargo_desc"`
	WeightKg       float64 `json:"weight_kg"`
	VolumeM3       float64 `json:"volume_m3"`
	VehicleType    string  `json:"vehicle_type"`
	DeliveryType   string  `json:"delivery_type"`
	ScheduledAt    *string `json:"scheduled_at"`
	Status         string  `json:"status"`
<<<<<<< HEAD
=======
	TotalCost      *float64 `json:"total_cost"`
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
	CreatedAt      string  `json:"created_at"`
}

// ─── Rating DTOs ──────────────────────────────────────────────────────────────

type RateDriverRequest struct {
	OrderID  string `json:"order_id"  binding:"required,uuid"`
	DriverID string `json:"driver_id" binding:"required,uuid"`
	Score    int    `json:"score"     binding:"required,min=1,max=5"`
	Comment  string `json:"comment"`
}

type RatingSummaryResponse struct {
	DriverID     string  `json:"driver_id"`
	Average      float64 `json:"average"`
	TotalRatings int     `json:"total_ratings"`
<<<<<<< HEAD
}
=======
}
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
