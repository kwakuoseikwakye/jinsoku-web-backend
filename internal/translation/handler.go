package translation

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/middleware"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Handler handles translation HTTP requests
type Handler struct {
	service *Service
	logger  *logrus.Logger
}

// NewHandler creates a new translation handler
func NewHandler(service *Service, logger *logrus.Logger) *Handler {
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// RegisterRoutes sets up translation routes
func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	translation := r.Group("/translation")
	translation.Use(middleware.AuthMiddleware(&middleware.JWTConfig{
		SecretKey: "your-jwt-secret", // TODO: Get from config
		Issuer:    "jinsoku",
	}, h.logger))
	{
		translation.POST("/text", h.TranslateText)
		translation.POST("/audio", h.TranslateAudio)
		translation.GET("/languages", h.GetSupportedLanguages)
		translation.GET("/history", h.GetTranslationHistory)
		translation.PUT("/preference", h.SetUserLanguagePreference)
		translation.GET("/preference", h.GetUserLanguagePreference)
	}
}

// TranslateText translates text from source to target language
func (h *Handler) TranslateText(c *gin.Context) {
	userIDStr, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var req models.TranslationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Set user ID from context
	req.UserID = userID

	result, err := h.service.TranslateText(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to translate text: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to translate text"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"translation": result})
}

// TranslateAudio translates audio from source to target language
func (h *Handler) TranslateAudio(c *gin.Context) {
	userIDStr, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var req models.AudioTranslationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Set user ID from context
	req.UserID = userID

	result, err := h.service.TranslateAudio(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to translate audio: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to translate audio"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"translation": result})
}

// GetSupportedLanguages gets supported languages
func (h *Handler) GetSupportedLanguages(c *gin.Context) {
	languages, err := h.service.GetSupportedLanguages(c.Request.Context())
	if err != nil {
		h.logger.Errorf("Failed to get supported languages: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get supported languages"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"languages": languages})
}

// GetTranslationHistory gets translation history for the current user
func (h *Handler) GetTranslationHistory(c *gin.Context) {
	userIDStr, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	// Parse pagination parameters
	limit := 20
	offset := 0

	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	if offsetStr := c.Query("offset"); offsetStr != "" {
		if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
			offset = o
		}
	}

	translations, err := h.service.GetTranslationHistory(c.Request.Context(), userID, limit, offset)
	if err != nil {
		h.logger.Errorf("Failed to get translation history: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get translation history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"translations": translations,
		"limit":        limit,
		"offset":       offset,
	})
}

// SetUserLanguagePreference sets user's preferred language
func (h *Handler) SetUserLanguagePreference(c *gin.Context) {
	userIDStr, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var req struct {
		Language string `json:"language" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err = h.service.SetUserLanguagePreference(c.Request.Context(), userID, req.Language)
	if err != nil {
		h.logger.Errorf("Failed to set language preference: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to set language preference"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Language preference updated successfully"})
}

// GetUserLanguagePreference gets user's preferred language
func (h *Handler) GetUserLanguagePreference(c *gin.Context) {
	userIDStr, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	language, err := h.service.GetUserLanguagePreference(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to get language preference: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get language preference"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"language": language})
}
