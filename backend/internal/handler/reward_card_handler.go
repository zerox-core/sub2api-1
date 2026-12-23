package handler

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type RewardCardHandler struct{ cards *service.RewardCardService }

func NewRewardCardHandler(cards *service.RewardCardService) *RewardCardHandler {
	return &RewardCardHandler{cards: cards}
}

// userRewardCardResponse omits internal monetary cap/cost fields so end users
// only see eToken quotas and balances.
type userRewardCardResponse struct {
	ID                  int64      `json:"id"`
	UserID              int64      `json:"user_id"`
	Title               string     `json:"title"`
	DisplayLabel        string     `json:"display_label,omitempty"`
	CardCode            string     `json:"card_code"`
	Theme               string     `json:"theme"`
	Source              string     `json:"source"`
	GrantOperationID    string     `json:"grant_operation_id,omitempty"`
	ModelPatterns       []string   `json:"model_patterns"`
	Platforms           []string   `json:"platforms"`
	TotalUnits          int64      `json:"total_units"`
	UsedUnits           int64      `json:"used_units"`
	ReservedUnits       int64      `json:"reserved_units"`
	Priority            int        `json:"priority"`
	Status              string     `json:"status"`
	WeightPolicyVersion int        `json:"weight_policy_version"`
	StartsAt            *time.Time `json:"starts_at"`
	ExpiresAt           *time.Time `json:"expires_at"`
	ClaimedAt           *time.Time `json:"claimed_at"`
	RevokedAt           *time.Time `json:"revoked_at"`
	CreatedBy           *int64     `json:"created_by,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type userRewardCardLedgerResponse struct {
	ID                    int64           `json:"id"`
	CardID                int64           `json:"card_id"`
	UserID                int64           `json:"user_id"`
	APIKeyID              int64           `json:"api_key_id"`
	RequestID             string          `json:"request_id"`
	ReservationID         string          `json:"reservation_id,omitempty"`
	UsageLogID            *int64          `json:"usage_log_id,omitempty"`
	RequestedModel        string          `json:"requested_model"`
	EffectiveBillingModel string          `json:"effective_billing_model"`
	UnitsDeducted         int64           `json:"units_deducted"`
	TokenBreakdown        json.RawMessage `json:"token_breakdown"`
	RemainingAfter        int64           `json:"remaining_after"`
	CreatedAt             time.Time       `json:"created_at"`
}

func toUserRewardCard(c *service.ModelTokenCard) *userRewardCardResponse {
	if c == nil {
		return nil
	}
	return &userRewardCardResponse{
		ID:                  c.ID,
		UserID:              c.UserID,
		Title:               c.Title,
		DisplayLabel:        c.DisplayLabel,
		CardCode:            c.CardCode,
		Theme:               c.Theme,
		Source:              c.Source,
		GrantOperationID:    c.GrantOperationID,
		ModelPatterns:       c.ModelPatterns,
		Platforms:           c.Platforms,
		TotalUnits:          c.TotalUnits,
		UsedUnits:           c.UsedUnits,
		ReservedUnits:       c.ReservedUnits,
		Priority:            c.Priority,
		Status:              c.Status,
		WeightPolicyVersion: c.WeightPolicyVersion,
		StartsAt:            c.StartsAt,
		ExpiresAt:           c.ExpiresAt,
		ClaimedAt:           c.ClaimedAt,
		RevokedAt:           c.RevokedAt,
		CreatedBy:           c.CreatedBy,
		CreatedAt:           c.CreatedAt,
		UpdatedAt:           c.UpdatedAt,
	}
}

func toUserRewardCards(cards []*service.ModelTokenCard) []*userRewardCardResponse {
	out := make([]*userRewardCardResponse, 0, len(cards))
	for _, c := range cards {
		out = append(out, toUserRewardCard(c))
	}
	return out
}

func toUserRewardCardLedgers(items []*service.ModelTokenCardLedger) []*userRewardCardLedgerResponse {
	out := make([]*userRewardCardLedgerResponse, 0, len(items))
	for _, l := range items {
		if l == nil {
			continue
		}
		out = append(out, &userRewardCardLedgerResponse{
			ID:                    l.ID,
			CardID:                l.CardID,
			UserID:                l.UserID,
			APIKeyID:              l.APIKeyID,
			RequestID:             l.RequestID,
			ReservationID:         l.ReservationID,
			UsageLogID:            l.UsageLogID,
			RequestedModel:        l.RequestedModel,
			EffectiveBillingModel: l.EffectiveBillingModel,
			UnitsDeducted:         l.UnitsDeducted,
			TokenBreakdown:        l.TokenBreakdown,
			RemainingAfter:        l.RemainingAfter,
			CreatedAt:             l.CreatedAt,
		})
	}
	return out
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
	response.Success(c, gin.H{"cards": toUserRewardCards(cards)})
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
	response.Success(c, gin.H{"card": toUserRewardCard(card)})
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
	response.Success(c, gin.H{"card": toUserRewardCard(card)})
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
	response.Success(c, gin.H{"ledgers": toUserRewardCardLedgers(items), "total": total})
}
