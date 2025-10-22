package chat

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/database"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/pubsub"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Service handles chat and conversation operations
type Service struct {
	db     *database.Pool
	cache  *cache.Client
	pubsub *pubsub.Client
	logger *logrus.Logger
}

// NewService creates a new chat service
func NewService(db *database.Pool, cache *cache.Client, pubsub *pubsub.Client, logger *logrus.Logger) *Service {
	return &Service{
		db:     db,
		cache:  cache,
		pubsub: pubsub,
		logger: logger,
	}
}

// CreateConversation creates a new conversation
func (s *Service) CreateConversation(ctx context.Context, req *models.CreateConversationRequest) (*models.Conversation, error) {
	conversation := &models.Conversation{
		ID:        uuid.New(),
		Type:      req.Type,
		Name:      req.Name,
		AvatarURL: req.AvatarURL,
		CreatedBy: req.CreatedBy,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// Start transaction
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Insert conversation
	query := `
		INSERT INTO conversations (id, type, name, avatar_url, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err = tx.Exec(ctx, query,
		conversation.ID, conversation.Type, conversation.Name,
		conversation.AvatarURL, conversation.CreatedBy,
		conversation.CreatedAt, conversation.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create conversation: %w", err)
	}

	// Add participants
	for _, userID := range req.Participants {
		participant := &models.ConversationParticipant{
			ID:             uuid.New(),
			ConversationID: conversation.ID,
			UserID:         userID,
			Role:           "member",
			JoinedAt:       time.Now(),
		}

		// Creator is admin for group conversations
		if userID == req.CreatedBy && req.Type == "group" {
			participant.Role = "admin"
		}

		participantQuery := `
			INSERT INTO conversation_participants (id, conversation_id, user_id, role, joined_at)
			VALUES ($1, $2, $3, $4, $5)
		`
		_, err = tx.Exec(ctx, participantQuery,
			participant.ID, participant.ConversationID, participant.UserID,
			participant.Role, participant.JoinedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to add participant: %w", err)
		}
	}

	// Commit transaction
	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Publish conversation created event
	s.publishConversationEvent(ctx, conversation.ID, "conversation_created", map[string]interface{}{
		"conversation_id": conversation.ID.String(),
		"type":            conversation.Type,
		"participants":    req.Participants,
	})

	return conversation, nil
}

// GetConversation retrieves a conversation by ID
func (s *Service) GetConversation(ctx context.Context, conversationID uuid.UUID) (*models.Conversation, error) {
	// Try cache first
	cacheKey := fmt.Sprintf("conversation:%s", conversationID.String())
	var conversation models.Conversation
	err := s.cache.GetJSON(ctx, cacheKey, &conversation)
	if err == nil {
		return &conversation, nil
	}

	// Query database
	query := `
		SELECT id, type, name, avatar_url, created_by, created_at, updated_at
		FROM conversations WHERE id = $1
	`

	err = s.db.QueryRow(ctx, query, conversationID).Scan(
		&conversation.ID, &conversation.Type, &conversation.Name,
		&conversation.AvatarURL, &conversation.CreatedBy,
		&conversation.CreatedAt, &conversation.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("conversation not found")
		}
		return nil, fmt.Errorf("failed to get conversation: %w", err)
	}

	// Cache the result
	s.cache.SetJSON(ctx, cacheKey, &conversation, 15*time.Minute)

	return &conversation, nil
}

// GetUserConversations retrieves conversations for a user
func (s *Service) GetUserConversations(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*models.Conversation, error) {
	query := `
		SELECT c.id, c.type, c.name, c.avatar_url, c.created_by, c.created_at, c.updated_at
		FROM conversations c
		INNER JOIN conversation_participants cp ON c.id = cp.conversation_id
		WHERE cp.user_id = $1
		ORDER BY c.updated_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get conversations: %w", err)
	}
	defer rows.Close()

	var conversations []*models.Conversation
	for rows.Next() {
		var conv models.Conversation
		err := rows.Scan(
			&conv.ID, &conv.Type, &conv.Name, &conv.AvatarURL,
			&conv.CreatedBy, &conv.CreatedAt, &conv.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan conversation: %w", err)
		}
		conversations = append(conversations, &conv)
	}

	return conversations, nil
}

// AddParticipant adds a user to a conversation
func (s *Service) AddParticipant(ctx context.Context, conversationID, userID uuid.UUID, role string) error {
	// Check if user is already a participant
	var exists bool
	checkQuery := `
		SELECT EXISTS(
			SELECT 1 FROM conversation_participants 
			WHERE conversation_id = $1 AND user_id = $2
		)
	`
	err := s.db.QueryRow(ctx, checkQuery, conversationID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check participant: %w", err)
	}

	if exists {
		return fmt.Errorf("user is already a participant")
	}

	// Add participant
	participant := &models.ConversationParticipant{
		ID:             uuid.New(),
		ConversationID: conversationID,
		UserID:         userID,
		Role:           role,
		JoinedAt:       time.Now(),
	}

	query := `
		INSERT INTO conversation_participants (id, conversation_id, user_id, role, joined_at)
		VALUES ($1, $2, $3, $4, $5)
	`

	_, err = s.db.Exec(ctx, query,
		participant.ID, participant.ConversationID, participant.UserID,
		participant.Role, participant.JoinedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to add participant: %w", err)
	}

	// Publish participant added event
	s.publishConversationEvent(ctx, conversationID, "participant_added", map[string]interface{}{
		"conversation_id": conversationID.String(),
		"user_id":         userID.String(),
		"role":            role,
	})

	return nil
}

// RemoveParticipant removes a user from a conversation
func (s *Service) RemoveParticipant(ctx context.Context, conversationID, userID uuid.UUID) error {
	query := `
		DELETE FROM conversation_participants 
		WHERE conversation_id = $1 AND user_id = $2
	`

	_, err := s.db.Exec(ctx, query, conversationID, userID)
	if err != nil {
		return fmt.Errorf("failed to remove participant: %w", err)
	}

	// Publish participant removed event
	s.publishConversationEvent(ctx, conversationID, "participant_removed", map[string]interface{}{
		"conversation_id": conversationID.String(),
		"user_id":         userID.String(),
	})

	return nil
}

// SendMessage sends a message to a conversation
func (s *Service) SendMessage(ctx context.Context, req *models.SendMessageRequest) (*models.Message, error) {
	// Verify user is participant
	var isParticipant bool
	checkQuery := `
		SELECT EXISTS(
			SELECT 1 FROM conversation_participants 
			WHERE conversation_id = $1 AND user_id = $2
		)
	`
	err := s.db.QueryRow(ctx, checkQuery, req.ConversationID, req.SenderID).Scan(&isParticipant)
	if err != nil {
		return nil, fmt.Errorf("failed to check participant: %w", err)
	}

	if !isParticipant {
		return nil, fmt.Errorf("user is not a participant in this conversation")
	}

	message := &models.Message{
		ID:             uuid.New(),
		ConversationID: req.ConversationID,
		SenderID:       &req.SenderID,
		Content:        &req.Content,
		MessageType:    req.MessageType,
		Metadata:       req.Metadata,
		ParentID:       req.ParentID,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	// Insert message
	query := `
		INSERT INTO messages (id, conversation_id, sender_id, content, message_type, metadata, parent_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err = s.db.Exec(ctx, query,
		message.ID, message.ConversationID, message.SenderID, message.Content,
		message.MessageType, message.Metadata, message.ParentID,
		message.CreatedAt, message.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send message: %w", err)
	}

	// Update conversation timestamp
	updateConvQuery := `
		UPDATE conversations 
		SET updated_at = NOW() 
		WHERE id = $1
	`
	_, err = s.db.Exec(ctx, updateConvQuery, req.ConversationID)
	if err != nil {
		s.logger.Warnf("Failed to update conversation timestamp: %v", err)
	}

	// Publish message event
	s.publishMessageEvent(ctx, message)

	return message, nil
}

// GetMessages retrieves messages for a conversation
func (s *Service) GetMessages(ctx context.Context, conversationID uuid.UUID, limit, offset int) ([]*models.Message, error) {
	query := `
		SELECT id, conversation_id, sender_id, content, message_type, metadata, parent_id,
		       is_edited, is_deleted, created_at, updated_at
		FROM messages 
		WHERE conversation_id = $1 AND is_deleted = FALSE
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, conversationID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get messages: %w", err)
	}
	defer rows.Close()

	var messages []*models.Message
	for rows.Next() {
		var msg models.Message
		err := rows.Scan(
			&msg.ID, &msg.ConversationID, &msg.SenderID, &msg.Content,
			&msg.MessageType, &msg.Metadata, &msg.ParentID,
			&msg.IsEdited, &msg.IsDeleted, &msg.CreatedAt, &msg.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan message: %w", err)
		}
		messages = append(messages, &msg)
	}

	return messages, nil
}

// UpdateMessage updates a message
func (s *Service) UpdateMessage(ctx context.Context, messageID uuid.UUID, userID uuid.UUID, content string) error {
	// Verify ownership
	var isOwner bool
	checkQuery := `
		SELECT EXISTS(
			SELECT 1 FROM messages 
			WHERE id = $1 AND sender_id = $2
		)
	`
	err := s.db.QueryRow(ctx, checkQuery, messageID, userID).Scan(&isOwner)
	if err != nil {
		return fmt.Errorf("failed to check ownership: %w", err)
	}

	if !isOwner {
		return fmt.Errorf("user is not the owner of this message")
	}

	// Update message
	query := `
		UPDATE messages 
		SET content = $1, is_edited = TRUE, updated_at = NOW()
		WHERE id = $2
	`

	_, err = s.db.Exec(ctx, query, content, messageID)
	if err != nil {
		return fmt.Errorf("failed to update message: %w", err)
	}

	// Publish message updated event
	s.publishMessageEvent(ctx, &models.Message{ID: messageID})

	return nil
}

// DeleteMessage soft deletes a message
func (s *Service) DeleteMessage(ctx context.Context, messageID uuid.UUID, userID uuid.UUID) error {
	// Verify ownership
	var isOwner bool
	checkQuery := `
		SELECT EXISTS(
			SELECT 1 FROM messages 
			WHERE id = $1 AND sender_id = $2
		)
	`
	err := s.db.QueryRow(ctx, checkQuery, messageID, userID).Scan(&isOwner)
	if err != nil {
		return fmt.Errorf("failed to check ownership: %w", err)
	}

	if !isOwner {
		return fmt.Errorf("user is not the owner of this message")
	}

	// Soft delete message
	query := `
		UPDATE messages 
		SET is_deleted = TRUE, updated_at = NOW()
		WHERE id = $1
	`

	_, err = s.db.Exec(ctx, query, messageID)
	if err != nil {
		return fmt.Errorf("failed to delete message: %w", err)
	}

	// Publish message deleted event
	s.publishMessageEvent(ctx, &models.Message{ID: messageID})

	return nil
}

// MarkAsRead marks messages as read for a user
func (s *Service) MarkAsRead(ctx context.Context, conversationID, userID uuid.UUID, lastReadAt time.Time) error {
	query := `
		UPDATE conversation_participants 
		SET last_read_at = $1
		WHERE conversation_id = $2 AND user_id = $3
	`

	_, err := s.db.Exec(ctx, query, lastReadAt, conversationID, userID)
	if err != nil {
		return fmt.Errorf("failed to mark as read: %w", err)
	}

	// Publish read receipt event
	s.publishConversationEvent(ctx, conversationID, "messages_read", map[string]interface{}{
		"conversation_id": conversationID.String(),
		"user_id":         userID.String(),
		"last_read_at":    lastReadAt,
	})

	return nil
}

// GetUnreadCount gets the unread message count for a user in a conversation
func (s *Service) GetUnreadCount(ctx context.Context, conversationID, userID uuid.UUID) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM messages m
		LEFT JOIN conversation_participants cp ON m.conversation_id = cp.conversation_id AND cp.user_id = $2
		WHERE m.conversation_id = $1 
		AND m.sender_id != $2
		AND m.created_at > COALESCE(cp.last_read_at, '1970-01-01'::timestamptz)
		AND m.is_deleted = FALSE
	`

	var count int
	err := s.db.QueryRow(ctx, query, conversationID, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to get unread count: %w", err)
	}

	return count, nil
}

// UploadFile handles file uploads to S3
func (s *Service) UploadFile(ctx context.Context, req *models.UploadFileRequest) (*models.FileUpload, error) {
	// TODO: Implement S3 upload logic
	// For now, return a mock response
	fileUpload := &models.FileUpload{
		ID:          uuid.New(),
		UserID:      req.UserID,
		FileName:    req.FileName,
		FileSize:    req.FileSize,
		ContentType: req.ContentType,
		StorageURL:  fmt.Sprintf("https://s3.example.com/files/%s", uuid.New().String()),
		UploadedAt:  time.Now(),
	}

	// Store file metadata in database
	query := `
		INSERT INTO file_uploads (id, user_id, file_name, file_size, content_type, storage_url, uploaded_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err := s.db.Exec(ctx, query,
		fileUpload.ID, fileUpload.UserID, fileUpload.FileName,
		fileUpload.FileSize, fileUpload.ContentType, fileUpload.StorageURL,
		fileUpload.UploadedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to store file metadata: %w", err)
	}

	return fileUpload, nil
}

// publishMessageEvent publishes message events to NATS
func (s *Service) publishMessageEvent(ctx context.Context, message *models.Message) {
	event := map[string]interface{}{
		"type":            "message_sent",
		"message_id":      message.ID.String(),
		"conversation_id": message.ConversationID.String(),
		"sender_id":       message.SenderID.String(),
		"content":         message.Content,
		"message_type":    message.MessageType,
		"timestamp":       time.Now().UTC(),
	}

	subject := fmt.Sprintf("chat.messages.%s", message.ConversationID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishConversationEvent publishes conversation events to NATS
func (s *Service) publishConversationEvent(ctx context.Context, conversationID uuid.UUID, eventType string, data map[string]interface{}) {
	event := map[string]interface{}{
		"type":            eventType,
		"conversation_id": conversationID.String(),
		"timestamp":       time.Now().UTC(),
	}

	// Merge additional data
	for k, v := range data {
		event[k] = v
	}

	subject := fmt.Sprintf("chat.conversations.%s", conversationID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}
