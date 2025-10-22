package notification

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/middleware"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Handler handles HTTP requests for notifications
type Handler struct {
	service *Service
	logger  *logrus.Logger
}

// NewHandler creates a new notification handler
func NewHandler(service *Service, logger *logrus.Logger) *Handler {
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// RegisterRoutes registers notification routes
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	notifications := router.Group("/notifications")
	{
		// Push notifications
		notifications.POST("/push", h.SendPushNotification)
		notifications.POST("/email", h.SendEmailNotification)
		notifications.POST("/in-app", h.CreateInAppNotification)

		// Get notifications
		notifications.GET("/", h.GetUserNotifications)
		notifications.GET("/unread-count", h.GetUnreadCount)

		// Mark as read
		notifications.PUT("/:id/read", h.MarkNotificationAsRead)
		notifications.PUT("/read-all", h.MarkAllNotificationsAsRead)

		// Email preferences
		notifications.GET("/email-preferences", h.GetEmailPreferences)
		notifications.PUT("/email-preferences", h.UpdateEmailPreferences)

		// Device tokens
		notifications.POST("/device-token", h.RegisterDeviceToken)
	}
}

// SendPushNotification handles sending push notifications
func (h *Handler) SendPushNotification(c *gin.Context) {
	var req models.PushNotificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user ID from context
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

	req.UserID = userID

	err = h.service.SendPushNotification(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to send push notification: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send push notification"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Push notification sent successfully"})
}

// SendEmailNotification handles sending email notifications
func (h *Handler) SendEmailNotification(c *gin.Context) {
	var req models.EmailNotificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user ID from context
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

	req.UserID = userID

	err = h.service.SendEmailNotification(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to send email notification: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send email notification"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Email notification sent successfully"})
}

// CreateInAppNotification handles creating in-app notifications
func (h *Handler) CreateInAppNotification(c *gin.Context) {
	var req models.InAppNotificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user ID from context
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

	req.UserID = userID

	err = h.service.CreateInAppNotification(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to create in-app notification: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create in-app notification"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "In-app notification created successfully"})
}

// GetUserNotifications handles getting user notifications
func (h *Handler) GetUserNotifications(c *gin.Context) {
	// Get user ID from context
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

	// Parse query parameters
	limitStr := c.DefaultQuery("limit", "20")
	offsetStr := c.DefaultQuery("offset", "0")

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 || limit > 100 {
		limit = 20
	}

	offset, err := strconv.Atoi(offsetStr)
	if err != nil || offset < 0 {
		offset = 0
	}

	notifications, err := h.service.GetUserNotifications(c.Request.Context(), userID, limit, offset)
	if err != nil {
		h.logger.Errorf("Failed to get user notifications: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get notifications"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"notifications": notifications})
}

// GetUnreadCount handles getting unread notification count
func (h *Handler) GetUnreadCount(c *gin.Context) {
	// Get user ID from context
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

	count, err := h.service.GetUnreadCount(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to get unread count: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get unread count"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"unread_count": count})
}

// MarkNotificationAsRead handles marking a notification as read
func (h *Handler) MarkNotificationAsRead(c *gin.Context) {
	// Get user ID from context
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

	// Get notification ID from URL parameter
	notificationIDStr := c.Param("id")
	notificationID, err := uuid.Parse(notificationIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid notification ID"})
		return
	}

	err = h.service.MarkNotificationAsRead(c.Request.Context(), notificationID, userID)
	if err != nil {
		h.logger.Errorf("Failed to mark notification as read: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to mark notification as read"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Notification marked as read"})
}

// MarkAllNotificationsAsRead handles marking all notifications as read
func (h *Handler) MarkAllNotificationsAsRead(c *gin.Context) {
	// Get user ID from context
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

	err = h.service.MarkAllNotificationsAsRead(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to mark all notifications as read: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to mark all notifications as read"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "All notifications marked as read"})
}

// GetEmailPreferences handles getting email preferences
func (h *Handler) GetEmailPreferences(c *gin.Context) {
	// Get user ID from context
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

	preferences, err := h.service.getUserEmailPreferences(c.Request.Context(), userID)
	if err != nil {
		h.logger.Errorf("Failed to get email preferences: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get email preferences"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"preferences": preferences})
}

// UpdateEmailPreferences handles updating email preferences
func (h *Handler) UpdateEmailPreferences(c *gin.Context) {
	var preferences models.EmailPreferences
	if err := c.ShouldBindJSON(&preferences); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user ID from context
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

	err = h.service.UpdateEmailPreferences(c.Request.Context(), userID, &preferences)
	if err != nil {
		h.logger.Errorf("Failed to update email preferences: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update email preferences"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Email preferences updated successfully"})
}

// RegisterDeviceToken handles registering device tokens
func (h *Handler) RegisterDeviceToken(c *gin.Context) {
	var req models.DeviceTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user ID from context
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

	req.UserID = userID

	err = h.service.RegisterDeviceToken(c.Request.Context(), &req)
	if err != nil {
		h.logger.Errorf("Failed to register device token: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to register device token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Device token registered successfully"})
}
