package service

import (
	"context"
	"math"
	"strings"
	"time"
)

const (
	RewardEmailLogin  = "login_email"
	RewardEmailNotify = "notify_emails"
	RewardEmailBoth   = "both"
	RewardEmailNone   = "none"
)

// RewardCardRecipients uses only the recipient's own addresses. Balance alert
// thresholds and site-wide quota alert settings do not apply to card grants.
func RewardCardRecipients(user *User, policy string) []string {
	entries := make([]NotifyEmailEntry, 0, len(user.BalanceNotifyExtraEmails)+1)
	if policy == RewardEmailLogin || policy == RewardEmailBoth {
		entries = append(entries, NotifyEmailEntry{Email: user.Email, Verified: true})
	}
	if policy == RewardEmailNotify || policy == RewardEmailBoth {
		entries = append(entries, user.BalanceNotifyExtraEmails...)
	}
	recipients := make([]string, 0, len(entries))
	for _, email := range filterVerifiedEmails(entries) {
		if !isReservedEmail(email) {
			recipients = append(recipients, email)
		}
	}
	return recipients
}

// RewardCardPickerUser summarizes a user for admin reward card selection.
type RewardCardPickerUser struct {
	ID           int64      `json:"id"`
	Username     string     `json:"username"`
	Email        string     `json:"email"`
	Notes        string     `json:"notes"`
	Status       string     `json:"status"`
	Balance      float64    `json:"balance"`
	RecentCost   float64    `json:"recent_cost"`
	RecentTokens int64      `json:"recent_tokens"`
	TotalCost    float64    `json:"total_cost"`
	TotalTokens  int64      `json:"total_tokens"`
	LastUsedAt   *time.Time `json:"last_used_at,omitempty"`
}

// RewardCardPickerModel summarizes a model for admin reward card selection.
type RewardCardPickerModel struct {
	Model          string     `json:"model"`
	RecentRequests int64      `json:"recent_requests"`
	TotalRequests  int64      `json:"total_requests"`
	RecentTokens   int64      `json:"recent_tokens"`
	TotalTokens    int64      `json:"total_tokens"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
}

// RewardCardRepository extends the billing repository with operations used by the panel.
type RewardCardRepository interface {
	ModelTokenCardRepository
	GrantWithNotifications(ctx context.Context, card *ModelTokenCard, notifyInApp bool, emailPolicy string) (*ModelTokenCard, error)
	CountCardLedgers(ctx context.Context, cardID, userID int64) (int64, error)
	ListPickerUsers(ctx context.Context, search, sortBy, order string, limit, offset int) ([]RewardCardPickerUser, int64, error)
	ListPickerModels(ctx context.Context, search string, limit int) ([]RewardCardPickerModel, error)
}

type RewardCardService struct {
	*ModelTokenCardService
	rewards RewardCardRepository
}

func NewRewardCardService(repo RewardCardRepository) *RewardCardService {
	return &RewardCardService{ModelTokenCardService: NewModelTokenCardService(repo), rewards: repo}
}

func (s *RewardCardService) Grant(ctx context.Context, card *ModelTokenCard, tokens int64, requireClaim, notifyInApp bool, policy string) (*ModelTokenCard, error) {
	if card == nil || tokens <= 0 || tokens > math.MaxInt64/RewardUnitsPerToken || card.Priority < math.MinInt32 || card.Priority > math.MaxInt32 || strings.TrimSpace(card.Title) == "" {
		return nil, ErrModelTokenCardInvalid
	}
	switch policy {
	case RewardEmailLogin, RewardEmailNotify, RewardEmailBoth, RewardEmailNone:
	default:
		return nil, ErrModelTokenCardInvalid
	}
	input := *card
	input.TotalUnits = tokens * RewardUnitsPerToken
	input.Status = ModelTokenCardStatusActive
	if requireClaim {
		input.Status = ModelTokenCardStatusPendingClaim
	}
	prepared, err := prepareModelTokenCard(&input, time.Now())
	if err != nil {
		return nil, err
	}
	return s.rewards.GrantWithNotifications(ctx, prepared, notifyInApp, policy)
}

func (s *RewardCardService) Ledgers(ctx context.Context, cardID, userID int64, limit, offset int) ([]*ModelTokenCardLedger, int64, error) {
	if limit > 1000 {
		return nil, 0, ErrModelTokenCardInvalid
	}
	items, err := s.ListCardLedgers(ctx, cardID, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.rewards.CountCardLedgers(ctx, cardID, userID)
	return items, total, err
}

func (s *RewardCardService) ListPickerUsers(ctx context.Context, search, sortBy, order string, limit, offset int) ([]RewardCardPickerUser, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		return nil, 0, ErrModelTokenCardInvalid
	}
	switch strings.TrimSpace(sortBy) {
	case "", "recent_cost":
		sortBy = "recent_cost"
	case "total_cost", "id":
		sortBy = strings.TrimSpace(sortBy)
	default:
		return nil, 0, ErrModelTokenCardInvalid
	}
	switch strings.ToLower(strings.TrimSpace(order)) {
	case "":
		if sortBy == "id" {
			order = "asc"
		} else {
			order = "desc"
		}
	case "asc", "desc":
		order = strings.ToLower(strings.TrimSpace(order))
	default:
		return nil, 0, ErrModelTokenCardInvalid
	}
	return s.rewards.ListPickerUsers(ctx, strings.TrimSpace(search), sortBy, order, limit, offset)
}

func (s *RewardCardService) ListPickerModels(ctx context.Context, search string, limit int) ([]RewardCardPickerModel, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	return s.rewards.ListPickerModels(ctx, strings.TrimSpace(search), limit)
}

type RewardNotificationJob struct {
	ID, CardID, UserID int64
	Policy             string
	Recipients         []string
	RetryCount         int
	LeaseUntil         time.Time
}

const (
	RewardNotificationSent    = "sent"
	RewardNotificationSkipped = "skipped"
	RewardNotificationPending = "pending"
)

type RewardNotificationOutbox interface {
	Claim(ctx context.Context) (*RewardNotificationJob, error)
	Finish(ctx context.Context, job *RewardNotificationJob, status, reason string, retryAfter time.Duration) error
}
