// Package repository provides data access for the chat service.
package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// ChatMessage is a persisted chat message.
type ChatMessage struct {
	ID             uuid.UUID `json:"id"`
	ConversationID string    `json:"conversation_id"`
	SenderID       string    `json:"sender_id"`
	Body           string    `json:"body"`
	IsRead         bool      `json:"is_read"`
	SentAt         time.Time `json:"sent_at"`
}

type MessageList struct {
	Messages []ChatMessage `json:"messages"`
	HasMore  bool          `json:"has_more"`
}

func (ml *MessageList) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Messages []ChatMessage `json:"messages"`
		HasMore  bool          `json:"has_more"`
	}{Messages: ml.Messages, HasMore: ml.HasMore})
}

// MessageRepository handles message persistence.
type MessageRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewMessageRepository(db *pgxpool.Pool, logger *zap.Logger) *MessageRepository {
	return &MessageRepository{db: db, logger: logger}
}

// SaveMessage persists a chat message to the database.
func (r *MessageRepository) SaveMessage(ctx context.Context, conversationID, senderID, body string) (*ChatMessage, error) {
	const q = `
		INSERT INTO messages (id, conversation_id, sender_id, body)
		VALUES ($1, $2::uuid, $3::uuid, $4)
		RETURNING id, conversation_id, sender_id, body, is_read, sent_at`

	msg := &ChatMessage{}
	err := r.db.QueryRow(ctx, q,
		uuid.New(), conversationID, senderID, body,
	).Scan(&msg.ID, &msg.ConversationID, &msg.SenderID, &msg.Body, &msg.IsRead, &msg.SentAt)
	if err != nil {
		return nil, fmt.Errorf("save message: %w", err)
	}

	// Update conversation last_message_at
	r.db.Exec(ctx, //nolint:errcheck
		"UPDATE conversations SET last_message_at = NOW() WHERE id = $1",
		conversationID)

	return msg, nil
}

// ListByConversation retrieves the most recent messages for a conversation.
func (r *MessageRepository) ListByConversation(ctx context.Context, conversationID string, limit int) (*MessageList, error) {
	const q = `
		SELECT id, conversation_id, sender_id, body, is_read, sent_at
		FROM messages
		WHERE conversation_id = $1::uuid
		ORDER BY sent_at DESC
		LIMIT $2`

	rows, err := r.db.Query(ctx, q, conversationID, limit+1)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	defer rows.Close()

	var msgs []ChatMessage
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.SenderID, &m.Body, &m.IsRead, &m.SentAt); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}

	hasMore := len(msgs) > limit
	if hasMore {
		msgs = msgs[:limit]
	}

	// Reverse so oldest is first
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}

	return &MessageList{Messages: msgs, HasMore: hasMore}, rows.Err()
}

// MarkRead marks all unread messages in a conversation as read for a given user.
func (r *MessageRepository) MarkRead(ctx context.Context, conversationID, readerID string) error {
	const q = `
		UPDATE messages SET is_read = true
		WHERE conversation_id = $1::uuid AND sender_id != $2::uuid AND is_read = false`
	_, err := r.db.Exec(ctx, q, conversationID, readerID)
	return err
}
