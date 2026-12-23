package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/shopspring/decimal"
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

// AdminRewardCardFilter filters admin reward card listings and summaries.
type AdminRewardCardFilter struct {
	UserID          int64
	Status          string
	SKUCode         string
	Search          string
	ExcludeSeedBots bool
	Limit           int
	Offset          int
}

// AdminRewardCardItem extends ModelTokenCard with owner & SKU metadata for admin analytics.
type AdminRewardCardItem struct {
	ModelTokenCard
	SKUCode     string `json:"sku_code,omitempty"`
	Username    string `json:"username,omitempty"`
	UserEmail   string `json:"user_email,omitempty"`
	UserNotes   string `json:"user_notes,omitempty"`
	IsSeedBot   bool   `json:"is_seed_bot"`
	LedgerCount int64  `json:"ledger_count"`
}

// AdminRewardCardSKUSummary aggregates cards by SKU / model label.
type AdminRewardCardSKUSummary struct {
	SKUCode              string           `json:"sku_code"`
	DisplayLabel         string           `json:"display_label"`
	TotalCards           int64            `json:"total_cards"`
	SealedCards          int64            `json:"sealed_cards"`
	ListedCards          int64            `json:"listed_cards"`
	ActiveCards          int64            `json:"active_cards"`
	PendingCards         int64            `json:"pending_claim_cards"`
	ExhaustedCards       int64            `json:"exhausted_cards"`
	TotalUnits           int64            `json:"total_units"`
	UsedUnits            int64            `json:"used_units"`
	RemainingUnits       int64            `json:"remaining_units"`
	MaxCoveredCost       *decimal.Decimal `json:"max_covered_cost,omitempty"`
	UsedCoveredCost      decimal.Decimal  `json:"used_covered_cost"`
	RemainingCoveredCost decimal.Decimal  `json:"remaining_covered_cost"`
}

// AdminRewardCardUserSummary aggregates distributed cards per user.
type AdminRewardCardUserSummary struct {
	UserID         int64      `json:"user_id"`
	Username       string     `json:"username"`
	UserEmail      string     `json:"user_email"`
	UserNotes      string     `json:"user_notes"`
	IsSeedBot      bool       `json:"is_seed_bot"`
	TotalCards     int64      `json:"total_cards"`
	SealedCards    int64      `json:"sealed_cards"`
	ListedCards    int64      `json:"listed_cards"`
	ActiveCards    int64      `json:"active_cards"`
	PendingCards   int64      `json:"pending_claim_cards"`
	ExhaustedCards int64      `json:"exhausted_cards"`
	TotalUnits     int64      `json:"total_units"`
	UsedUnits      int64      `json:"used_units"`
	RemainingUnits int64      `json:"remaining_units"`
	LastGrantedAt  *time.Time `json:"last_granted_at,omitempty"`
}

// AdminRewardCardSummary provides top-level KPIs and grouped breakdowns for the admin panel.
type AdminRewardCardSummary struct {
	TotalCards          int64                        `json:"total_cards"`
	SealedCards         int64                        `json:"sealed_cards"`
	ListedCards         int64                        `json:"listed_cards"`
	ActiveCards         int64                        `json:"active_cards"`
	PendingClaimCards   int64                        `json:"pending_claim_cards"`
	ExhaustedCards      int64                        `json:"exhausted_cards"`
	ExpiredCards        int64                        `json:"expired_cards"`
	RevokedCards        int64                        `json:"revoked_cards"`
	TotalUnits          int64                        `json:"total_units"`
	UsedUnits           int64                        `json:"used_units"`
	ReservedUnits       int64                        `json:"reserved_units"`
	RemainingUnits      int64                        `json:"remaining_units"`
	TotalMaxCoveredCost   decimal.Decimal              `json:"total_max_covered_cost"`
	UsedCoveredCost       decimal.Decimal              `json:"used_covered_cost"`
	CappedUsedCoveredCost decimal.Decimal              `json:"capped_used_covered_cost"`
	ReservedCoveredCost   decimal.Decimal              `json:"reserved_covered_cost"`
	UncappedCards         int64                        `json:"uncapped_cards"`
	TotalLedgerEntries    int64                        `json:"total_ledger_entries"`
	BySKU               []AdminRewardCardSKUSummary  `json:"by_sku"`
	ByUser              []AdminRewardCardUserSummary `json:"by_user"`
}

// AdminRewardCardEvent represents a lifecycle or circulation event for a card.
type AdminRewardCardEvent struct {
	Kind       string    `json:"kind"`
	Status     string    `json:"status,omitempty"`
	Summary    string    `json:"summary"`
	ActorID    int64     `json:"actor_id,omitempty"`
	ActorName  string    `json:"actor_name,omitempty"`
	PeerID     int64     `json:"peer_id,omitempty"`
	PeerName   string    `json:"peer_name,omitempty"`
	PriceCents int64     `json:"price_cents,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// AdminRewardCardLedgerDetail returns a card's metadata, real deduction ledger, and circulation timeline.
type AdminRewardCardLedgerDetail struct {
	Card         *AdminRewardCardItem    `json:"card"`
	Ledgers      []*ModelTokenCardLedger `json:"ledgers"`
	TotalLedgers int64                   `json:"total_ledgers"`
	Events       []AdminRewardCardEvent  `json:"events"`
}

// RewardCardRepository extends the billing repository with operations used by the panel.
type RewardCardRepository interface {
	ModelTokenCardRepository
	GrantWithNotifications(ctx context.Context, card *ModelTokenCard, notifyInApp bool, emailPolicy string) (*ModelTokenCard, error)
	CountCardLedgers(ctx context.Context, cardID, userID int64) (int64, error)
	ListPickerUsers(ctx context.Context, search, sortBy, order string, limit, offset int) ([]RewardCardPickerUser, int64, error)
	ListPickerModels(ctx context.Context, search string, limit int) ([]RewardCardPickerModel, error)
	ActivateCard(ctx context.Context, cardID, userID int64) (*ModelTokenCard, error)
	ListAdminDetailed(ctx context.Context, filter AdminRewardCardFilter) ([]AdminRewardCardItem, int64, error)
	GetAdminSummary(ctx context.Context, filter AdminRewardCardFilter) (*AdminRewardCardSummary, error)
	GetAdminCardLedgerDetail(ctx context.Context, cardID int64, limit, offset int) (*AdminRewardCardLedgerDetail, error)
}

type RewardCardService struct {
	*ModelTokenCardService
	rewards RewardCardRepository
}

func NewRewardCardService(repo RewardCardRepository) *RewardCardService {
	return &RewardCardService{ModelTokenCardService: NewModelTokenCardService(repo), rewards: repo}
}

func (s *RewardCardService) Grant(ctx context.Context, card *ModelTokenCard, tokens int64, requireClaim, notifyInApp bool, policy string) (*ModelTokenCard, error) {
	status := ModelTokenCardStatusActive
	if requireClaim {
		status = ModelTokenCardStatusPendingClaim
	}
	return s.GrantWithStatus(ctx, card, tokens, status, notifyInApp, policy)
}

func (s *RewardCardService) GrantWithStatus(ctx context.Context, card *ModelTokenCard, tokens int64, initialStatus string, notifyInApp bool, policy string) (*ModelTokenCard, error) {
	if card == nil || tokens <= 0 || tokens > math.MaxInt64/RewardUnitsPerToken || card.Priority < math.MinInt32 || card.Priority > math.MaxInt32 || strings.TrimSpace(card.Title) == "" {
		return nil, ErrModelTokenCardInvalid
	}
	switch policy {
	case RewardEmailLogin, RewardEmailNotify, RewardEmailBoth, RewardEmailNone:
	default:
		return nil, ErrModelTokenCardInvalid
	}
	switch initialStatus {
	case ModelTokenCardStatusPendingClaim, ModelTokenCardStatusSealed, ModelTokenCardStatusActive:
	default:
		return nil, ErrModelTokenCardInvalidStatus
	}
	input := *card
	input.TotalUnits = tokens * RewardUnitsPerToken
	input.Status = initialStatus
	prepared, err := prepareModelTokenCard(&input, time.Now())
	if err != nil {
		return nil, err
	}
	return s.rewards.GrantWithNotifications(ctx, prepared, notifyInApp, policy)
}

func (s *RewardCardService) ActivateCard(ctx context.Context, cardID, userID int64) (*ModelTokenCard, error) {
	if cardID <= 0 || userID <= 0 {
		return nil, ErrModelTokenCardInvalid
	}
	return s.rewards.ActivateCard(ctx, cardID, userID)
}

func validateAdminRewardCardFilter(filter *AdminRewardCardFilter) error {
	if filter.UserID < 0 || filter.Offset < 0 {
		return ErrModelTokenCardInvalid
	}
	filter.Status = strings.TrimSpace(filter.Status)
	switch filter.Status {
	case "", ModelTokenCardStatusPendingClaim, ModelTokenCardStatusSealed, ModelTokenCardStatusListed, ModelTokenCardStatusActive, ModelTokenCardStatusExhausted, ModelTokenCardStatusExpired, ModelTokenCardStatusRevoked:
	default:
		return ErrModelTokenCardInvalidStatus
	}
	filter.SKUCode = strings.TrimSpace(filter.SKUCode)
	filter.Search = strings.TrimSpace(filter.Search)
	return nil
}

func (s *RewardCardService) ListAdminDetailed(ctx context.Context, filter AdminRewardCardFilter) ([]AdminRewardCardItem, int64, error) {
	if err := validateAdminRewardCardFilter(&filter); err != nil {
		return nil, 0, err
	}
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	return s.rewards.ListAdminDetailed(ctx, filter)
}

func (s *RewardCardService) GetAdminSummary(ctx context.Context, filter AdminRewardCardFilter) (*AdminRewardCardSummary, error) {
	if err := validateAdminRewardCardFilter(&filter); err != nil {
		return nil, err
	}
	return s.rewards.GetAdminSummary(ctx, filter)
}

func (s *RewardCardService) GetAdminCardLedgerDetail(ctx context.Context, cardID int64, limit, offset int) (*AdminRewardCardLedgerDetail, error) {
	if cardID <= 0 || offset < 0 {
		return nil, ErrModelTokenCardInvalid
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	return s.rewards.GetAdminCardLedgerDetail(ctx, cardID, limit, offset)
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
