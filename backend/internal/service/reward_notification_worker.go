package service

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

type RewardNotificationWorker struct {
	outbox RewardNotificationOutbox
	cards  *RewardCardService
	users  UserRepository
	email  *NotificationEmailService
}

func NewRewardNotificationWorker(outbox RewardNotificationOutbox, cards *RewardCardService, users UserRepository, email *NotificationEmailService) *RewardNotificationWorker {
	return &RewardNotificationWorker{outbox: outbox, cards: cards, users: users, email: email}
}

// Start returns a shutdown function that drains the current attempt before the
// application's database is closed.
func (w *RewardNotificationWorker) Start() func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			worked, err := w.processNext(ctx)
			if err != nil && ctx.Err() == nil {
				slog.Error("reward notification outbox failure", "error", err)
			}
			if worked && err == nil {
				timer.Reset(0)
			} else {
				timer.Reset(5 * time.Second)
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (w *RewardNotificationWorker) processNext(ctx context.Context) (bool, error) {
	job, err := w.outbox.Claim(ctx)
	if err != nil || job == nil {
		return false, err
	}
	// Bound the whole attempt below the database lease, even for legacy lists.
	attempt, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	status, err := w.deliver(attempt, job)
	var retry time.Duration
	var reason string
	if err != nil {
		status = RewardNotificationPending
		retry = time.Minute
		for i := 0; i < job.RetryCount && retry < time.Hour; i++ {
			retry *= 2
		}
		if retry > time.Hour {
			retry = time.Hour
		}
		// Avoid storing SMTP responses containing the recipient address.
		reason = "reward notification failed"
		if isNotificationEmailDeliveryError(err) {
			reason = "SMTP delivery failed"
		}
		slog.Warn("reward notification retry scheduled", "job_id", job.ID, "reason", reason, "retry_after", retry)
	}
	return true, w.outbox.Finish(ctx, job, status, reason, retry)
}

func (w *RewardNotificationWorker) deliver(ctx context.Context, job *RewardNotificationJob) (string, error) {
	if len(job.Recipients) == 0 {
		return RewardNotificationSkipped, nil
	}
	card, err := w.cards.GetByID(ctx, job.CardID)
	if errors.Is(err, ErrModelTokenCardNotFound) {
		return RewardNotificationSkipped, nil
	}
	if err != nil {
		return "", err
	}
	if card.UserID != job.UserID || (card.Status != ModelTokenCardStatusPendingClaim && card.Status != ModelTokenCardStatusActive && card.Status != ModelTokenCardStatusSealed && card.Status != ModelTokenCardStatusListed) {
		return RewardNotificationSkipped, nil
	}
	user, err := w.users.GetByID(ctx, job.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return RewardNotificationSkipped, nil
	}
	if err != nil {
		return "", err
	}

	// A retry may neither add newly configured addresses nor use ones since removed.
	snapshot := make(map[string]bool, len(job.Recipients))
	for _, address := range job.Recipients {
		snapshot[strings.ToLower(address)] = true
	}
	status := RewardNotificationSkipped
	var sendErr error
	for _, address := range RewardCardRecipients(user, job.Policy) {
		if !snapshot[strings.ToLower(address)] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		// Preserve the delivery marker if shutdown begins during SMTP DATA.
		sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), emailSendTimeout)
		err := w.email.sendRewardCard(sendCtx, card, user, address)
		cancel()
		if err != nil {
			sendErr = err
			continue
		}
		status = RewardNotificationSent
	}
	return status, sendErr
}

func (s *NotificationEmailService) sendRewardCard(ctx context.Context, card *ModelTokenCard, user *User, address string) error {
	base, _ := s.settingRepo.GetValue(ctx, SettingKeyFrontendURL)
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = s.baseURL(ctx)
	}
	expiry := "—"
	if card.ExpiresAt != nil {
		expiry = card.ExpiresAt.UTC().Format(time.RFC3339)
	}
	maxCoveredCost := "Unlimited"
	if card.MaxCoveredCost != nil {
		maxCoveredCost = "$" + card.MaxCoveredCost.StringFixed(2)
	}
	return s.Send(ctx, NotificationEmailSendInput{
		Event:          NotificationEmailEventRewardCardGranted,
		RecipientEmail: address, RecipientName: firstNonEmpty(user.Username, address), UserID: card.UserID,
		SourceType: "reward_card", SourceID: strconv.FormatInt(card.ID, 10),
		Variables: map[string]string{
			"card_title":        card.Title,
			"total_tokens":      strconv.FormatInt(card.TotalUnits/RewardUnitsPerToken, 10),
			"max_covered_cost":  maxCoveredCost,
			"used_covered_cost": "$" + card.UsedCoveredCost.StringFixed(2),
			"model_patterns":    strings.Join(card.ModelPatterns, ", "),
			"expiry_time":       expiry,
			"reward_cards_url":  base + "/reward-cards",
		},
	})
}
