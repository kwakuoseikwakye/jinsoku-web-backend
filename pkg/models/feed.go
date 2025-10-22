package models

import (
	"time"

	"github.com/google/uuid"
)

// Post represents a post in the feed
type Post struct {
	ID           uuid.UUID `json:"id" db:"id"`
	UserID       uuid.UUID `json:"user_id" db:"user_id"`
	Content      string    `json:"content" db:"content"`
	MediaURLs    []string  `json:"media_urls" db:"media_urls"`
	Visibility   string    `json:"visibility" db:"visibility"` // public, connections, private
	LikeCount    int       `json:"like_count" db:"like_count"`
	CommentCount int       `json:"comment_count" db:"comment_count"`
	ShareCount   int       `json:"share_count" db:"share_count"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time `json:"updated_at" db:"updated_at"`
}

// PostReaction represents a reaction to a post
type PostReaction struct {
	ID           uuid.UUID `json:"id" db:"id"`
	PostID       uuid.UUID `json:"post_id" db:"post_id"`
	UserID       uuid.UUID `json:"user_id" db:"user_id"`
	ReactionType string    `json:"reaction_type" db:"reaction_type"` // like, love, insightful
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}

// Comment represents a comment on a post
type Comment struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	PostID    uuid.UUID  `json:"post_id" db:"post_id"`
	UserID    uuid.UUID  `json:"user_id" db:"user_id"`
	Content   string     `json:"content" db:"content"`
	ParentID  *uuid.UUID `json:"parent_id,omitempty" db:"parent_id"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt time.Time  `json:"updated_at" db:"updated_at"`
}

// CreatePostRequest represents a request to create a post
type CreatePostRequest struct {
	UserID     uuid.UUID `json:"-"`
	Content    string    `json:"content" binding:"required"`
	MediaURLs  []string  `json:"media_urls,omitempty"`
	Visibility string    `json:"visibility,omitempty"`
}

// UpdatePostRequest represents a request to update a post
type UpdatePostRequest struct {
	Content    *string   `json:"content,omitempty"`
	MediaURLs  *[]string `json:"media_urls,omitempty"`
	Visibility *string   `json:"visibility,omitempty"`
}

// CreateCommentRequest represents a request to create a comment
type CreateCommentRequest struct {
	PostID   uuid.UUID  `json:"post_id" binding:"required"`
	UserID   uuid.UUID  `json:"-"`
	Content  string     `json:"content" binding:"required"`
	ParentID *uuid.UUID `json:"parent_id,omitempty"`
}

// UpdateCommentRequest represents a request to update a comment
type UpdateCommentRequest struct {
	Content string `json:"content" binding:"required"`
}

// AddPostReactionRequest represents a request to add a reaction to a post
type AddPostReactionRequest struct {
	PostID       uuid.UUID `json:"-"`
	UserID       uuid.UUID `json:"-"`
	ReactionType string    `json:"reaction_type" binding:"required,oneof=like love insightful"`
}

// SharePostRequest represents a request to share a post
type SharePostRequest struct {
	PostID     uuid.UUID `json:"-"`
	UserID     uuid.UUID `json:"-"`
	Content    string    `json:"content,omitempty"`
	Visibility string    `json:"visibility,omitempty"`
}

// GetFeedRequest represents a request to get feed
type GetFeedRequest struct {
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

// PostResponse represents a post in API responses
type PostResponse struct {
	ID           uuid.UUID         `json:"id"`
	UserID       uuid.UUID         `json:"user_id"`
	User         *UserResponse     `json:"user,omitempty"`
	Content      string            `json:"content"`
	MediaURLs    []string          `json:"media_urls"`
	Visibility   string            `json:"visibility"`
	LikeCount    int               `json:"like_count"`
	CommentCount int               `json:"comment_count"`
	ShareCount   int               `json:"share_count"`
	UserReaction *string           `json:"user_reaction,omitempty"`
	Comments     []CommentResponse `json:"comments,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// CommentResponse represents a comment in API responses
type CommentResponse struct {
	ID        uuid.UUID         `json:"id"`
	PostID    uuid.UUID         `json:"post_id"`
	UserID    uuid.UUID         `json:"user_id"`
	User      *UserResponse     `json:"user,omitempty"`
	Content   string            `json:"content"`
	ParentID  *uuid.UUID        `json:"parent_id,omitempty"`
	Replies   []CommentResponse `json:"replies,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// Activity represents an activity in the feed
type Activity struct {
	ID        uuid.UUID              `json:"id" db:"id"`
	UserID    uuid.UUID              `json:"user_id" db:"user_id"`
	Type      string                 `json:"type" db:"type"` // post, comment, like, share
	TargetID  uuid.UUID              `json:"target_id" db:"target_id"`
	Metadata  map[string]interface{} `json:"metadata,omitempty" db:"metadata"`
	CreatedAt time.Time              `json:"created_at" db:"created_at"`
}

// GetActivitiesRequest represents a request to get activities
type GetActivitiesRequest struct {
	UserID *uuid.UUID `json:"user_id,omitempty"`
	Type   *string    `json:"type,omitempty"`
	Limit  int        `json:"limit,omitempty"`
	Offset int        `json:"offset,omitempty"`
}

// ActivityResponse represents an activity in API responses
type ActivityResponse struct {
	ID        uuid.UUID              `json:"id"`
	UserID    uuid.UUID              `json:"user_id"`
	User      *UserResponse          `json:"user,omitempty"`
	Type      string                 `json:"type"`
	TargetID  uuid.UUID              `json:"target_id"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
}
