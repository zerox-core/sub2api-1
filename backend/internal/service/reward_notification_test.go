package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRewardNotificationRecipients(t *testing.T) {
	user := &User{Email: " Alice@Example.com ", BalanceNotifyExtraEmails: []NotifyEmailEntry{
		{Email: "alice@example.com", Verified: true},
		{Email: " Bob@example.com ", Verified: true},
		{Email: "BOB@example.com", Verified: true},
		{Email: "disabled@example.com", Verified: true, Disabled: true},
		{Email: "unverified@example.com"},
		{Email: "id" + OIDCConnectSyntheticEmailDomain, Verified: true},
	}}
	require.Equal(t, []string{"Alice@Example.com"}, RewardCardRecipients(user, RewardEmailLogin))
	require.Equal(t, []string{"alice@example.com", "Bob@example.com"}, RewardCardRecipients(user, RewardEmailNotify))
	require.Equal(t, []string{"Alice@Example.com", "Bob@example.com"}, RewardCardRecipients(user, RewardEmailBoth))
	require.Empty(t, RewardCardRecipients(user, RewardEmailNone))
	require.Empty(t, RewardCardRecipients(user, "admin"))
	for _, domain := range []string{OIDCConnectSyntheticEmailDomain, WeChatConnectSyntheticEmailDomain, LinuxDoConnectSyntheticEmailDomain, DingTalkConnectSyntheticEmailDomain} {
		user.Email = "oauth" + strings.ToUpper(domain)
		require.Empty(t, RewardCardRecipients(user, RewardEmailLogin))
	}
}

func TestRewardNotificationTemplate(t *testing.T) {
	svc := NewNotificationEmailService(newNotificationEmailMemorySettingRepo(), nil)
	for locale, label := range map[string]string{"zh-CN": "退订奖励卡", "en": "Unsubscribe from reward card"} {
		preview, err := svc.PreviewTemplate(context.Background(), NotificationEmailPreviewInput{
			Event: NotificationEmailEventRewardCardGranted, Locale: locale, Variables: map[string]string{"card_title": "<bonus>"},
		})
		require.NoError(t, err)
		require.Contains(t, preview.HTML, label)
		require.NotContains(t, preview.HTML, "Cost cap")
		require.NotContains(t, preview.HTML, "Covered cost used")
		require.NotContains(t, preview.HTML, "最高抵扣上限")
		require.NotContains(t, preview.HTML, "已抵扣金额")
		require.Contains(t, preview.HTML, "&lt;bonus&gt;")
		require.Contains(t, preview.HTML, "/reward-cards")
		require.NotContains(t, preview.HTML, "{{")
	}
}

type rewardTestOutbox struct {
	job            *RewardNotificationJob
	status, reason string
	retry          time.Duration
}

func (r *rewardTestOutbox) Claim(context.Context) (*RewardNotificationJob, error) { return r.job, nil }
func (r *rewardTestOutbox) Finish(_ context.Context, _ *RewardNotificationJob, status, reason string, retry time.Duration) error {
	r.status, r.reason, r.retry = status, reason, retry
	return nil
}

type rewardTestUsers struct {
	UserRepository
	user *User
}

func (r rewardTestUsers) GetByID(context.Context, int64) (*User, error) { return r.user, nil }

type rewardTestCards struct {
	RewardCardRepository
	card *ModelTokenCard
}

func (r rewardTestCards) GetByID(context.Context, int64) (*ModelTokenCard, error) { return r.card, nil }

func TestRewardNotificationOutboxRetryAndReplay(t *testing.T) {
	ctx := context.Background()
	settings := newNotificationEmailMemorySettingRepo()
	smtp := startNotificationEmailTestSMTPServer(t)
	require.NoError(t, settings.SetMultiple(ctx, smtp.settings()))
	require.NoError(t, settings.Set(ctx, SettingKeyFrontendURL, "https://panel.example.com/"))
	require.NoError(t, settings.Set(ctx, SettingKeyAccountQuotaNotifyEmails, `[{"email":"admin@example.com","verified":true}]`))
	email := NewNotificationEmailService(settings, NewEmailService(settings, nil))
	user := &User{ID: 7, Email: "owner@example.com", BalanceNotifyExtraEmails: []NotifyEmailEntry{
		{Email: "bonus@example.com", Verified: true},
		{Email: "unsubscribe@example.com", Verified: true},
		{Email: "new@example.com", Verified: true},
	}}
	card := &ModelTokenCard{ID: 42, UserID: 7, Title: "Gift", Status: ModelTokenCardStatusPendingClaim, TotalUnits: 1230, ModelPatterns: []string{"gpt-*"}}
	outbox := &rewardTestOutbox{job: &RewardNotificationJob{ID: 19, CardID: 42, UserID: 7, Policy: RewardEmailBoth,
		Recipients: []string{"OWNER@example.com", "bonus@example.com", "unsubscribe@example.com", "removed@example.com"}}}
	worker := NewRewardNotificationWorker(outbox, NewRewardCardService(rewardTestCards{card: card}), rewardTestUsers{user: user}, email)
	token, err := email.createUnsubscribeToken(ctx, "Unsubscribe@example.com", NotificationEmailEventRewardCardGranted)
	require.NoError(t, err)
	_, err = email.Unsubscribe(ctx, token)
	require.NoError(t, err)
	// One address already succeeded before SMTP became unavailable.
	require.NoError(t, email.sendRewardCard(ctx, card, user, user.Email))
	require.Equal(t, int64(1), smtp.messageCount())
	smtp.close()
	worked, err := worker.processNext(ctx)
	require.NoError(t, err)
	require.True(t, worked)
	require.Equal(t, RewardNotificationPending, outbox.status)
	require.Equal(t, "SMTP delivery failed", outbox.reason)
	require.Equal(t, time.Minute, outbox.retry)

	recovered := startNotificationEmailTestSMTPServer(t)
	require.NoError(t, settings.SetMultiple(ctx, recovered.settings()))
	outbox.job.RetryCount++
	for range 2 {
		worked, err = worker.processNext(ctx)
		require.NoError(t, err)
		require.True(t, worked)
		require.Equal(t, RewardNotificationSent, outbox.status)
		require.Zero(t, outbox.retry)
		require.Equal(t, int64(1), recovered.messageCount())
	}
	require.Contains(t, recovered.lastMessage(), "bonus@example.com")
	body := recovered.lastMessageBody(t)
	require.Contains(t, body, "123 eToken")
	require.NotContains(t, body, "Cost cap")
	require.NotContains(t, body, "Covered cost used")
	require.Contains(t, body, "https://panel.example.com/reward-cards")
	require.Contains(t, body, "email-unsubscribe?token=")
	card.Status = ModelTokenCardStatusRevoked
	_, err = worker.processNext(ctx)
	require.NoError(t, err)
	require.Equal(t, RewardNotificationSkipped, outbox.status)
	require.Equal(t, int64(1), recovered.messageCount())
}
