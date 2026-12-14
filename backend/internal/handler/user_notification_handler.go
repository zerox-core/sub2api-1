package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type UserNotificationHandler struct {
	notifications *service.UserNotificationService
}

func NewUserNotificationHandler(notifications *service.UserNotificationService) *UserNotificationHandler {
	return &UserNotificationHandler{notifications: notifications}
}

func (h *UserNotificationHandler) List(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "30"))
	if err != nil {
		response.BadRequest(c, "Invalid limit")
		return
	}
	items, unread, err := h.notifications.ListForUser(c.Request.Context(), subject.UserID, limit)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"notifications": items, "unread_count": unread})
}

func (h *UserNotificationHandler) MarkRead(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid notification ID")
		return
	}
	if response.ErrorFrom(c, h.notifications.MarkRead(c.Request.Context(), subject.UserID, id)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *UserNotificationHandler) MarkAllRead(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	if response.ErrorFrom(c, h.notifications.MarkAllRead(c.Request.Context(), subject.UserID)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}
