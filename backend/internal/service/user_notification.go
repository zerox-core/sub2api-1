package service

import (
	"context"
	"encoding/json"
	"time"
)

type UserNotification struct {
	ID         int64           `json:"id"`
	UserID     int64           `json:"user_id"`
	EventType  string          `json:"event_type"`
	Title      string          `json:"title"`
	Content    string          `json:"content"`
	NotifyMode string          `json:"notify_mode"`
	Metadata   json.RawMessage `json:"metadata"`
	ReadAt     *time.Time      `json:"read_at"`
	CreatedAt  time.Time       `json:"created_at"`
	ExpiresAt  *time.Time      `json:"expires_at"`
}

type UserNotificationRepository interface {
	ListForUser(ctx context.Context, userID int64, limit int) ([]UserNotification, int64, error)
	MarkRead(ctx context.Context, userID, id int64) error
	MarkAllRead(ctx context.Context, userID int64) error
}
