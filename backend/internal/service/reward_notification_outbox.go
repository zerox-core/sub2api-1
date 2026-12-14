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

// RewardCardRepository extends the billing repository with operations used by the panel.
type RewardCardRepository interface {
	ModelTokenCardRepository
	GrantWithNotifications(ctx context.Context, card *ModelTokenCard, notifyInApp bool, emailPolicy string) (*ModelTokenCard, error)
	CountCardLedgers(ctx context.Context, cardID, userID int64) (int64, error)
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
