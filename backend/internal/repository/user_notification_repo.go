package repository

import (
	"context"
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type userNotificationRepository struct{ db *sql.DB }

func NewUserNotificationRepository(db *sql.DB) service.UserNotificationRepository {
	return &userNotificationRepository{db: db}
}

func (r *userNotificationRepository) ListForUser(ctx context.Context, userID int64, limit int) ([]service.UserNotification, int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,user_id,event_type,title,content,notify_mode,metadata,read_at,created_at,expires_at,
 COUNT(*) FILTER (WHERE read_at IS NULL) OVER ()
 FROM user_notifications WHERE user_id=$1 AND (expires_at IS NULL OR expires_at>NOW())
 ORDER BY created_at DESC,id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	items := make([]service.UserNotification, 0)
	var unread int64
	for rows.Next() {
		var n service.UserNotification
		if err := rows.Scan(&n.ID, &n.UserID, &n.EventType, &n.Title, &n.Content, &n.NotifyMode, &n.Metadata, &n.ReadAt, &n.CreatedAt, &n.ExpiresAt, &unread); err != nil {
			return nil, 0, err
		}
		items = append(items, n)
	}
	return items, unread, rows.Err()
}

func (r *userNotificationRepository) MarkRead(ctx context.Context, userID, id int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE user_notifications SET read_at=NOW() WHERE user_id=$1 AND id=$2 AND read_at IS NULL`, userID, id)
	return err
}
func (r *userNotificationRepository) MarkAllRead(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE user_notifications SET read_at=NOW() WHERE user_id=$1 AND read_at IS NULL`, userID)
	return err
}
