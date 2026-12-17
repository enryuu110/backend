package handlers

import (
	"net/http"
	"strings"

	"lms-arya-backend/internal/config"
	"lms-arya-backend/internal/middleware"
	"lms-arya-backend/internal/models"
	"lms-arya-backend/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AuthHandler struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewAuthHandler(db *gorm.DB, cfg *config.Config) *AuthHandler {
	return &AuthHandler{db: db, cfg: cfg}
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type refreshRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid email or password format")
		return
	}

	var user models.User
	err := h.db.
		Preload("GuruProfile").
		Preload("SiswaProfile.Class").
		Where("email = ?", strings.ToLower(strings.TrimSpace(req.Email))).
		First(&user).Error
	if err != nil {
		utils.Error(c, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	if !user.IsActive {
		utils.Error(c, http.StatusForbidden, "Account is deactivated")
		return
	}

	if !utils.CheckPassword(user.PasswordHash, req.Password) {
		utils.Error(c, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	accessToken, err := utils.GenerateToken(user.ID, user.Email, user.Role, h.cfg.JWTSecret, h.cfg.JWTExpiresHours)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to generate access token")
		return
	}

	refreshToken, err := utils.GenerateToken(user.ID, user.Email, user.Role, h.cfg.JWTRefreshSecret, h.cfg.JWTRefreshHours)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to generate refresh token")
		return
	}

	utils.Success(c, http.StatusOK, "Login successful", gin.H{
		"accessToken":  accessToken,
		"refreshToken": refreshToken,
		"user":         user,
	})
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "Refresh token is required")
		return
	}

	claims, err := utils.ParseToken(req.RefreshToken, h.cfg.JWTRefreshSecret)
	if err != nil {
		utils.Error(c, http.StatusUnauthorized, "Invalid or expired refresh token")
		return
	}

	var user models.User
	if err := h.db.First(&user, claims.UserID).Error; err != nil || !user.IsActive {
		utils.Error(c, http.StatusUnauthorized, "User not found or inactive")
		return
	}

	accessToken, err := utils.GenerateToken(user.ID, user.Email, user.Role, h.cfg.JWTSecret, h.cfg.JWTExpiresHours)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to generate access token")
		return
	}

	utils.Success(c, http.StatusOK, "Token refreshed", gin.H{
		"accessToken": accessToken,
	})
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID, exists := c.Get(middleware.ContextUserIDKey)
	if !exists {
		utils.Error(c, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var user models.User
	err := h.db.
		Preload("GuruProfile").
		Preload("SiswaProfile.Class.Major").
		First(&user, userID).Error
	if err != nil {
		utils.Error(c, http.StatusNotFound, "User not found")
		return
	}

	utils.Success(c, http.StatusOK, "User profile", user)
}
