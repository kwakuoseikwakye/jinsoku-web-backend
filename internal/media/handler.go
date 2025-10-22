package media

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/middleware"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Handler handles media HTTP requests
type Handler struct {
	service *Service
	logger  *logrus.Logger
}

// NewHandler creates a new media handler
func NewHandler(service *Service, logger *logrus.Logger) *Handler {
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// RegisterRoutes sets up media routes
func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	calls := r.Group("/calls")
	calls.Use(middleware.AuthMiddleware(&middleware.JWTConfig{
		SecretKey: "your-jwt-secret", // TODO: Get from config
		Issuer:    "jinsoku",
	}, h.logger))
	{
		calls.POST("/", h.CreateCallSession)
		calls.GET("/:id", h.GetCallSession)
		calls.PUT("/:id/end", h.EndCallSession)
		calls.POST("/:id/participants", h.AddCallParticipant)
		calls.DELETE("/:id/participants/:user_id", h.RemoveCallParticipant)
		calls.GET("/:id/participants", h.GetCallParticipants)
		calls.GET("/history", h.GetUserCallHistory)
		calls.GET("/active", h.GetActiveCalls)
		calls.PUT("/:id/recording", h.UpdateCallRecording)
	}

	signaling := r.Group("/signaling")
	signaling.Use(middleware.AuthMiddleware(&middleware.JWTConfig{
		SecretKey: "your-jwt-secret", // TODO: Get from config
		Issuer:    "jinsoku",
	}, h.logger))
	{
		signaling.POST("/", h.HandleWebRTCSignaling)
	}

	agora := r.Group("/agora")
	agora.Use(middleware.AuthMiddleware(&middleware.JWTConfig{
		SecretKey: "your-jwt-secret", // TODO: Get from config
		Issuer:    "jinsoku",
	}, h.logger))
	{
		agora.POST("/token", h.GenerateAgoraToken)
	}
}

// CreateCallSession creates a new call session
func (h *Handler) CreateCallSession(c *gin.Context) {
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

	var req models.CreateCallSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Add current user as first participant
	req.Participants = append(req.Participants, userID)

	callSession, err := h.service.CreateCallSession(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to create call session: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create call session"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"call_session": callSession})
}

// GetCallSession gets a specific call session
func (h *Handler) GetCallSession(c *gin.Context) {
	callSessionIDStr := c.Param("id")
	callSessionID, err := uuid.Parse(callSessionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid call session ID"})
		return
	}

	callSession, err := h.service.GetCallSession(c.Request.Context(), callSessionID)
	if err != nil {
		h.logger.Errorf("Failed to get call session: %v", err)
		c.JSON(http.StatusNotFound, gin.H{"error": "Call session not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"call_session": callSession})
}

// EndCallSession ends a call session
func (h *Handler) EndCallSession(c *gin.Context) {
	callSessionIDStr := c.Param("id")
	callSessionID, err := uuid.Parse(callSessionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid call session ID"})
		return
	}

	err = h.service.EndCallSession(c.Request.Context(), callSessionID)
	if err != nil {
		h.logger.Errorf("Failed to end call session: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to end call session"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Call session ended successfully"})
}

// AddCallParticipant adds a participant to a call
func (h *Handler) AddCallParticipant(c *gin.Context) {
	callSessionIDStr := c.Param("id")
	callSessionID, err := uuid.Parse(callSessionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid call session ID"})
		return
	}

	var req struct {
		UserID string `json:"user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	err = h.service.AddCallParticipant(c.Request.Context(), callSessionID, userID)
	if err != nil {
		h.logger.Errorf("Failed to add call participant: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add call participant"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Participant added successfully"})
}

// RemoveCallParticipant removes a participant from a call
func (h *Handler) RemoveCallParticipant(c *gin.Context) {
	callSessionIDStr := c.Param("id")
	callSessionID, err := uuid.Parse(callSessionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid call session ID"})
		return
	}

	userIDStr := c.Param("user_id")
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	err = h.service.RemoveCallParticipant(c.Request.Context(), callSessionID, userID)
	if err != nil {
		h.logger.Errorf("Failed to remove call participant: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove call participant"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Participant removed successfully"})
}

// GetCallParticipants gets participants for a call session
func (h *Handler) GetCallParticipants(c *gin.Context) {
	callSessionIDStr := c.Param("id")
	callSessionID, err := uuid.Parse(callSessionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid call session ID"})
		return
	}

	participants, err := h.service.GetCallParticipants(c.Request.Context(), callSessionID)
	if err != nil {
		h.logger.Errorf("Failed to get call participants: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get call participants"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"participants": participants})
}

// GetUserCallHistory gets call history for the current user
func (h *Handler) GetUserCallHistory(c *gin.Context) {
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

	callSessions, err := h.service.GetUserCallHistory(c.Request.Context(), userID, limit, offset)
	if err != nil {
		h.logger.Errorf("Failed to get call history: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get call history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"call_sessions": callSessions,
		"limit":         limit,
		"offset":        offset,
	})
}

// GetActiveCalls gets all active calls
func (h *Handler) GetActiveCalls(c *gin.Context) {
	callSessions, err := h.service.GetActiveCalls(c.Request.Context())
	if err != nil {
		h.logger.Errorf("Failed to get active calls: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get active calls"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"active_calls": callSessions})
}

// UpdateCallRecording updates the recording URL for a call session
func (h *Handler) UpdateCallRecording(c *gin.Context) {
	callSessionIDStr := c.Param("id")
	callSessionID, err := uuid.Parse(callSessionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid call session ID"})
		return
	}

	var req struct {
		RecordingURL string `json:"recording_url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err = h.service.UpdateCallRecording(c.Request.Context(), callSessionID, req.RecordingURL)
	if err != nil {
		h.logger.Errorf("Failed to update call recording: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update call recording"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Call recording updated successfully"})
}

// HandleWebRTCSignaling handles WebRTC signaling messages
func (h *Handler) HandleWebRTCSignaling(c *gin.Context) {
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

	var req models.WebRTCSignalingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.FromUserID = userID

	err = h.service.HandleWebRTCSignaling(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to handle WebRTC signaling: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to handle WebRTC signaling"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Signaling message processed successfully"})
}

// GenerateAgoraToken generates an Agora token for a call
func (h *Handler) GenerateAgoraToken(c *gin.Context) {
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

	var req models.GenerateAgoraTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req.UID = userID.String()

	tokenResponse, err := h.service.GenerateAgoraToken(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to generate Agora token: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate Agora token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"token_response": tokenResponse})
}
