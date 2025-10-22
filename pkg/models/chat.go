package models

import (
	"time"

	"github.com/google/uuid"
)

// Conversation represents a conversation between users
type Conversation struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Type      string    `json:"type" db:"type"` // direct, group
	Name      *string   `json:"name,omitempty" db:"name"`
	AvatarURL *string   `json:"avatar_url,omitempty" db:"avatar_url"`
	CreatedBy uuid.UUID `json:"created_by" db:"created_by"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

// ConversationParticipant represents a participant in a conversation
type ConversationParticipant struct {
	ID             uuid.UUID  `json:"id" db:"id"`
	ConversationID uuid.UUID  `json:"conversation_id" db:"conversation_id"`
	UserID         uuid.UUID  `json:"user_id" db:"user_id"`
	Role           string     `json:"role" db:"role"` // admin, member
	JoinedAt       time.Time  `json:"joined_at" db:"joined_at"`
	LastReadAt     *time.Time `json:"last_read_at,omitempty" db:"last_read_at"`
}

// Message represents a message in a conversation
type Message struct {
	ID             uuid.UUID              `json:"id" db:"id"`
	ConversationID uuid.UUID              `json:"conversation_id" db:"conversation_id"`
	SenderID       *uuid.UUID             `json:"sender_id,omitempty" db:"sender_id"`
	Content        *string                `json:"content,omitempty" db:"content"`
	MessageType    string                 `json:"message_type" db:"message_type"` // text, image, file, system
	Metadata       map[string]interface{} `json:"metadata,omitempty" db:"metadata"`
	ParentID       *uuid.UUID             `json:"parent_id,omitempty" db:"parent_id"`
	IsEdited       bool                   `json:"is_edited" db:"is_edited"`
	IsDeleted      bool                   `json:"is_deleted" db:"is_deleted"`
	CreatedAt      time.Time              `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at" db:"updated_at"`
}

// CreateConversationRequest represents a request to create a conversation
type CreateConversationRequest struct {
	Type         string      `json:"type" binding:"required,oneof=direct group"`
	Name         *string     `json:"name,omitempty"`
	AvatarURL    *string     `json:"avatar_url,omitempty"`
	CreatedBy    uuid.UUID   `json:"-"`
	Participants []uuid.UUID `json:"participants" binding:"required,min=1"`
}

// AddParticipantRequest represents a request to add a participant
type AddParticipantRequest struct {
	UserID uuid.UUID `json:"user_id" binding:"required"`
	Role   string    `json:"role,omitempty"`
}

// SendMessageRequest represents a request to send a message
type SendMessageRequest struct {
	ConversationID uuid.UUID              `json:"conversation_id" binding:"required"`
	SenderID       uuid.UUID              `json:"-"`
	Content        string                 `json:"content" binding:"required"`
	MessageType    string                 `json:"message_type,omitempty"`
	Metadata       map[string]interface{} `json:"metadata,omitempty"`
	ParentID       *uuid.UUID             `json:"parent_id,omitempty"`
}

// UpdateMessageRequest represents a request to update a message
type UpdateMessageRequest struct {
	Content string `json:"content" binding:"required"`
}

// UploadFileRequest represents a request to upload a file
type UploadFileRequest struct {
	UserID      uuid.UUID `json:"-"`
	FileName    string    `json:"file_name" binding:"required"`
	FileSize    int64     `json:"file_size" binding:"required,min=1"`
	ContentType string    `json:"content_type" binding:"required"`
}

// GetMessagesRequest represents a request to get messages
type GetMessagesRequest struct {
	Limit  int        `json:"limit,omitempty"`
	Offset int        `json:"offset,omitempty"`
	Before *time.Time `json:"before,omitempty"`
	After  *time.Time `json:"after,omitempty"`
}

// ConversationResponse represents a conversation in API responses
type ConversationResponse struct {
	ID           uuid.UUID                 `json:"id"`
	Type         string                    `json:"type"`
	Name         *string                   `json:"name,omitempty"`
	AvatarURL    *string                   `json:"avatar_url,omitempty"`
	Participants []ConversationParticipant `json:"participants"`
	LastMessage  *MessageResponse          `json:"last_message,omitempty"`
	UnreadCount  int                       `json:"unread_count"`
	CreatedAt    time.Time                 `json:"created_at"`
	UpdatedAt    time.Time                 `json:"updated_at"`
}

// MessageResponse represents a message in API responses
type MessageResponse struct {
	ID             uuid.UUID              `json:"id"`
	ConversationID uuid.UUID              `json:"conversation_id"`
	SenderID       *uuid.UUID             `json:"sender_id,omitempty"`
	SenderName     *string                `json:"sender_name,omitempty"`
	Content        *string                `json:"content,omitempty"`
	MessageType    string                 `json:"message_type"`
	Metadata       map[string]interface{} `json:"metadata,omitempty"`
	ParentID       *uuid.UUID             `json:"parent_id,omitempty"`
	IsEdited       bool                   `json:"is_edited"`
	IsDeleted      bool                   `json:"is_deleted"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
}

// TypingIndicator represents a typing indicator
type TypingIndicator struct {
	ConversationID uuid.UUID `json:"conversation_id"`
	UserID         uuid.UUID `json:"user_id"`
	UserName       string    `json:"user_name"`
	IsTyping       bool      `json:"is_typing"`
	Timestamp      time.Time `json:"timestamp"`
}

// MessageReaction represents a reaction to a message
type MessageReaction struct {
	ID        uuid.UUID `json:"id" db:"id"`
	MessageID uuid.UUID `json:"message_id" db:"message_id"`
	UserID    uuid.UUID `json:"user_id" db:"user_id"`
	Emoji     string    `json:"emoji" db:"emoji"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// AddReactionRequest represents a request to add a reaction
type AddReactionRequest struct {
	Emoji string `json:"emoji" binding:"required"`
}

// FileUpload represents a file upload
type FileUpload struct {
	ID          uuid.UUID `json:"id" db:"id"`
	UserID      uuid.UUID `json:"user_id" db:"user_id"`
	FileName    string    `json:"file_name" db:"file_name"`
	FileSize    int64     `json:"file_size" db:"file_size"`
	ContentType string    `json:"content_type" db:"content_type"`
	StorageURL  string    `json:"storage_url" db:"storage_url"`
	UploadedAt  time.Time `json:"uploaded_at" db:"uploaded_at"`
}
