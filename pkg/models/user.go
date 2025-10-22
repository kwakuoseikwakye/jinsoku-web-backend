package models

import (
	"time"

	"github.com/google/uuid"
)

// User represents a user in the system
type User struct {
	ID            uuid.UUID `json:"id" db:"id"`
	Email         string    `json:"email" db:"email"`
	PasswordHash  string    `json:"-" db:"password_hash"`
	Phone         *string   `json:"phone,omitempty" db:"phone"`
	OAuthProvider *string   `json:"oauth_provider,omitempty" db:"oauth_provider"`
	OAuthID       *string   `json:"oauth_id,omitempty" db:"oauth_id"`
	EmailVerified bool      `json:"email_verified" db:"email_verified"`
	IsActive      bool      `json:"is_active" db:"is_active"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time `json:"updated_at" db:"updated_at"`
}

// Profile represents a user's professional profile
type Profile struct {
	UserID            uuid.UUID    `json:"user_id" db:"user_id"`
	DisplayName       string       `json:"display_name" db:"display_name"`
	AvatarURL         *string      `json:"avatar_url,omitempty" db:"avatar_url"`
	Headline          *string      `json:"headline,omitempty" db:"headline"`
	Summary           *string      `json:"summary,omitempty" db:"summary"`
	Location          *string      `json:"location,omitempty" db:"location"`
	Website           *string      `json:"website,omitempty" db:"website"`
	Skills            []string     `json:"skills" db:"skills"`
	Experience        []Experience `json:"experience" db:"experience"`
	Education         []Education  `json:"education" db:"education"`
	Languages         []string     `json:"languages" db:"languages"`
	PreferredLanguage string       `json:"preferred_language" db:"preferred_language"`
	CreatedAt         time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at" db:"updated_at"`
}

// Experience represents work experience
type Experience struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Company     string     `json:"company"`
	Location    *string    `json:"location,omitempty"`
	Description *string    `json:"description,omitempty"`
	StartDate   time.Time  `json:"start_date"`
	EndDate     *time.Time `json:"end_date,omitempty"`
	IsCurrent   bool       `json:"is_current"`
}

// Education represents educational background
type Education struct {
	ID          string     `json:"id"`
	Institution string     `json:"institution"`
	Degree      string     `json:"degree"`
	Field       *string    `json:"field,omitempty"`
	StartDate   time.Time  `json:"start_date"`
	EndDate     *time.Time `json:"end_date,omitempty"`
	IsCurrent   bool       `json:"is_current"`
}

// Connection represents a connection between users
type Connection struct {
	ID              uuid.UUID `json:"id" db:"id"`
	UserID          uuid.UUID `json:"user_id" db:"user_id"`
	ConnectedUserID uuid.UUID `json:"connected_user_id" db:"connected_user_id"`
	Status          string    `json:"status" db:"status"` // pending, accepted, blocked
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" db:"updated_at"`
}

// CreateUserRequest represents a request to create a user
type CreateUserRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
	Phone    string `json:"phone,omitempty"`
}

// UpdateUserRequest represents a request to update user information
type UpdateUserRequest struct {
	Phone         *string `json:"phone,omitempty"`
	EmailVerified *bool   `json:"email_verified,omitempty"`
	IsActive      *bool   `json:"is_active,omitempty"`
}

// CreateProfileRequest represents a request to create a profile
type CreateProfileRequest struct {
	DisplayName       string                   `json:"display_name" binding:"required"`
	AvatarURL         *string                  `json:"avatar_url,omitempty"`
	Headline          *string                  `json:"headline,omitempty"`
	Summary           *string                  `json:"summary,omitempty"`
	Location          *string                  `json:"location,omitempty"`
	Website           *string                  `json:"website,omitempty"`
	Skills            []string                 `json:"skills,omitempty"`
	Experience        []map[string]interface{} `json:"experience,omitempty"`
	Education         []map[string]interface{} `json:"education,omitempty"`
	Languages         []string                 `json:"languages,omitempty"`
	PreferredLanguage *string                  `json:"preferred_language,omitempty"`
}

// SearchProfilesRequest represents a request to search profiles
type SearchProfilesRequest struct {
	Query    string   `json:"query,omitempty"`
	Location string   `json:"location,omitempty"`
	Skills   []string `json:"skills,omitempty"`
	Limit    int      `json:"limit,omitempty"`
	Offset   int      `json:"offset,omitempty"`
}

// LoginRequest represents a login request
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// OAuthLoginRequest represents an OAuth login request
type OAuthLoginRequest struct {
	Provider string `json:"provider" binding:"required,oneof=google linkedin github"`
	Code     string `json:"code" binding:"required"`
	State    string `json:"state,omitempty"`
}

// UpdateProfileRequest represents a request to update profile
type UpdateProfileRequest struct {
	DisplayName       *string       `json:"display_name,omitempty"`
	AvatarURL         *string       `json:"avatar_url,omitempty"`
	Headline          *string       `json:"headline,omitempty"`
	Summary           *string       `json:"summary,omitempty"`
	Location          *string       `json:"location,omitempty"`
	Website           *string       `json:"website,omitempty"`
	Skills            *[]string     `json:"skills,omitempty"`
	Experience        *[]Experience `json:"experience,omitempty"`
	Education         *[]Education  `json:"education,omitempty"`
	Languages         *[]string     `json:"languages,omitempty"`
	PreferredLanguage *string       `json:"preferred_language,omitempty"`
}

// ConnectionRequest represents a request to create a connection
type ConnectionRequest struct {
	ConnectedUserID uuid.UUID `json:"connected_user_id" binding:"required"`
}

// SearchUsersRequest represents a request to search users
type SearchUsersRequest struct {
	Query  string `json:"query" binding:"required"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

// UserResponse represents a user in API responses
type UserResponse struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Profile   *Profile  `json:"profile,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// ProfileResponse represents a profile in API responses
type ProfileResponse struct {
	UserID            uuid.UUID    `json:"user_id"`
	DisplayName       string       `json:"display_name"`
	AvatarURL         *string      `json:"avatar_url,omitempty"`
	Headline          *string      `json:"headline,omitempty"`
	Summary           *string      `json:"summary,omitempty"`
	Location          *string      `json:"location,omitempty"`
	Website           *string      `json:"website,omitempty"`
	Skills            []string     `json:"skills"`
	Experience        []Experience `json:"experience"`
	Education         []Education  `json:"education"`
	Languages         []string     `json:"languages"`
	PreferredLanguage string       `json:"preferred_language"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
}

// Notification represents a notification
type Notification struct {
	ID        uuid.UUID              `json:"id" db:"id"`
	UserID    uuid.UUID              `json:"user_id" db:"user_id"`
	Type      string                 `json:"type" db:"type"`
	Title     string                 `json:"title" db:"title"`
	Content   string                 `json:"content" db:"content"`
	Channel   string                 `json:"channel" db:"channel"` // push, email, in_app
	Status    string                 `json:"status" db:"status"`   // unread, read, sent
	Metadata  map[string]interface{} `json:"metadata,omitempty" db:"metadata"`
	ReadAt    *time.Time             `json:"read_at,omitempty" db:"read_at"`
	CreatedAt time.Time              `json:"created_at" db:"created_at"`
}

// PushNotificationRequest represents a request to send a push notification
type PushNotificationRequest struct {
	UserID  uuid.UUID              `json:"-"`
	Type    string                 `json:"type" binding:"required"`
	Title   string                 `json:"title" binding:"required"`
	Content string                 `json:"content" binding:"required"`
	Data    map[string]interface{} `json:"data,omitempty"`
}

// EmailNotificationRequest represents a request to send an email notification
type EmailNotificationRequest struct {
	UserID  uuid.UUID `json:"-"`
	Type    string    `json:"type" binding:"required"`
	ToEmail string    `json:"to_email" binding:"required,email"`
	ToName  string    `json:"to_name" binding:"required"`
	Subject string    `json:"subject" binding:"required"`
	Body    string    `json:"body" binding:"required"`
}

// InAppNotificationRequest represents a request to create an in-app notification
type InAppNotificationRequest struct {
	UserID   uuid.UUID              `json:"-"`
	Type     string                 `json:"type" binding:"required"`
	Title    string                 `json:"title" binding:"required"`
	Content  string                 `json:"content" binding:"required"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// EmailPreferences represents user's email notification preferences
type EmailPreferences struct {
	MessageNotifications    bool `json:"message_notifications" db:"message_notifications"`
	CallNotifications       bool `json:"call_notifications" db:"call_notifications"`
	ConnectionNotifications bool `json:"connection_notifications" db:"connection_notifications"`
	PostNotifications       bool `json:"post_notifications" db:"post_notifications"`
}

// DeviceToken represents a device token for push notifications
type DeviceToken struct {
	ID        uuid.UUID `json:"id" db:"id"`
	UserID    uuid.UUID `json:"user_id" db:"user_id"`
	Token     string    `json:"token" db:"token"`
	Platform  string    `json:"platform" db:"platform"` // android, ios
	DeviceID  string    `json:"device_id" db:"device_id"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

// DeviceTokenRequest represents a request to register a device token
type DeviceTokenRequest struct {
	ID       uuid.UUID `json:"-"`
	UserID   uuid.UUID `json:"-"`
	Token    string    `json:"token" binding:"required"`
	Platform string    `json:"platform" binding:"required,oneof=android ios"`
	DeviceID string    `json:"device_id" binding:"required"`
}
