package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/pubsub"
	"github.com/sirupsen/logrus"
)

// Service handles WebSocket connections and real-time messaging
type Service struct {
	cache  *cache.Client
	pubsub *pubsub.Client
	logger *logrus.Logger

	// Connection management
	connections map[uuid.UUID]*Connection
	rooms       map[string]map[uuid.UUID]*Connection
	mu          sync.RWMutex

	// Message channels
	broadcast  chan []byte
	register   chan *Connection
	unregister chan *Connection
}

// Connection represents a WebSocket connection
type Connection struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Conn     *websocket.Conn
	Send     chan []byte
	Service  *Service
	LastPing time.Time
}

// Message represents a WebSocket message
type Message struct {
	Type      string                 `json:"type"`
	Data      map[string]interface{} `json:"data,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	UserID    uuid.UUID              `json:"user_id,omitempty"`
}

// NewService creates a new WebSocket service
func NewService(cache *cache.Client, pubsub *pubsub.Client, logger *logrus.Logger) *Service {
	return &Service{
		cache:       cache,
		pubsub:      pubsub,
		logger:      logger,
		connections: make(map[uuid.UUID]*Connection),
		rooms:       make(map[string]map[uuid.UUID]*Connection),
		broadcast:   make(chan []byte),
		register:    make(chan *Connection),
		unregister:  make(chan *Connection),
	}
}

// Start starts the WebSocket service
func (s *Service) Start(ctx context.Context) {
	// Start NATS subscriptions
	go s.subscribeToEvents(ctx)

	// Start connection manager
	go s.manageConnections(ctx)

	// Start presence heartbeat
	go s.presenceHeartbeat(ctx)

	s.logger.Info("WebSocket service started")
}

// manageConnections handles connection lifecycle
func (s *Service) manageConnections(ctx context.Context) {
	for {
		select {
		case conn := <-s.register:
			s.registerConnection(conn)
		case conn := <-s.unregister:
			s.unregisterConnection(conn)
		case message := <-s.broadcast:
			s.broadcastMessage(message)
		case <-ctx.Done():
			return
		}
	}
}

// registerConnection registers a new WebSocket connection
func (s *Service) registerConnection(conn *Connection) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.connections[conn.ID] = conn

	// Add to user's presence
	s.updatePresence(conn.UserID, "online")

	// Subscribe to user-specific events
	s.subscribeToUserEvents(conn.UserID)

	s.logger.Infof("Connection registered: %s (user: %s)", conn.ID, conn.UserID)
}

// unregisterConnection unregisters a WebSocket connection
func (s *Service) unregisterConnection(conn *Connection) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.connections, conn.ID)

	// Remove from all rooms
	for roomID, room := range s.rooms {
		delete(room, conn.ID)
		if len(room) == 0 {
			delete(s.rooms, roomID)
		}
	}

	// Update presence to offline
	s.updatePresence(conn.UserID, "offline")

	close(conn.Send)
	s.logger.Infof("Connection unregistered: %s (user: %s)", conn.ID, conn.UserID)
}

// broadcastMessage broadcasts a message to all connections
func (s *Service) broadcastMessage(message []byte) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, conn := range s.connections {
		select {
		case conn.Send <- message:
		default:
			close(conn.Send)
			delete(s.connections, conn.ID)
		}
	}
}

// subscribeToEvents subscribes to NATS events
func (s *Service) subscribeToEvents(ctx context.Context) {
	// Subscribe to chat messages
	s.pubsub.SubscribeJSON(ctx, "chat.messages.*", func(subject string, data interface{}) {
		s.handleChatMessage(subject, data)
	})

	// Subscribe to user updates
	s.pubsub.SubscribeJSON(ctx, "user.updates", func(subject string, data interface{}) {
		s.handleUserUpdate(subject, data)
	})

	// Subscribe to profile updates
	s.pubsub.SubscribeJSON(ctx, "profile.updates", func(subject string, data interface{}) {
		s.handleProfileUpdate(subject, data)
	})

	// Subscribe to connection events
	s.pubsub.SubscribeJSON(ctx, "connection.events", func(subject string, data interface{}) {
		s.handleConnectionEvent(subject, data)
	})

	// Subscribe to presence updates
	s.pubsub.SubscribeJSON(ctx, "presence.updates", func(subject string, data interface{}) {
		s.handlePresenceUpdate(subject, data)
	})
}

// subscribeToUserEvents subscribes to user-specific events
func (s *Service) subscribeToUserEvents(userID uuid.UUID) {
	subject := fmt.Sprintf("user.%s.*", userID.String())
	s.pubsub.SubscribeJSON(context.Background(), subject, func(subject string, data interface{}) {
		s.handleUserSpecificEvent(userID, subject, data)
	})
}

// handleChatMessage handles incoming chat messages
func (s *Service) handleChatMessage(subject string, data interface{}) {
	// Extract conversation ID from subject
	// Subject format: chat.messages.{conversation_id}
	conversationID := extractConversationID(subject)
	if conversationID == "" {
		return
	}

	// Get participants of this conversation
	participants := s.getConversationParticipants(conversationID)
	if len(participants) == 0 {
		return
	}

	// Create message for WebSocket
	message := Message{
		Type:      "message",
		Data:      data.(map[string]interface{}),
		Timestamp: time.Now(),
	}

	messageBytes, err := json.Marshal(message)
	if err != nil {
		s.logger.Errorf("Failed to marshal message: %v", err)
		return
	}

	// Send to all participants
	s.sendToUsers(participants, messageBytes)
}

// handleUserUpdate handles user update events
func (s *Service) handleUserUpdate(subject string, data interface{}) {
	message := Message{
		Type:      "user_updated",
		Data:      data.(map[string]interface{}),
		Timestamp: time.Now(),
	}

	messageBytes, err := json.Marshal(message)
	if err != nil {
		s.logger.Errorf("Failed to marshal user update: %v", err)
		return
	}

	s.broadcast <- messageBytes
}

// handleProfileUpdate handles profile update events
func (s *Service) handleProfileUpdate(subject string, data interface{}) {
	message := Message{
		Type:      "profile_updated",
		Data:      data.(map[string]interface{}),
		Timestamp: time.Now(),
	}

	messageBytes, err := json.Marshal(message)
	if err != nil {
		s.logger.Errorf("Failed to marshal profile update: %v", err)
		return
	}

	s.broadcast <- messageBytes
}

// handleConnectionEvent handles connection events
func (s *Service) handleConnectionEvent(subject string, data interface{}) {
	message := Message{
		Type:      "connection_event",
		Data:      data.(map[string]interface{}),
		Timestamp: time.Now(),
	}

	messageBytes, err := json.Marshal(message)
	if err != nil {
		s.logger.Errorf("Failed to marshal connection event: %v", err)
		return
	}

	s.broadcast <- messageBytes
}

// handlePresenceUpdate handles presence update events
func (s *Service) handlePresenceUpdate(subject string, data interface{}) {
	message := Message{
		Type:      "presence_update",
		Data:      data.(map[string]interface{}),
		Timestamp: time.Now(),
	}

	messageBytes, err := json.Marshal(message)
	if err != nil {
		s.logger.Errorf("Failed to marshal presence update: %v", err)
		return
	}

	s.broadcast <- messageBytes
}

// handleUserSpecificEvent handles user-specific events
func (s *Service) handleUserSpecificEvent(userID uuid.UUID, subject string, data interface{}) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Find connections for this user
	for _, conn := range s.connections {
		if conn.UserID == userID {
			message := Message{
				Type:      "notification",
				Data:      data.(map[string]interface{}),
				Timestamp: time.Now(),
				UserID:    userID,
			}

			messageBytes, err := json.Marshal(message)
			if err != nil {
				s.logger.Errorf("Failed to marshal user-specific event: %v", err)
				continue
			}

			select {
			case conn.Send <- messageBytes:
			default:
				s.logger.Warnf("Failed to send message to user %s", userID)
			}
		}
	}
}

// sendToUsers sends a message to specific users
func (s *Service) sendToUsers(userIDs []uuid.UUID, message []byte) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, userID := range userIDs {
		for _, conn := range s.connections {
			if conn.UserID == userID {
				select {
				case conn.Send <- message:
				default:
					s.logger.Warnf("Failed to send message to user %s", userID)
				}
			}
		}
	}
}

// getConversationParticipants gets participants for a conversation
func (s *Service) getConversationParticipants(conversationID string) []uuid.UUID {
	// TODO: Implement database query to get conversation participants
	// For now, return empty slice
	return []uuid.UUID{}
}

// extractConversationID extracts conversation ID from NATS subject
func extractConversationID(subject string) string {
	// Subject format: chat.messages.{conversation_id}
	parts := splitSubject(subject)
	if len(parts) >= 3 {
		return parts[2]
	}
	return ""
}

// splitSubject splits NATS subject into parts
func splitSubject(subject string) []string {
	// Simple implementation - in production, use proper NATS subject parsing
	return []string{"chat", "messages", "conversation_id"}
}

// updatePresence updates user presence
func (s *Service) updatePresence(userID uuid.UUID, status string) {
	presenceKey := fmt.Sprintf("presence:%s", userID.String())

	presenceData := map[string]interface{}{
		"user_id":   userID.String(),
		"status":    status,
		"timestamp": time.Now().UTC(),
	}

	// Store in Redis with TTL
	s.cache.SetJSON(context.Background(), presenceKey, presenceData, 30*time.Second)

	// Publish presence update
	event := map[string]interface{}{
		"type":      "presence_updated",
		"user_id":   userID.String(),
		"status":    status,
		"timestamp": time.Now().UTC(),
	}

	s.pubsub.PublishJSON(context.Background(), "presence.updates", event)
}

// presenceHeartbeat maintains presence heartbeat
func (s *Service) presenceHeartbeat(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.mu.RLock()
			for _, conn := range s.connections {
				if time.Since(conn.LastPing) > 60*time.Second {
					// Connection is stale, remove it
					s.unregister <- conn
				}
			}
			s.mu.RUnlock()
		case <-ctx.Done():
			return
		}
	}
}

// GetConnectionCount returns the number of active connections
func (s *Service) GetConnectionCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.connections)
}

// GetUserConnections returns connections for a specific user
func (s *Service) GetUserConnections(userID uuid.UUID) []*Connection {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var userConnections []*Connection
	for _, conn := range s.connections {
		if conn.UserID == userID {
			userConnections = append(userConnections, conn)
		}
	}

	return userConnections
}

// SendToUser sends a message to a specific user
func (s *Service) SendToUser(userID uuid.UUID, message Message) error {
	messageBytes, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	userConnections := s.GetUserConnections(userID)
	if len(userConnections) == 0 {
		return fmt.Errorf("user %s not connected", userID)
	}

	for _, conn := range userConnections {
		select {
		case conn.Send <- messageBytes:
		default:
			return fmt.Errorf("failed to send message to user %s", userID)
		}
	}

	return nil
}

// JoinRoom adds a connection to a room
func (s *Service) JoinRoom(conn *Connection, roomID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.rooms[roomID] == nil {
		s.rooms[roomID] = make(map[uuid.UUID]*Connection)
	}

	s.rooms[roomID][conn.ID] = conn
	s.logger.Infof("User %s joined room %s", conn.UserID, roomID)
}

// LeaveRoom removes a connection from a room
func (s *Service) LeaveRoom(conn *Connection, roomID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if room, exists := s.rooms[roomID]; exists {
		delete(room, conn.ID)
		if len(room) == 0 {
			delete(s.rooms, roomID)
		}
	}

	s.logger.Infof("User %s left room %s", conn.UserID, roomID)
}

// BroadcastToRoom broadcasts a message to all connections in a room
func (s *Service) BroadcastToRoom(roomID string, message Message) error {
	messageBytes, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	room, exists := s.rooms[roomID]
	if !exists {
		return fmt.Errorf("room %s not found", roomID)
	}

	for _, conn := range room {
		select {
		case conn.Send <- messageBytes:
		default:
			s.logger.Warnf("Failed to send message to room %s", roomID)
		}
	}

	return nil
}
