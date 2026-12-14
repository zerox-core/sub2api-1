package service

import (
	"context"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var errInvalidNotification = infraerrors.BadRequest("INVALID_USER_NOTIFICATION", "Invalid notification parameters")

type UserNotificationService struct {
	repo UserNotificationRepository
}

func NewUserNotificationService(repo UserNotificationRepository) *UserNotificationService {
	return &UserNotificationService{repo: repo}
}
func (s *UserNotificationService) ListForUser(ctx context.Context, userID int64, limit int) ([]UserNotification, int64, error) {
	if userID <= 0 || limit < 1 || limit > 1000 {
		return nil, 0, errInvalidNotification
	}
	return s.repo.ListForUser(ctx, userID, limit)
}
func (s *UserNotificationService) MarkRead(ctx context.Context, userID, id int64) error {
	if userID <= 0 || id <= 0 {
		return errInvalidNotification
	}
	return s.repo.MarkRead(ctx, userID, id)
}
func (s *UserNotificationService) MarkAllRead(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return errInvalidNotification
	}
	return s.repo.MarkAllRead(ctx, userID)
}
