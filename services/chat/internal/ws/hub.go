// Package ws implements the WebSocket hub for real-time chat.
package ws

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/workmatch/chat/internal/repository"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true }, // TODO: tighten in production
	HandshakeTimeout: 5 * time.Second,
}

// Message is a chat message exchanged over WebSocket.
type Message struct {
	Type           string `json:"type"` // "send" | "message" | "typing" | "read" | "error"
	ConversationID string `json:"conversation_id"`
	MessageID      string `json:"message_id,omitempty"`
	SenderID       string `json:"sender_id,omitempty"`
	Body           string `json:"body,omitempty"`
	SentAt         string `json:"sent_at,omitempty"`
}

// Client represents a single connected WebSocket client.
type Client struct {
	hub            *Hub
	conn           *websocket.Conn
	send           chan []byte
	userID         string
	conversationID string
}

// Hub manages all connected WebSocket clients and message routing.
type Hub struct {
	clients    map[string]*Client // keyed by userID
	register   chan *Client
	unregister chan *Client
	broadcast  chan *Message
	mu         sync.RWMutex
	rdb        *redis.Client
	msgRepo    *repository.MessageRepository
	logger     *zap.Logger
}

func NewHub(rdb *redis.Client, msgRepo *repository.MessageRepository, logger *zap.Logger) *Hub {
	return &Hub{
		clients:    make(map[string]*Client),
		register:   make(chan *Client, 64),
		unregister: make(chan *Client, 64),
		broadcast:  make(chan *Message, 256),
		rdb:        rdb,
		msgRepo:    msgRepo,
		logger:     logger,
	}
}

// Run is the main event loop for the hub. Must be called in a goroutine.
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client.userID] = client
			h.mu.Unlock()
			h.logger.Info("Client connected", zap.String("user_id", client.userID))

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client.userID]; ok {
				delete(h.clients, client.userID)
				close(client.send)
			}
			h.mu.Unlock()
			h.logger.Info("Client disconnected", zap.String("user_id", client.userID))

		case msg := <-h.broadcast:
			data, err := json.Marshal(msg)
			if err != nil {
				continue
			}
			// Persist to DB and forward to recipient
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			h.msgRepo.SaveMessage(ctx, msg.ConversationID, msg.SenderID, msg.Body) //nolint:errcheck
			cancel()

			// Attempt local delivery
			h.mu.RLock()
			// In production: route via Redis pub/sub for multi-instance delivery
			for _, client := range h.clients {
				select {
				case client.send <- data:
				default:
					// Client buffer full — drop message for now
					h.logger.Warn("Client send buffer full", zap.String("user_id", client.userID))
				}
			}
			h.mu.RUnlock()
		}
	}
}

// ServeWS upgrades an HTTP connection to WebSocket and registers the client.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, jwtSecret string) {
	// Extract user from JWT query param (WebSocket can't set Authorization header)
	tokenStr := r.URL.Query().Get("token")
	userID, err := extractUserIDFromToken(tokenStr, jwtSecret)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Error("WebSocket upgrade failed", zap.Error(err))
		return
	}

	client := &Client{
		hub:    h,
		conn:   conn,
		send:   make(chan []byte, 256),
		userID: userID,
	}

	h.register <- client

	// Start read/write pumps
	go client.writePump()
	go client.readPump(h)
}

// readPump reads messages from the WebSocket connection.
func (c *Client) readPump(hub *Hub) {
	defer func() {
		hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(4096)
	c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, rawMsg, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				hub.logger.Error("WebSocket read error", zap.Error(err), zap.String("user_id", c.userID))
			}
			return
		}

		var msg Message
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			continue
		}

		switch msg.Type {
		case "send":
			msg.SenderID = c.userID
			msg.SentAt = time.Now().UTC().Format(time.RFC3339)
			msg.Type = "message"
			hub.broadcast <- &msg

		case "typing":
			msg.SenderID = c.userID
			data, _ := json.Marshal(msg)
			hub.mu.RLock()
			for uid, client := range hub.clients {
				if uid != c.userID {
					select {
					case client.send <- data:
					default:
					}
				}
			}
			hub.mu.RUnlock()
		}
	}
}

// writePump writes messages from the send channel to the WebSocket connection.
func (c *Client) writePump() {
	ticker := time.NewTicker(50 * time.Second)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{}) //nolint:errcheck
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func extractUserIDFromToken(tokenStr, secret string) (string, error) {
	if tokenStr == "" {
		return "", errors.New("missing token")
	}
	type claims struct {
		UserID string `json:"sub"`
		jwt.RegisteredClaims
	}
	token, err := jwt.ParseWithClaims(tokenStr, &claims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !token.Valid {
		return "", errors.New("invalid token")
	}
	c, ok := token.Claims.(*claims)
	if !ok {
		return "", errors.New("invalid claims")
	}
	return c.UserID, nil
}
