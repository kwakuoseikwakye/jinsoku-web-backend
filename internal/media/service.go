package media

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

// Service handles media signaling and call operations
type Service struct {
	db     *database.Pool
	cache  *cache.Client
	pubsub *pubsub.Client
	logger *logrus.Logger
}

// NewService creates a new media service
func NewService(db *database.Pool, cache *cache.Client, pubsub *pubsub.Client, logger *logrus.Logger) *Service {
	return &Service{
		db:     db,
		cache:  cache,
		pubsub: pubsub,
		logger: logger,
	}
}

// CreateCallSession creates a new call session
func (s *Service) CreateCallSession(ctx context.Context, req *models.CreateCallSessionRequest) (*models.CallSession, error) {
	callSession := &models.CallSession{
		ID:             uuid.New(),
		ConversationID: req.ConversationID,
		Type:           req.Type,
		Status:         "active",
		StartedAt:      time.Now(),
	}

	query := `
		INSERT INTO call_sessions (id, conversation_id, type, status, started_at)
		VALUES ($1, $2, $3, $4, $5)
	`

	_, err := s.db.Exec(ctx, query,
		callSession.ID, callSession.ConversationID, callSession.Type,
		callSession.Status, callSession.StartedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create call session: %w", err)
	}

	// Add participants
	for _, userID := range req.Participants {
		participant := &models.CallParticipant{
			ID:            uuid.New(),
			CallSessionID: callSession.ID,
			UserID:        userID,
			JoinedAt:      time.Now(),
		}

		participantQuery := `
			INSERT INTO call_participants (id, call_session_id, user_id, joined_at)
			VALUES ($1, $2, $3, $4)
		`
		_, err = s.db.Exec(ctx, participantQuery,
			participant.ID, participant.CallSessionID, participant.UserID, participant.JoinedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to add call participant: %w", err)
		}
	}

	// Publish call created event
	s.publishCallEvent(ctx, callSession.ID, "call_created", map[string]interface{}{
		"call_session_id": callSession.ID.String(),
		"conversation_id": callSession.ConversationID.String(),
		"type":            callSession.Type,
		"participants":    req.Participants,
	})

	return callSession, nil
}

// GetCallSession retrieves a call session by ID
func (s *Service) GetCallSession(ctx context.Context, callSessionID uuid.UUID) (*models.CallSession, error) {
	// Try cache first
	cacheKey := fmt.Sprintf("call_session:%s", callSessionID.String())
	var callSession models.CallSession
	err := s.cache.GetJSON(ctx, cacheKey, &callSession)
	if err == nil {
		return &callSession, nil
	}

	query := `
		SELECT id, conversation_id, type, status, started_at, ended_at, recording_url
		FROM call_sessions WHERE id = $1
	`

	err = s.db.QueryRow(ctx, query, callSessionID).Scan(
		&callSession.ID, &callSession.ConversationID, &callSession.Type,
		&callSession.Status, &callSession.StartedAt, &callSession.EndedAt, &callSession.RecordingURL,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("call session not found")
		}
		return nil, fmt.Errorf("failed to get call session: %w", err)
	}

	// Cache the result
	s.cache.SetJSON(ctx, cacheKey, &callSession, 15*time.Minute)

	return &callSession, nil
}

// EndCallSession ends a call session
func (s *Service) EndCallSession(ctx context.Context, callSessionID uuid.UUID) error {
	query := `
		UPDATE call_sessions 
		SET status = 'ended', ended_at = NOW()
		WHERE id = $1
	`

	_, err := s.db.Exec(ctx, query, callSessionID)
	if err != nil {
		return fmt.Errorf("failed to end call session: %w", err)
	}

	// Clear cache
	s.cache.Delete(ctx, fmt.Sprintf("call_session:%s", callSessionID.String()))

	// Publish call ended event
	s.publishCallEvent(ctx, callSessionID, "call_ended", map[string]interface{}{
		"call_session_id": callSessionID.String(),
	})

	return nil
}

// AddCallParticipant adds a participant to a call
func (s *Service) AddCallParticipant(ctx context.Context, callSessionID, userID uuid.UUID) error {
	// Check if participant already exists
	var exists bool
	checkQuery := `
		SELECT EXISTS(
			SELECT 1 FROM call_participants 
			WHERE call_session_id = $1 AND user_id = $2
		)
	`
	err := s.db.QueryRow(ctx, checkQuery, callSessionID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check participant: %w", err)
	}

	if exists {
		return fmt.Errorf("user is already a participant in this call")
	}

	// Add participant
	participant := &models.CallParticipant{
		ID:            uuid.New(),
		CallSessionID: callSessionID,
		UserID:        userID,
		JoinedAt:      time.Now(),
	}

	query := `
		INSERT INTO call_participants (id, call_session_id, user_id, joined_at)
		VALUES ($1, $2, $3, $4)
	`

	_, err = s.db.Exec(ctx, query,
		participant.ID, participant.CallSessionID, participant.UserID, participant.JoinedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to add call participant: %w", err)
	}

	// Publish participant joined event
	s.publishCallEvent(ctx, callSessionID, "participant_joined", map[string]interface{}{
		"call_session_id": callSessionID.String(),
		"user_id":         userID.String(),
	})

	return nil
}

// RemoveCallParticipant removes a participant from a call
func (s *Service) RemoveCallParticipant(ctx context.Context, callSessionID, userID uuid.UUID) error {
	query := `
		UPDATE call_participants 
		SET left_at = NOW()
		WHERE call_session_id = $1 AND user_id = $2
	`

	_, err := s.db.Exec(ctx, query, callSessionID, userID)
	if err != nil {
		return fmt.Errorf("failed to remove call participant: %w", err)
	}

	// Publish participant left event
	s.publishCallEvent(ctx, callSessionID, "participant_left", map[string]interface{}{
		"call_session_id": callSessionID.String(),
		"user_id":         userID.String(),
	})

	return nil
}

// GetCallParticipants gets participants for a call session
func (s *Service) GetCallParticipants(ctx context.Context, callSessionID uuid.UUID) ([]*models.CallParticipant, error) {
	query := `
		SELECT id, call_session_id, user_id, joined_at, left_at
		FROM call_participants 
		WHERE call_session_id = $1
		ORDER BY joined_at ASC
	`

	rows, err := s.db.Query(ctx, query, callSessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get call participants: %w", err)
	}
	defer rows.Close()

	var participants []*models.CallParticipant
	for rows.Next() {
		var participant models.CallParticipant
		err := rows.Scan(
			&participant.ID, &participant.CallSessionID, &participant.UserID,
			&participant.JoinedAt, &participant.LeftAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan call participant: %w", err)
		}
		participants = append(participants, &participant)
	}

	return participants, nil
}

// GetUserCallHistory gets call history for a user
func (s *Service) GetUserCallHistory(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*models.CallSession, error) {
	query := `
		SELECT DISTINCT cs.id, cs.conversation_id, cs.type, cs.status, cs.started_at, cs.ended_at, cs.recording_url
		FROM call_sessions cs
		INNER JOIN call_participants cp ON cs.id = cp.call_session_id
		WHERE cp.user_id = $1
		ORDER BY cs.started_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get call history: %w", err)
	}
	defer rows.Close()

	var callSessions []*models.CallSession
	for rows.Next() {
		var callSession models.CallSession
		err := rows.Scan(
			&callSession.ID, &callSession.ConversationID, &callSession.Type,
			&callSession.Status, &callSession.StartedAt, &callSession.EndedAt, &callSession.RecordingURL,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan call session: %w", err)
		}
		callSessions = append(callSessions, &callSession)
	}

	return callSessions, nil
}

// GenerateAgoraToken generates an Agora token for a call
func (s *Service) GenerateAgoraToken(ctx context.Context, req *models.GenerateAgoraTokenRequest) (*models.AgoraTokenResponse, error) {
	// TODO: Implement Agora token generation
	// For now, return a mock response
	tokenResponse := &models.AgoraTokenResponse{
		Token:     fmt.Sprintf("mock_token_%s", uuid.New().String()),
		Channel:   req.Channel,
		UID:       req.UID,
		ExpiresAt: time.Now().Add(24 * time.Hour),
		AppID:     "mock_app_id",
	}

	// Publish token generated event
	s.publishCallEvent(ctx, req.CallSessionID, "agora_token_generated", map[string]interface{}{
		"call_session_id": req.CallSessionID.String(),
		"channel":         req.Channel,
		"uid":             req.UID,
	})

	return tokenResponse, nil
}

// HandleWebRTCSignaling handles WebRTC signaling messages
func (s *Service) HandleWebRTCSignaling(ctx context.Context, req *models.WebRTCSignalingRequest) error {
	// Validate call session exists
	_, err := s.GetCallSession(ctx, req.CallSessionID)
	if err != nil {
		return fmt.Errorf("call session not found: %w", err)
	}

	// Publish signaling event
	s.publishSignalingEvent(ctx, req.CallSessionID, req.Type, map[string]interface{}{
		"call_session_id": req.CallSessionID.String(),
		"from_user_id":    req.FromUserID.String(),
		"to_user_id":      req.ToUserID.String(),
		"type":            req.Type,
		"data":            req.Data,
	})

	return nil
}

// UpdateCallRecording updates the recording URL for a call session
func (s *Service) UpdateCallRecording(ctx context.Context, callSessionID uuid.UUID, recordingURL string) error {
	query := `
		UPDATE call_sessions 
		SET recording_url = $1
		WHERE id = $2
	`

	_, err := s.db.Exec(ctx, query, recordingURL, callSessionID)
	if err != nil {
		return fmt.Errorf("failed to update call recording: %w", err)
	}

	// Clear cache
	s.cache.Delete(ctx, fmt.Sprintf("call_session:%s", callSessionID.String()))

	// Publish recording updated event
	s.publishCallEvent(ctx, callSessionID, "recording_updated", map[string]interface{}{
		"call_session_id": callSessionID.String(),
		"recording_url":   recordingURL,
	})

	return nil
}

// GetActiveCalls gets all active calls
func (s *Service) GetActiveCalls(ctx context.Context) ([]*models.CallSession, error) {
	query := `
		SELECT id, conversation_id, type, status, started_at, ended_at, recording_url
		FROM call_sessions 
		WHERE status = 'active'
		ORDER BY started_at DESC
	`

	rows, err := s.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get active calls: %w", err)
	}
	defer rows.Close()

	var callSessions []*models.CallSession
	for rows.Next() {
		var callSession models.CallSession
		err := rows.Scan(
			&callSession.ID, &callSession.ConversationID, &callSession.Type,
			&callSession.Status, &callSession.StartedAt, &callSession.EndedAt, &callSession.RecordingURL,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan call session: %w", err)
		}
		callSessions = append(callSessions, &callSession)
	}

	return callSessions, nil
}

// publishCallEvent publishes call events to NATS
func (s *Service) publishCallEvent(ctx context.Context, callSessionID uuid.UUID, eventType string, data map[string]interface{}) {
	event := map[string]interface{}{
		"type":            eventType,
		"call_session_id": callSessionID.String(),
		"timestamp":       time.Now().UTC(),
	}

	// Merge additional data
	for k, v := range data {
		event[k] = v
	}

	subject := fmt.Sprintf("media.calls.%s", callSessionID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishSignalingEvent publishes WebRTC signaling events to NATS
func (s *Service) publishSignalingEvent(ctx context.Context, callSessionID uuid.UUID, signalType string, data map[string]interface{}) {
	event := map[string]interface{}{
		"type":            "webrtc_signaling",
		"signal_type":     signalType,
		"call_session_id": callSessionID.String(),
		"timestamp":       time.Now().UTC(),
	}

	// Merge additional data
	for k, v := range data {
		event[k] = v
	}

	subject := fmt.Sprintf("media.signaling.%s", callSessionID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}
