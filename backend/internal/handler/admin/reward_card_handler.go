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
	"github.com/shopspring/decimal"
)

type RewardCardHandler struct{ cards *service.RewardCardService }

func NewRewardCardHandler(cards *service.RewardCardService) *RewardCardHandler {
	return &RewardCardHandler{cards: cards}
}

func parseAdminRewardCardFilter(c *gin.Context) (service.AdminRewardCardFilter, bool) {
	var filter service.AdminRewardCardFilter
	if raw := strings.TrimSpace(c.Query("user_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "Invalid user ID")
			return filter, false
		}
		filter.UserID = id
	}
	filter.Status = strings.TrimSpace(c.Query("status"))
	filter.SKUCode = strings.TrimSpace(c.Query("sku_code"))
	filter.Search = strings.TrimSpace(c.Query("search"))
	ex := strings.ToLower(strings.TrimSpace(c.Query("exclude_seed_bots")))
	filter.ExcludeSeedBots = ex == "1" || ex == "true" || ex == "yes"
	return filter, true
}

func (h *RewardCardHandler) List(c *gin.Context) {
	filter, ok := parseAdminRewardCardFilter(c)
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	if page-1 > math.MaxInt/size {
		response.BadRequest(c, "Invalid page")
		return
	}
	filter.Limit = size
	filter.Offset = (page - 1) * size
	items, total, err := h.cards.ListAdminDetailed(c.Request.Context(), filter)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"items": items, "total": total})
}

func (h *RewardCardHandler) Summary(c *gin.Context) {
	filter, ok := parseAdminRewardCardFilter(c)
	if !ok {
		return
	}
	summary, err := h.cards.GetAdminSummary(c.Request.Context(), filter)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, summary)
}

func (h *RewardCardHandler) Ledger(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			response.BadRequest(c, "Invalid limit")
			return
		}
		limit = n
	}
	offset := 0
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			response.BadRequest(c, "Invalid offset")
			return
		}
		offset = n
	}
	detail, err := h.cards.GetAdminCardLedgerDetail(c.Request.Context(), id, limit, offset)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, detail)
}

type grantRewardCardRequest struct {
	UserID         int64            `json:"user_id" binding:"gt=0"`
	Title          string           `json:"title" binding:"required"`
	DisplayLabel   string           `json:"display_label"`
	Theme          string           `json:"theme"`
	ModelPatterns  []string         `json:"model_patterns"`
	Platforms      []string         `json:"platforms"`
	TotalTokens    int64            `json:"total_tokens"`
	MaxCoveredCost *decimal.Decimal `json:"max_covered_cost"`
	Priority       int              `json:"priority"`
	RequireClaim   bool             `json:"require_claim"`
	InitialStatus  string           `json:"initial_status"`
	ExpiresAt      *time.Time       `json:"expires_at"`
	NotifyInApp    bool             `json:"notify_in_app"`
	EmailPolicy    string           `json:"email_policy"`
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
	if !service.ValidateMaxCoveredCost(req.MaxCoveredCost) {
		response.BadRequest(c, "Invalid max_covered_cost")
		return
	}
	inputCard := &service.ModelTokenCard{
		UserID: req.UserID, Title: req.Title, DisplayLabel: req.DisplayLabel, Theme: req.Theme, ModelPatterns: req.ModelPatterns, Platforms: req.Platforms,
		Priority: req.Priority, ExpiresAt: req.ExpiresAt, CreatedBy: &subject.UserID, MaxCoveredCost: req.MaxCoveredCost,
	}
	var (
		card *service.ModelTokenCard
		err  error
	)
	if st := strings.TrimSpace(req.InitialStatus); st != "" {
		card, err = h.cards.GrantWithStatus(c.Request.Context(), inputCard, req.TotalTokens, st, req.NotifyInApp, req.EmailPolicy)
	} else {
		card, err = h.cards.Grant(c.Request.Context(), inputCard, req.TotalTokens, req.RequireClaim, req.NotifyInApp, req.EmailPolicy)
	}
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
