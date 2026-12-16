package admin

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type RewardCardHandler struct{ cards *service.RewardCardService }

func NewRewardCardHandler(cards *service.RewardCardService) *RewardCardHandler {
	return &RewardCardHandler{cards: cards}
}

func (h *RewardCardHandler) List(c *gin.Context) {
	var userID int64
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "Invalid user ID")
			return
		}
		userID = id
	}
	page, size := response.ParsePagination(c)
	if page-1 > math.MaxInt/size {
		response.BadRequest(c, "Invalid page")
		return
	}
	items, total, err := h.cards.ListAdmin(c.Request.Context(), userID, strings.TrimSpace(c.Query("status")), size, (page-1)*size)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"items": items, "total": total})
}

type grantRewardCardRequest struct {
	UserID        int64      `json:"user_id" binding:"gt=0"`
	Title         string     `json:"title" binding:"required"`
	DisplayLabel  string     `json:"display_label"`
	Theme         string     `json:"theme"`
	ModelPatterns []string   `json:"model_patterns"`
	Platforms     []string   `json:"platforms"`
	TotalTokens   int64      `json:"total_tokens"`
	Priority      int        `json:"priority"`
	RequireClaim  bool       `json:"require_claim"`
	ExpiresAt     *time.Time `json:"expires_at"`
	NotifyInApp   bool       `json:"notify_in_app"`
	EmailPolicy   string     `json:"email_policy"`
}

func (h *RewardCardHandler) Grant(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not found in context")
		return
	}
	var req grantRewardCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid reward card request")
		return
	}
	card, err := h.cards.Grant(c.Request.Context(), &service.ModelTokenCard{
		UserID: req.UserID, Title: req.Title, DisplayLabel: req.DisplayLabel, Theme: req.Theme, ModelPatterns: req.ModelPatterns, Platforms: req.Platforms,
		Priority: req.Priority, ExpiresAt: req.ExpiresAt, CreatedBy: &subject.UserID,
	}, req.TotalTokens, req.RequireClaim, req.NotifyInApp, req.EmailPolicy)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"card": card})
}

func (h *RewardCardHandler) Revoke(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	if response.ErrorFrom(c, h.cards.RevokeCard(c.Request.Context(), id)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *RewardCardHandler) PickerUsers(c *gin.Context) {
	page, size := response.ParsePagination(c)
	if page-1 > math.MaxInt/size {
		response.BadRequest(c, "Invalid page")
		return
	}
	items, total, err := h.cards.ListPickerUsers(
		c.Request.Context(),
		c.Query("search"),
		c.Query("sort"),
		c.Query("order"),
		size,
		(page-1)*size,
	)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"items": items, "total": total})
}

func (h *RewardCardHandler) PickerModels(c *gin.Context) {
	limit := 200
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := h.cards.ListPickerModels(c.Request.Context(), c.Query("search"), limit)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"items": items})
}
