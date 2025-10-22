package models

import (
	"time"

	"github.com/google/uuid"
)

// CallSession represents a call session
type CallSession struct {
	ID             uuid.UUID  `json:"id" db:"id"`
	ConversationID uuid.UUID  `json:"conversation_id" db:"conversation_id"`
	Type           string     `json:"type" db:"type"`     // audio, video
	Status         string     `json:"status" db:"status"` // active, ended
	StartedAt      time.Time  `json:"started_at" db:"started_at"`
	EndedAt        *time.Time `json:"ended_at,omitempty" db:"ended_at"`
	RecordingURL   *string    `json:"recording_url,omitempty" db:"recording_url"`
}

// CallParticipant represents a participant in a call
type CallParticipant struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	CallSessionID uuid.UUID  `json:"call_session_id" db:"call_session_id"`
	UserID        uuid.UUID  `json:"user_id" db:"user_id"`
	JoinedAt      time.Time  `json:"joined_at" db:"joined_at"`
	LeftAt        *time.Time `json:"left_at,omitempty" db:"left_at"`
}

// CreateCallSessionRequest represents a request to create a call session
type CreateCallSessionRequest struct {
	ConversationID uuid.UUID   `json:"conversation_id" binding:"required"`
	Type           string      `json:"type" binding:"required,oneof=audio video"`
	Participants   []uuid.UUID `json:"participants" binding:"required,min=1"`
}

// WebRTCSignalingRequest represents a WebRTC signaling request
type WebRTCSignalingRequest struct {
	CallSessionID uuid.UUID              `json:"call_session_id" binding:"required"`
	FromUserID    uuid.UUID              `json:"-"`
	ToUserID      uuid.UUID              `json:"to_user_id" binding:"required"`
	Type          string                 `json:"type" binding:"required"` // offer, answer, ice-candidate
	Data          map[string]interface{} `json:"data" binding:"required"`
}

// GenerateAgoraTokenRequest represents a request to generate an Agora token
type GenerateAgoraTokenRequest struct {
	CallSessionID uuid.UUID `json:"call_session_id" binding:"required"`
	Channel       string    `json:"channel" binding:"required"`
	UID           string    `json:"-"`
}

// AgoraTokenResponse represents an Agora token response
type AgoraTokenResponse struct {
	Token     string    `json:"token"`
	Channel   string    `json:"channel"`
	UID       string    `json:"uid"`
	ExpiresAt time.Time `json:"expires_at"`
	AppID     string    `json:"app_id"`
}

// JoinCallRequest represents a request to join a call
type JoinCallRequest struct {
	CallSessionID uuid.UUID `json:"call_session_id" binding:"required"`
}

// EndCallRequest represents a request to end a call
type EndCallRequest struct {
	CallSessionID uuid.UUID `json:"call_session_id" binding:"required"`
}

// CallSessionResponse represents a call session in API responses
type CallSessionResponse struct {
	ID             uuid.UUID         `json:"id"`
	ConversationID uuid.UUID         `json:"conversation_id"`
	Type           string            `json:"type"`
	Status         string            `json:"status"`
	Participants   []CallParticipant `json:"participants"`
	StartedAt      time.Time         `json:"started_at"`
	EndedAt        *time.Time        `json:"ended_at,omitempty"`
	RecordingURL   *string           `json:"recording_url,omitempty"`
}

// CallParticipantResponse represents a call participant in API responses
type CallParticipantResponse struct {
	ID            uuid.UUID     `json:"id"`
	CallSessionID uuid.UUID     `json:"call_session_id"`
	UserID        uuid.UUID     `json:"user_id"`
	User          *UserResponse `json:"user,omitempty"`
	JoinedAt      time.Time     `json:"joined_at"`
	LeftAt        *time.Time    `json:"left_at,omitempty"`
}

// WebRTCSignal represents a WebRTC signaling message
type WebRTCSignal struct {
	Type      string      `json:"type"` // offer, answer, ice-candidate, hangup
	CallID    uuid.UUID   `json:"call_id"`
	UserID    uuid.UUID   `json:"user_id"`
	Data      interface{} `json:"data"`
	Timestamp time.Time   `json:"timestamp"`
}

// CallOffer represents a WebRTC offer
type CallOffer struct {
	SDP  string `json:"sdp"`
	Type string `json:"type"`
}

// CallAnswer represents a WebRTC answer
type CallAnswer struct {
	SDP  string `json:"sdp"`
	Type string `json:"type"`
}

// ICECandidate represents an ICE candidate
type ICECandidate struct {
	Candidate     string `json:"candidate"`
	SDPMLineIndex int    `json:"sdpMLineIndex"`
	SDPMid        string `json:"sdpMid"`
}

// CallNotification represents a call notification
type CallNotification struct {
	Type           string    `json:"type"` // incoming, missed, ended
	CallSessionID  uuid.UUID `json:"call_session_id"`
	ConversationID uuid.UUID `json:"conversation_id"`
	CallerID       uuid.UUID `json:"caller_id"`
	CallerName     string    `json:"caller_name"`
	CallType       string    `json:"call_type"` // audio, video
	Timestamp      time.Time `json:"timestamp"`
}
