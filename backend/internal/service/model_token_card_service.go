package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

type ModelTokenCardService struct {
	repo ModelTokenCardRepository
}

func NewModelTokenCardService(repo ModelTokenCardRepository) *ModelTokenCardService {
	return &ModelTokenCardService{repo: repo}
}

// New grants cannot supply prior consumption or claim/revocation timestamps.
func prepareModelTokenCard(input *ModelTokenCard, now time.Time) (*ModelTokenCard, error) {
	if input == nil || input.UserID <= 0 || input.TotalUnits <= 0 || len(input.ModelPatterns) == 0 ||
		input.UsedUnits != 0 || input.ReservedUnits != 0 || !input.UsedCoveredCost.IsZero() || !input.ReservedCoveredCost.IsZero() || input.ClaimedAt != nil || input.RevokedAt != nil {
		return nil, ErrModelTokenCardInvalid
	}
	if !ValidateMaxCoveredCost(input.MaxCoveredCost) {
		return nil, ErrModelTokenCardInvalid
	}
	c := *input
	c.Title = strings.TrimSpace(c.Title)
	c.DisplayLabel = strings.TrimSpace(c.DisplayLabel)
	c.CardCode = strings.TrimSpace(c.CardCode)
	c.Theme = strings.TrimSpace(c.Theme)
	c.Source = strings.TrimSpace(c.Source)
	c.GrantOperationID = strings.TrimSpace(c.GrantOperationID)
	if c.CardCode == "" {
		c.CardCode = GenerateRewardCardCode(now)
	}
	if c.Theme == "" {
		c.Theme = "obsidian-gold"
	}
	if c.Source == "" {
		c.Source = "admin_grant"
	}
	if c.WeightPolicyVersion == 0 {
		c.WeightPolicyVersion = 1
	}
	if c.Status == "" {
		c.Status = ModelTokenCardStatusActive
	}
	if c.Status != ModelTokenCardStatusActive && c.Status != ModelTokenCardStatusPendingClaim && c.Status != ModelTokenCardStatusSealed {
		return nil, ErrModelTokenCardInvalidStatus
	}
	if utf8.RuneCountInString(c.Title) > 160 || utf8.RuneCountInString(c.DisplayLabel) > 80 ||
		utf8.RuneCountInString(c.CardCode) > 32 || utf8.RuneCountInString(c.Theme) > 32 ||
		utf8.RuneCountInString(c.Source) > 32 || utf8.RuneCountInString(c.GrantOperationID) > 128 ||
		c.WeightPolicyVersion != 1 || !isJSONTimeInRange(c.StartsAt) || !isJSONTimeInRange(c.ExpiresAt) ||
		(c.ExpiresAt != nil && (!c.ExpiresAt.After(now) || (c.StartsAt != nil && !c.StartsAt.Before(*c.ExpiresAt)))) {
		return nil, ErrModelTokenCardInvalid
	}
	c.ModelPatterns = make([]string, len(input.ModelPatterns))
	for i, p := range input.ModelPatterns {
		p = strings.TrimSpace(p)
		if _, ok := modelTokenCardPattern(p); !ok {
			return nil, ErrModelTokenCardInvalid
		}
		c.ModelPatterns[i] = p
	}
	c.Platforms = make([]string, len(input.Platforms))
	for i, platform := range input.Platforms {
		platform = strings.TrimSpace(platform)
		if platform == "" {
			return nil, ErrModelTokenCardInvalid
		}
		c.Platforms[i] = platform
	}
	return &c, nil
}

func (s *ModelTokenCardService) CreateCard(ctx context.Context, card *ModelTokenCard) (*ModelTokenCard, error) {
	c, err := prepareModelTokenCard(card, time.Now())
	if err != nil {
		return nil, err
	}
	return s.repo.CreateCard(ctx, c)
}

func (s *ModelTokenCardService) BatchCreateCards(ctx context.Context, cards []*ModelTokenCard) ([]*ModelTokenCard, error) {
	if len(cards) == 0 {
		return nil, ErrModelTokenCardInvalid
	}
	now := time.Now()
	prepared := make([]*ModelTokenCard, len(cards))
	for i, card := range cards {
		c, err := prepareModelTokenCard(card, now)
		if err != nil {
			return nil, err
		}
		prepared[i] = c
	}
	return s.repo.BatchCreateCards(ctx, prepared)
}

func (s *ModelTokenCardService) GetByID(ctx context.Context, cardID int64) (*ModelTokenCard, error) {
	return s.repo.GetByID(ctx, cardID)
}

func (s *ModelTokenCardService) ListByUser(ctx context.Context, userID int64) ([]*ModelTokenCard, error) {
	if userID <= 0 {
		return nil, ErrModelTokenCardInvalid
	}
	return s.repo.ListByUser(ctx, userID)
}

func (s *ModelTokenCardService) ListAdmin(ctx context.Context, userID int64, status string, limit, offset int) ([]*ModelTokenCard, int64, error) {
	switch status {
	case "", ModelTokenCardStatusPendingClaim, ModelTokenCardStatusSealed, ModelTokenCardStatusListed, ModelTokenCardStatusActive, ModelTokenCardStatusExhausted, ModelTokenCardStatusExpired, ModelTokenCardStatusRevoked:
	default:
		return nil, 0, ErrModelTokenCardInvalidStatus
	}
	if userID < 0 || limit <= 0 || offset < 0 {
		return nil, 0, ErrModelTokenCardInvalid
	}
	return s.repo.ListAdmin(ctx, userID, status, limit, offset)
}

func (s *ModelTokenCardService) ClaimCard(ctx context.Context, cardID, userID int64) (*ModelTokenCard, error) {
	if cardID <= 0 || userID <= 0 {
		return nil, ErrModelTokenCardInvalid
	}
	// The repository checks owner, state and expiry in the same write.
	return s.repo.ClaimCard(ctx, cardID, userID)
}

func (s *ModelTokenCardService) RevokeCard(ctx context.Context, cardID int64) error {
	if cardID <= 0 {
		return ErrModelTokenCardInvalid
	}
	return s.repo.RevokeCard(ctx, cardID)
}

func (s *ModelTokenCardService) HasPotentialActiveCardForUser(ctx context.Context, userID int64) (bool, error) {
	return s.repo.HasPotentialActiveCardForUser(ctx, userID)
}

func (s *ModelTokenCardService) ListActiveMatchingCards(ctx context.Context, userID int64, model, platform string) ([]*ModelTokenCard, error) {
	return s.repo.ListActiveMatchingCards(ctx, userID, model, platform)
}

func (s *ModelTokenCardService) ReserveUnits(ctx context.Context, params ModelTokenCardReserveParams) (*ModelTokenCardReservationResult, error) {
	return s.repo.ReserveUnits(ctx, params)
}

func (s *ModelTokenCardService) ReleaseReservation(ctx context.Context, reservationID string) error {
	return s.repo.ReleaseReservation(ctx, reservationID)
}

func (s *ModelTokenCardService) ExpireStaleReservations(ctx context.Context, now time.Time) (int64, error) {
	return s.repo.ExpireStaleReservations(ctx, now)
}

func (s *ModelTokenCardService) ListCardLedgers(ctx context.Context, cardID, userID int64, limit, offset int) ([]*ModelTokenCardLedger, error) {
	if cardID <= 0 || userID <= 0 || limit <= 0 || offset < 0 {
		return nil, ErrModelTokenCardInvalid
	}
	return s.repo.ListCardLedgers(ctx, cardID, userID, limit, offset)
}
