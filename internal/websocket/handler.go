package websocket

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/middleware"
	"github.com/sirupsen/logrus"
)

const (
	// Time allowed to write a message to the peer
	writeWait = 10 * time.Second

	// Time allowed to read the next pong message from the peer
	pongWait = 60 * time.Second

	// Send pings to peer with this period. Must be less than pongWait
	pingPeriod = (pongWait * 9) / 10

	// Maximum message size allowed from peer
	maxMessageSize = 512
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		// TODO: Implement proper origin checking for production
		return true
	},
}

// Handler handles WebSocket connections
type Handler struct {
	service *Service
	logger  *logrus.Logger
}

// NewHandler creates a new WebSocket handler
func NewHandler(service *Service, logger *logrus.Logger) *Handler {
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// HandleWebSocket handles WebSocket connections
func (h *Handler) HandleWebSocket(c *gin.Context) {
	// Get user ID from JWT token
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

	// Upgrade HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.logger.Errorf("Failed to upgrade connection: %v", err)
		return
	}

	// Create connection object
	connection := &Connection{
		ID:       uuid.New(),
		UserID:   userID,
		Conn:     conn,
		Send:     make(chan []byte, 256),
		Service:  h.service,
		LastPing: time.Now(),
	}

	// Register connection
	h.service.register <- connection

	// Start goroutines for reading and writing
	go h.writePump(connection)
	go h.readPump(connection)
}

// readPump pumps messages from the WebSocket connection to the hub
func (h *Handler) readPump(conn *Connection) {
	defer func() {
		h.service.unregister <- conn
		conn.Conn.Close()
	}()

	conn.Conn.SetReadLimit(maxMessageSize)
	conn.Conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.Conn.SetPongHandler(func(string) error {
		conn.Conn.SetReadDeadline(time.Now().Add(pongWait))
		conn.LastPing = time.Now()
		return nil
	})

	for {
		var msg Message
		err := conn.Conn.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				h.logger.Errorf("WebSocket error: %v", err)
			}
			break
		}

		// Handle incoming message
		h.handleIncomingMessage(conn, msg)
	}
}

// writePump pumps messages from the hub to the WebSocket connection
func (h *Handler) writePump(conn *Connection) {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		conn.Conn.Close()
	}()

	for {
		select {
		case message, ok := <-conn.Send:
			conn.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				conn.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := conn.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			// Add queued chat messages to the current websocket message
			n := len(conn.Send)
			for i := 0; i < n; i++ {
				w.Write([]byte{'\n'})
				w.Write(<-conn.Send)
			}

			if err := w.Close(); err != nil {
				return
			}
		case <-ticker.C:
			conn.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := conn.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// handleIncomingMessage handles incoming WebSocket messages
func (h *Handler) handleIncomingMessage(conn *Connection, msg Message) {
	switch msg.Type {
	case "ping":
		h.handlePing(conn, msg)
	case "join_room":
		h.handleJoinRoom(conn, msg)
	case "leave_room":
		h.handleLeaveRoom(conn, msg)
	case "typing":
		h.handleTyping(conn, msg)
	case "stop_typing":
		h.handleStopTyping(conn, msg)
	case "presence":
		h.handlePresence(conn, msg)
	default:
		h.logger.Warnf("Unknown message type: %s", msg.Type)
	}
}

// handlePing handles ping messages
func (h *Handler) handlePing(conn *Connection, msg Message) {
	response := Message{
		Type:      "pong",
		Timestamp: time.Now(),
		UserID:    conn.UserID,
	}

	responseBytes, err := json.Marshal(response)
	if err != nil {
		h.logger.Errorf("Failed to marshal pong response: %v", err)
		return
	}

	select {
	case conn.Send <- responseBytes:
	default:
		h.logger.Warnf("Failed to send pong to user %s", conn.UserID)
	}
}

// handleJoinRoom handles join room messages
func (h *Handler) handleJoinRoom(conn *Connection, msg Message) {
	roomID, ok := msg.Data["room_id"].(string)
	if !ok {
		h.logger.Warnf("Invalid room_id in join_room message")
		return
	}

	h.service.JoinRoom(conn, roomID)

	response := Message{
		Type: "room_joined",
		Data: map[string]interface{}{
			"room_id": roomID,
		},
		Timestamp: time.Now(),
		UserID:    conn.UserID,
	}

	responseBytes, err := json.Marshal(response)
	if err != nil {
		h.logger.Errorf("Failed to marshal room_joined response: %v", err)
		return
	}

	select {
	case conn.Send <- responseBytes:
	default:
		h.logger.Warnf("Failed to send room_joined to user %s", conn.UserID)
	}
}

// handleLeaveRoom handles leave room messages
func (h *Handler) handleLeaveRoom(conn *Connection, msg Message) {
	roomID, ok := msg.Data["room_id"].(string)
	if !ok {
		h.logger.Warnf("Invalid room_id in leave_room message")
		return
	}

	h.service.LeaveRoom(conn, roomID)

	response := Message{
		Type: "room_left",
		Data: map[string]interface{}{
			"room_id": roomID,
		},
		Timestamp: time.Now(),
		UserID:    conn.UserID,
	}

	responseBytes, err := json.Marshal(response)
	if err != nil {
		h.logger.Errorf("Failed to marshal room_left response: %v", err)
		return
	}

	select {
	case conn.Send <- responseBytes:
	default:
		h.logger.Warnf("Failed to send room_left to user %s", conn.UserID)
	}
}

// handleTyping handles typing indicator messages
func (h *Handler) handleTyping(conn *Connection, msg Message) {
	conversationID, ok := msg.Data["conversation_id"].(string)
	if !ok {
		h.logger.Warnf("Invalid conversation_id in typing message")
		return
	}

	// Broadcast typing indicator to other participants
	typingMsg := Message{
		Type: "user_typing",
		Data: map[string]interface{}{
			"conversation_id": conversationID,
			"user_id":         conn.UserID.String(),
			"user_name":       msg.Data["user_name"],
		},
		Timestamp: time.Now(),
		UserID:    conn.UserID,
	}

	// TODO: Get conversation participants and send to them
	// For now, broadcast to all connections
	h.service.broadcast <- func() []byte {
		bytes, _ := json.Marshal(typingMsg)
		return bytes
	}()
}

// handleStopTyping handles stop typing indicator messages
func (h *Handler) handleStopTyping(conn *Connection, msg Message) {
	conversationID, ok := msg.Data["conversation_id"].(string)
	if !ok {
		h.logger.Warnf("Invalid conversation_id in stop_typing message")
		return
	}

	// Broadcast stop typing indicator to other participants
	stopTypingMsg := Message{
		Type: "user_stopped_typing",
		Data: map[string]interface{}{
			"conversation_id": conversationID,
			"user_id":         conn.UserID.String(),
		},
		Timestamp: time.Now(),
		UserID:    conn.UserID,
	}

	// TODO: Get conversation participants and send to them
	// For now, broadcast to all connections
	h.service.broadcast <- func() []byte {
		bytes, _ := json.Marshal(stopTypingMsg)
		return bytes
	}()
}

// handlePresence handles presence update messages
func (h *Handler) handlePresence(conn *Connection, msg Message) {
	status, ok := msg.Data["status"].(string)
	if !ok {
		h.logger.Warnf("Invalid status in presence message")
		return
	}

	// Update user presence
	h.service.updatePresence(conn.UserID, status)

	response := Message{
		Type: "presence_updated",
		Data: map[string]interface{}{
			"user_id": conn.UserID.String(),
			"status":  status,
		},
		Timestamp: time.Now(),
		UserID:    conn.UserID,
	}

	responseBytes, err := json.Marshal(response)
	if err != nil {
		h.logger.Errorf("Failed to marshal presence_updated response: %v", err)
		return
	}

	select {
	case conn.Send <- responseBytes:
	default:
		h.logger.Warnf("Failed to send presence_updated to user %s", conn.UserID)
	}
}
