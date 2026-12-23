package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

// Auth and billing share the same SQL-backed key repository. Keep card
// support optional for other repository implementations and simple mode.
type modelTokenCardProvider interface {
	ModelTokenCards() ModelTokenCardRepository
}

func modelTokenCards(keys APIKeyRepository) ModelTokenCardRepository {
	if provider, ok := keys.(modelTokenCardProvider); ok {
		return provider.ModelTokenCards()
	}
	return nil
}

type cardAdmissionKey struct{}
type cardAdmission struct {
	userID    int64
	repo      ModelTokenCardRepository
	potential func() bool
	required  atomic.Bool
}

// WithModelTokenCardAdmission is only installed for HTTP generation handlers
// that perform a second, model-specific preflight before every forward.
func (s *APIKeyService) WithModelTokenCardAdmission(ctx context.Context, userID int64) context.Context {
	repo := modelTokenCards(s.apiKeyRepo)
	if repo == nil {
		return ctx
	}
	a := &cardAdmission{userID: userID, repo: repo}
	a.potential = sync.OnceValue(func() bool {
		ok, err := repo.HasPotentialActiveCardForUser(ctx, userID)
		if err != nil {
			logger.LegacyPrintf("service.reward", "card eligibility user=%d: %v", userID, err)
		}
		return ok && err == nil
	})
	return context.WithValue(ctx, cardAdmissionKey{}, a)
}

func cardAdmissionFor(ctx context.Context, userID int64) *cardAdmission {
	a, _ := ctx.Value(cardAdmissionKey{}).(*cardAdmission)
	if a == nil || a.userID != userID {
		return nil
	}
	return a
}

func HasPotentialModelTokenCard(ctx context.Context, userID int64) bool {
	a := cardAdmissionFor(ctx, userID)
	return a != nil && a.potential()
}

// Only payment failures qualify. Never relax an invalid subscription, key,
// platform quota, RPM limit, or an infrastructure failure.
func DeferPaymentToModelTokenCard(ctx context.Context, userID int64, err error) bool {
	if !errors.Is(err, ErrInsufficientBalance) && !errors.Is(err, ErrDailyLimitExceeded) &&
		!errors.Is(err, ErrWeeklyLimitExceeded) && !errors.Is(err, ErrMonthlyLimitExceeded) {
		return false
	}
	a := cardAdmissionFor(ctx, userID)
	if a == nil || !a.potential() {
		return false
	}
	a.required.Store(true)
	return true
}

type cardHoldKey struct{}
type ModelTokenCardHold struct {
	RequestID      string
	EstimatedModel string
	Platform       string
	Reservations   []ModelTokenCardReservation
	repo           ModelTokenCardRepository
	submitted      atomic.Bool
	released       sync.Once
}

func ModelTokenCardHoldFromContext(ctx context.Context) *ModelTokenCardHold {
	if ctx == nil {
		return nil
	}
	hold, _ := ctx.Value(cardHoldKey{}).(*ModelTokenCardHold)
	return hold
}

func (h *ModelTokenCardHold) WithContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, cardHoldKey{}, h)
}

// Transfer ownership before enqueueing, even if a saturated pool will run
// the task synchronously. Unsubmitted attempts never owe a charge.
func (h *ModelTokenCardHold) Submit() {
	if h != nil {
		h.submitted.Store(true)
	}
}
func (h *ModelTokenCardHold) HandlerDone() {
	if h != nil && !h.submitted.Load() {
		h.release()
	}
}
func (h *ModelTokenCardHold) release() {
	h.released.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, r := range h.Reservations {
			if err := h.repo.ReleaseReservation(ctx, r.ReservationID); err != nil {
				logger.LegacyPrintf("service.reward", "release request=%s: %v", h.RequestID, err)
			}
		}
	})
}

// RewardCardMaxReserveUnits caps each in-flight reservation at 0.1M eToken
// (100,000 eToken = 1,000,000 units) so a single large-context request does
// not temporarily lock the entire remaining balance of a reward card.
const RewardCardMaxReserveUnits int64 = 100_000 * RewardUnitsPerToken

// ReserveModelTokenCard returns whether the ordinary balance hold is covered.
// The output bound must be explicit for card-only traffic. For funded requests
// without a cap use the inflight default and charge any overage normally.
func ReserveModelTokenCard(ctx context.Context, key *APIKey, model, platform string, req InflightEstimateRequest) (*ModelTokenCardHold, bool, error) {
	a := cardAdmissionFor(ctx, key.User.ID)
	if a == nil || !a.potential() {
		return nil, false, nil
	}
	required := a.required.Load()
	if strings.TrimSpace(model) == "" || req.BodyBytes <= 0 || (required && req.MaxTokens <= 0) {
		if required {
			return nil, false, ErrInsufficientBalance
		}
		return nil, false, nil
	}
	output := req.MaxTokens
	if output <= 0 {
		output = defaultInflightDefaultMaxTokens
	}
	// Cap per-request pre-reservation at 0.1M eToken; settlement draws any
	// additional actual usage from the card's remaining active balance.
	requestedUnits := ComputeTokenUnits(int64(req.BodyBytes), int64(output), 0, 0)
	units := requestedUnits
	if units > RewardCardMaxReserveUnits {
		units = RewardCardMaxReserveUnits
	}
	id := resolveUsageBillingRequestID(ctx, "")
	if len(id) > 128 {
		id = "reward:" + HashUsageRequestPayload([]byte(id))
	}
	result, err := a.repo.ReserveUnits(ctx, ModelTokenCardReserveParams{
		UserID: key.User.ID, APIKeyID: key.ID, RequestID: id, EstimatedModel: model, Platform: platform,
		Units: units, CoveredCost: req.CoveredCost, CoveredCostKnown: req.CoveredCostKnown, ExpiresAt: time.Now().Add(2 * time.Hour),
	})
	if err != nil {
		return nil, false, ErrBillingServiceUnavailable.WithCause(err)
	}
	if result == nil || len(result.Reservations) == 0 {
		if required {
			return nil, false, ErrInsufficientBalance
		}
		return nil, false, nil
	}
	hold := &ModelTokenCardHold{RequestID: id, EstimatedModel: model, Platform: platform, Reservations: result.Reservations, repo: a.repo}
	full := result.ReservedUnits >= requestedUnits && result.CostFullyReserved && req.MaxTokens > 0
	if required && !full {
		hold.release()
		return nil, false, ErrInsufficientBalance
	}
	return hold, full, nil
}
