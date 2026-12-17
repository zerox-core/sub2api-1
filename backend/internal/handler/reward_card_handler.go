package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type RewardCardHandler struct{ cards *service.RewardCardService }

func NewRewardCardHandler(cards *service.RewardCardService) *RewardCardHandler {
	return &RewardCardHandler{cards: cards}
}

func (h *RewardCardHandler) List(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	cards, err := h.cards.ListByUser(c.Request.Context(), subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"cards": cards})
}

func (h *RewardCardHandler) Claim(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid card ID")
		return
	}
	card, err := h.cards.ClaimCard(c.Request.Context(), id, subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"card": card})
}

func (h *RewardCardHandler) Activate(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid card ID")
		return
	}
	card, err := h.cards.ActivateCard(c.Request.Context(), id, subject.UserID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"card": card})
}

type splitRewardCardRequest struct {
	Parts int `json:"parts" binding:"required,min=2,max=10"`
}

func (h *RewardCardHandler) Split(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid card ID")
		return
	}
	var req splitRewardCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid split parts (must be between 2 and 10)")
		return
	}
	cards, err := h.cards.SplitCard(c.Request.Context(), id, subject.UserID, req.Parts)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"cards": cards})
}

func (h *RewardCardHandler) Ledgers(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid card ID")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil {
		response.BadRequest(c, "Invalid limit")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil {
		response.BadRequest(c, "Invalid offset")
		return
	}
	items, total, err := h.cards.Ledgers(c.Request.Context(), id, subject.UserID, limit, offset)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"ledgers": items, "total": total})
}
