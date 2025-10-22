package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/database"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/pubsub"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Service handles notification operations
type Service struct {
	db     *database.Pool
	cache  *cache.Client
	pubsub *pubsub.Client
	logger *logrus.Logger
	config *Config
}

// Config holds notification service configuration
type Config struct {
	FCMAPIKey      string
	FCMAPIURL      string
	APNsKeyID      string
	APNsTeamID     string
	APNsBundleID   string
	APNsPrivateKey string
	SendGridAPIKey string
	SendGridAPIURL string
	FromEmail      string
	FromName       string
	BatchSize      int
	RetryAttempts  int
	RetryDelay     time.Duration
}

// NewService creates a new notification service
func NewService(db *database.Pool, cache *cache.Client, pubsub *pubsub.Client, logger *logrus.Logger, config *Config) *Service {
	return &Service{
		db:     db,
		cache:  cache,
		pubsub: pubsub,
		logger: logger,
		config: config,
	}
}

// SendPushNotification sends a push notification to a user
func (s *Service) SendPushNotification(ctx context.Context, req *models.PushNotificationRequest) error {
	// Get user's device tokens
	deviceTokens, err := s.getUserDeviceTokens(ctx, req.UserID)
	if err != nil {
		return fmt.Errorf("failed to get device tokens: %w", err)
	}

	if len(deviceTokens) == 0 {
		s.logger.Warnf("No device tokens found for user %s", req.UserID.String())
		return nil
	}

	// Send to FCM (Android)
	androidTokens := s.filterTokensByPlatform(deviceTokens, "android")
	if len(androidTokens) > 0 {
		err = s.sendFCMNotification(ctx, androidTokens, req)
		if err != nil {
			s.logger.Errorf("Failed to send FCM notification: %v", err)
		}
	}

	// Send to APNs (iOS)
	iosTokens := s.filterTokensByPlatform(deviceTokens, "ios")
	if len(iosTokens) > 0 {
		err = s.sendAPNsNotification(ctx, iosTokens, req)
		if err != nil {
			s.logger.Errorf("Failed to send APNs notification: %v", err)
		}
	}

	// Store notification in database
	s.storeNotification(ctx, req)

	// Publish notification event
	s.publishNotificationEvent(ctx, req, "push_notification_sent")

	return nil
}

// SendEmailNotification sends an email notification to a user
func (s *Service) SendEmailNotification(ctx context.Context, req *models.EmailNotificationRequest) error {
	// Get user's email preferences
	preferences, err := s.getUserEmailPreferences(ctx, req.UserID)
	if err != nil {
		return fmt.Errorf("failed to get email preferences: %w", err)
	}

	// Check if user wants to receive this type of notification
	if !s.shouldSendEmail(preferences, req.Type) {
		s.logger.Infof("User %s has disabled email notifications for type %s", req.UserID.String(), req.Type)
		return nil
	}

	// Send email via SendGrid
	err = s.sendEmailViaSendGrid(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}

	// Store notification in database
	notification := &models.Notification{
		ID:        uuid.New(),
		UserID:    req.UserID,
		Type:      req.Type,
		Title:     req.Subject,
		Content:   req.Body,
		Channel:   "email",
		Status:    "sent",
		CreatedAt: time.Now(),
	}
	s.storeNotificationRecord(ctx, notification)

	// Publish notification event
	s.publishEmailNotificationEvent(ctx, req, "email_notification_sent")

	return nil
}

// CreateInAppNotification creates an in-app notification
func (s *Service) CreateInAppNotification(ctx context.Context, req *models.InAppNotificationRequest) error {
	notification := &models.Notification{
		ID:        uuid.New(),
		UserID:    req.UserID,
		Type:      req.Type,
		Title:     req.Title,
		Content:   req.Content,
		Channel:   "in_app",
		Status:    "unread",
		Metadata:  req.Metadata,
		CreatedAt: time.Now(),
	}

	// Store in database
	err := s.storeNotificationRecord(ctx, notification)
	if err != nil {
		return fmt.Errorf("failed to store notification: %w", err)
	}

	// Try to send real-time notification via WebSocket
	s.publishInAppNotificationEvent(ctx, notification, "in_app_notification_created")

	return nil
}

// GetUserNotifications gets notifications for a user
func (s *Service) GetUserNotifications(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*models.Notification, error) {
	query := `
		SELECT id, user_id, type, title, content, channel, status, metadata, created_at, read_at
		FROM notifications 
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get notifications: %w", err)
	}
	defer rows.Close()

	var notifications []*models.Notification
	for rows.Next() {
		var notification models.Notification
		err := rows.Scan(
			&notification.ID, &notification.UserID, &notification.Type,
			&notification.Title, &notification.Content, &notification.Channel,
			&notification.Status, &notification.Metadata, &notification.CreatedAt, &notification.ReadAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan notification: %w", err)
		}
		notifications = append(notifications, &notification)
	}

	return notifications, nil
}

// MarkNotificationAsRead marks a notification as read
func (s *Service) MarkNotificationAsRead(ctx context.Context, notificationID uuid.UUID, userID uuid.UUID) error {
	query := `
		UPDATE notifications 
		SET status = 'read', read_at = NOW()
		WHERE id = $1 AND user_id = $2
	`

	_, err := s.db.Exec(ctx, query, notificationID, userID)
	if err != nil {
		return fmt.Errorf("failed to mark notification as read: %w", err)
	}

	// Publish read event
	s.publishNotificationReadEvent(ctx, notificationID, userID)

	return nil
}

// MarkAllNotificationsAsRead marks all notifications as read for a user
func (s *Service) MarkAllNotificationsAsRead(ctx context.Context, userID uuid.UUID) error {
	query := `
		UPDATE notifications 
		SET status = 'read', read_at = NOW()
		WHERE user_id = $1 AND status = 'unread'
	`

	_, err := s.db.Exec(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("failed to mark all notifications as read: %w", err)
	}

	// Publish read all event
	s.publishAllNotificationsReadEvent(ctx, userID)

	return nil
}

// GetUnreadCount gets the unread notification count for a user
func (s *Service) GetUnreadCount(ctx context.Context, userID uuid.UUID) (int, error) {
	// Try cache first
	cacheKey := fmt.Sprintf("unread_count:%s", userID.String())
	var count int
	err := s.cache.Get(ctx, cacheKey).Scan(&count)
	if err == nil {
		return count, nil
	}

	query := `
		SELECT COUNT(*) 
		FROM notifications 
		WHERE user_id = $1 AND status = 'unread'
	`

	err = s.db.QueryRow(ctx, query, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to get unread count: %w", err)
	}

	// Cache the result
	s.cache.Set(ctx, cacheKey, count, 5*time.Minute)

	return count, nil
}

// UpdateEmailPreferences updates user's email notification preferences
func (s *Service) UpdateEmailPreferences(ctx context.Context, userID uuid.UUID, preferences *models.EmailPreferences) error {
	query := `
		INSERT INTO email_preferences (user_id, message_notifications, call_notifications, 
		                             connection_notifications, post_notifications, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
		ON CONFLICT (user_id) 
		DO UPDATE SET message_notifications = EXCLUDED.message_notifications,
		              call_notifications = EXCLUDED.call_notifications,
		              connection_notifications = EXCLUDED.connection_notifications,
		              post_notifications = EXCLUDED.post_notifications,
		              updated_at = NOW()
	`

	_, err := s.db.Exec(ctx, query,
		userID, preferences.MessageNotifications, preferences.CallNotifications,
		preferences.ConnectionNotifications, preferences.PostNotifications,
	)
	if err != nil {
		return fmt.Errorf("failed to update email preferences: %w", err)
	}

	// Clear cache
	s.cache.Delete(ctx, fmt.Sprintf("email_preferences:%s", userID.String()))

	return nil
}

// RegisterDeviceToken registers a device token for push notifications
func (s *Service) RegisterDeviceToken(ctx context.Context, req *models.DeviceTokenRequest) error {
	query := `
		INSERT INTO device_tokens (id, user_id, token, platform, device_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
		ON CONFLICT (user_id, device_id) 
		DO UPDATE SET token = EXCLUDED.token, platform = EXCLUDED.platform, updated_at = NOW()
	`

	_, err := s.db.Exec(ctx, query,
		req.ID, req.UserID, req.Token, req.Platform, req.DeviceID,
	)
	if err != nil {
		return fmt.Errorf("failed to register device token: %w", err)
	}

	return nil
}

// getUserDeviceTokens gets device tokens for a user
func (s *Service) getUserDeviceTokens(ctx context.Context, userID uuid.UUID) ([]*models.DeviceToken, error) {
	query := `
		SELECT id, user_id, token, platform, device_id, created_at, updated_at
		FROM device_tokens 
		WHERE user_id = $1
	`

	rows, err := s.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get device tokens: %w", err)
	}
	defer rows.Close()

	var tokens []*models.DeviceToken
	for rows.Next() {
		var token models.DeviceToken
		err := rows.Scan(
			&token.ID, &token.UserID, &token.Token, &token.Platform,
			&token.DeviceID, &token.CreatedAt, &token.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan device token: %w", err)
		}
		tokens = append(tokens, &token)
	}

	return tokens, nil
}

// filterTokensByPlatform filters tokens by platform
func (s *Service) filterTokensByPlatform(tokens []*models.DeviceToken, platform string) []string {
	var filtered []string
	for _, token := range tokens {
		if token.Platform == platform {
			filtered = append(filtered, token.Token)
		}
	}
	return filtered
}

// sendFCMNotification sends notification via FCM
func (s *Service) sendFCMNotification(ctx context.Context, tokens []string, req *models.PushNotificationRequest) error {
	url := s.config.FCMAPIURL

	payload := map[string]interface{}{
		"registration_ids": tokens,
		"notification": map[string]interface{}{
			"title": req.Title,
			"body":  req.Content,
		},
		"data": req.Data,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal FCM payload: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create FCM request: %w", err)
	}

	httpReq.Header.Set("Authorization", "key="+s.config.FCMAPIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("failed to send FCM request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("FCM API returned status %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

// sendAPNsNotification sends notification via APNs
func (s *Service) sendAPNsNotification(ctx context.Context, tokens []string, req *models.PushNotificationRequest) error {
	// TODO: Implement APNs notification sending
	// This would require JWT token generation and APNs HTTP/2 API calls
	s.logger.Infof("APNs notification not implemented yet for tokens: %v", tokens)
	return nil
}

// sendEmailViaSendGrid sends email via SendGrid
func (s *Service) sendEmailViaSendGrid(ctx context.Context, req *models.EmailNotificationRequest) error {
	url := s.config.SendGridAPIURL

	payload := map[string]interface{}{
		"personalizations": []map[string]interface{}{
			{
				"to": []map[string]string{
					{"email": req.ToEmail, "name": req.ToName},
				},
			},
		},
		"from": map[string]string{
			"email": s.config.FromEmail,
			"name":  s.config.FromName,
		},
		"subject": req.Subject,
		"content": []map[string]string{
			{
				"type":  "text/html",
				"value": req.Body,
			},
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal SendGrid payload: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create SendGrid request: %w", err)
	}

	httpReq.Header.Set("Authorization", "Bearer "+s.config.SendGridAPIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("failed to send SendGrid request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("SendGrid API returned status %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

// getUserEmailPreferences gets user's email preferences
func (s *Service) getUserEmailPreferences(ctx context.Context, userID uuid.UUID) (*models.EmailPreferences, error) {
	// Check cache first
	cacheKey := fmt.Sprintf("email_preferences:%s", userID.String())
	var preferences models.EmailPreferences
	err := s.cache.GetJSON(ctx, cacheKey, &preferences)
	if err == nil {
		return &preferences, nil
	}

	query := `
		SELECT message_notifications, call_notifications, connection_notifications, post_notifications
		FROM email_preferences 
		WHERE user_id = $1
	`

	err = s.db.QueryRow(ctx, query, userID).Scan(
		&preferences.MessageNotifications, &preferences.CallNotifications,
		&preferences.ConnectionNotifications, &preferences.PostNotifications,
	)
	if err != nil {
		// Return default preferences if not found
		return &models.EmailPreferences{
			MessageNotifications:    true,
			CallNotifications:       true,
			ConnectionNotifications: true,
			PostNotifications:       true,
		}, nil
	}

	// Cache the result
	s.cache.SetJSON(ctx, cacheKey, &preferences, 1*time.Hour)

	return &preferences, nil
}

// shouldSendEmail checks if user wants to receive this type of email
func (s *Service) shouldSendEmail(preferences *models.EmailPreferences, notificationType string) bool {
	switch notificationType {
	case "message":
		return preferences.MessageNotifications
	case "call":
		return preferences.CallNotifications
	case "connection":
		return preferences.ConnectionNotifications
	case "post":
		return preferences.PostNotifications
	default:
		return true
	}
}

// storeNotification stores a notification in the database
func (s *Service) storeNotification(ctx context.Context, req *models.PushNotificationRequest) {
	notification := &models.Notification{
		ID:        uuid.New(),
		UserID:    req.UserID,
		Type:      req.Type,
		Title:     req.Title,
		Content:   req.Content,
		Channel:   "push",
		Status:    "sent",
		Metadata:  req.Data,
		CreatedAt: time.Now(),
	}
	s.storeNotificationRecord(ctx, notification)
}

// storeNotificationRecord stores a notification record in the database
func (s *Service) storeNotificationRecord(ctx context.Context, notification *models.Notification) error {
	query := `
		INSERT INTO notifications (id, user_id, type, title, content, channel, status, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err := s.db.Exec(ctx, query,
		notification.ID, notification.UserID, notification.Type, notification.Title,
		notification.Content, notification.Channel, notification.Status,
		notification.Metadata, notification.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to store notification: %w", err)
	}

	return nil
}

// publishNotificationEvent publishes notification events to NATS
func (s *Service) publishNotificationEvent(ctx context.Context, req *models.PushNotificationRequest, eventType string) {
	event := map[string]interface{}{
		"type":      eventType,
		"user_id":   req.UserID.String(),
		"title":     req.Title,
		"content":   req.Content,
		"timestamp": time.Now().UTC(),
	}

	subject := fmt.Sprintf("notifications.push.%s", req.UserID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishEmailNotificationEvent publishes email notification events to NATS
func (s *Service) publishEmailNotificationEvent(ctx context.Context, req *models.EmailNotificationRequest, eventType string) {
	event := map[string]interface{}{
		"type":      eventType,
		"user_id":   req.UserID.String(),
		"subject":   req.Subject,
		"timestamp": time.Now().UTC(),
	}

	subject := fmt.Sprintf("notifications.email.%s", req.UserID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishInAppNotificationEvent publishes in-app notification events to NATS
func (s *Service) publishInAppNotificationEvent(ctx context.Context, notification *models.Notification, eventType string) {
	event := map[string]interface{}{
		"type":            eventType,
		"notification_id": notification.ID.String(),
		"user_id":         notification.UserID.String(),
		"title":           notification.Title,
		"content":         notification.Content,
		"timestamp":       time.Now().UTC(),
	}

	subject := fmt.Sprintf("notifications.in_app.%s", notification.UserID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishNotificationReadEvent publishes notification read events to NATS
func (s *Service) publishNotificationReadEvent(ctx context.Context, notificationID uuid.UUID, userID uuid.UUID) {
	event := map[string]interface{}{
		"type":            "notification_read",
		"notification_id": notificationID.String(),
		"user_id":         userID.String(),
		"timestamp":       time.Now().UTC(),
	}

	subject := fmt.Sprintf("notifications.read.%s", userID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishAllNotificationsReadEvent publishes all notifications read events to NATS
func (s *Service) publishAllNotificationsReadEvent(ctx context.Context, userID uuid.UUID) {
	event := map[string]interface{}{
		"type":      "all_notifications_read",
		"user_id":   userID.String(),
		"timestamp": time.Now().UTC(),
	}

	subject := fmt.Sprintf("notifications.read_all.%s", userID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}
