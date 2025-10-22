package user

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/middleware"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Handler handles user and profile HTTP requests
type Handler struct {
	service *Service
	logger  *logrus.Logger
}

// NewHandler creates a new user handler
func NewHandler(service *Service, logger *logrus.Logger) *Handler {
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// RegisterRoutes sets up user and profile routes
func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	users := r.Group("/users")
	{
		users.GET("/me", middleware.AuthMiddleware(&middleware.JWTConfig{
			SecretKey: "your-jwt-secret", // TODO: Get from config
			Issuer:    "jinsoku",
		}, h.logger), h.GetCurrentUser)
		users.PUT("/me", middleware.AuthMiddleware(&middleware.JWTConfig{
			SecretKey: "your-jwt-secret", // TODO: Get from config
			Issuer:    "jinsoku",
		}, h.logger), h.UpdateCurrentUser)
		users.GET("/:id", h.GetUser)
	}

	profiles := r.Group("/profiles")
	{
		profiles.GET("/me", middleware.AuthMiddleware(&middleware.JWTConfig{
			SecretKey: "your-jwt-secret", // TODO: Get from config
			Issuer:    "jinsoku",
		}, h.logger), h.GetCurrentProfile)
		profiles.POST("/me", middleware.AuthMiddleware(&middleware.JWTConfig{
			SecretKey: "your-jwt-secret", // TODO: Get from config
			Issuer:    "jinsoku",
		}, h.logger), h.CreateProfile)
		profiles.PUT("/me", middleware.AuthMiddleware(&middleware.JWTConfig{
			SecretKey: "your-jwt-secret", // TODO: Get from config
			Issuer:    "jinsoku",
		}, h.logger), h.UpdateCurrentProfile)
		profiles.GET("/:id", h.GetProfile)
		profiles.GET("/search", h.SearchProfiles)
	}

	connections := r.Group("/connections")
	{
		connections.Use(middleware.AuthMiddleware(&middleware.JWTConfig{
			SecretKey: "your-jwt-secret", // TODO: Get from config
			Issuer:    "jinsoku",
		}, h.logger))
		connections.POST("/", h.CreateConnection)
		connections.PUT("/:id/status", h.UpdateConnectionStatus)
		connections.GET("/", h.GetConnections)
		connections.GET("/requests", h.GetConnectionRequests)
	}
}

// GetCurrentUser gets the current authenticated user
func (h *Handler) GetCurrentUser(c *gin.Context) {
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

	user, err := h.service.GetUser(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to get user: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": user})
}

// UpdateCurrentUser updates the current authenticated user
func (h *Handler) UpdateCurrentUser(c *gin.Context) {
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

	var req models.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err = h.service.UpdateUser(c.Request.Context(), userID, &req)
	if err != nil {
		h.logger.Errorf("Failed to update user: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update user"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "User updated successfully"})
}

// GetUser gets a user by ID
func (h *Handler) GetUser(c *gin.Context) {
	userIDStr := c.Param("id")
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	user, err := h.service.GetUser(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to get user: %v", err)
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": user})
}

// GetCurrentProfile gets the current user's profile
func (h *Handler) GetCurrentProfile(c *gin.Context) {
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

	profile, err := h.service.GetProfile(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to get profile: %v", err)
		c.JSON(http.StatusNotFound, gin.H{"error": "Profile not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"profile": profile})
}

// CreateProfile creates a profile for the current user
func (h *Handler) CreateProfile(c *gin.Context) {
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

	var req models.CreateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	profile, err := h.service.CreateProfile(c.Request.Context(), userID, &req)
	if err != nil {
		h.logger.Errorf("Failed to create profile: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create profile"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"profile": profile})
}

// UpdateCurrentProfile updates the current user's profile
func (h *Handler) UpdateCurrentProfile(c *gin.Context) {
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

	var req models.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err = h.service.UpdateProfile(c.Request.Context(), userID, &req)
	if err != nil {
		h.logger.Errorf("Failed to update profile: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update profile"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Profile updated successfully"})
}

// GetProfile gets a profile by user ID
func (h *Handler) GetProfile(c *gin.Context) {
	userIDStr := c.Param("id")
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	profile, err := h.service.GetProfile(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to get profile: %v", err)
		c.JSON(http.StatusNotFound, gin.H{"error": "Profile not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"profile": profile})
}

// SearchProfiles searches for profiles
func (h *Handler) SearchProfiles(c *gin.Context) {
	var req models.SearchProfilesRequest

	// Parse query parameters
	if query := c.Query("q"); query != "" {
		req.Query = query
	}
	if location := c.Query("location"); location != "" {
		req.Location = location
	}
	if skills := c.QueryArray("skills"); len(skills) > 0 {
		req.Skills = skills
	}

	// Parse pagination
	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil {
			req.Limit = limit
		}
	}
	if offsetStr := c.Query("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil {
			req.Offset = offset
		}
	}

	profiles, total, err := h.service.SearchProfiles(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to search profiles: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to search profiles"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"profiles": profiles,
		"total":    total,
		"limit":    req.Limit,
		"offset":   req.Offset,
	})
}

// CreateConnection creates a connection request
func (h *Handler) CreateConnection(c *gin.Context) {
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
		ConnectedUserID string `json:"connected_user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	connectedUserID, err := uuid.Parse(req.ConnectedUserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid connected user ID"})
		return
	}

	err = h.service.CreateConnection(c.Request.Context(), userID, connectedUserID)
	if err != nil {
		h.logger.Errorf("Failed to create connection: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create connection"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Connection request sent"})
}

// UpdateConnectionStatus updates a connection status
func (h *Handler) UpdateConnectionStatus(c *gin.Context) {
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

	connectionIDStr := c.Param("id")
	connectionID, err := uuid.Parse(connectionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid connection ID"})
		return
	}

	var req struct {
		Status string `json:"status" binding:"required,oneof=accepted rejected"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get connection to verify ownership
	// TODO: Implement connection ownership verification
	_ = connectionID

	err = h.service.UpdateConnectionStatus(c.Request.Context(), userID, connectionID, req.Status)
	if err != nil {
		h.logger.Errorf("Failed to update connection status: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update connection status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Connection status updated"})
}

// GetConnections gets user connections
func (h *Handler) GetConnections(c *gin.Context) {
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

	status := c.Query("status")

	connections, err := h.service.GetConnections(c.Request.Context(), userID, status)
	if err != nil {
		h.logger.Errorf("Failed to get connections: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get connections"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"connections": connections})
}

// GetConnectionRequests gets pending connection requests
func (h *Handler) GetConnectionRequests(c *gin.Context) {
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

	connections, err := h.service.GetConnectionRequests(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to get connection requests: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get connection requests"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"connections": connections})
}
