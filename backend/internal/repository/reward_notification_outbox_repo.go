package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func NewRewardCardRepository(db *sql.DB) service.RewardCardRepository {
	return &modelTokenCardRepository{db: db}
}

func (r *modelTokenCardRepository) CountCardLedgers(ctx context.Context, cardID, userID int64) (int64, error) {
	var total int64
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_model_token_card_ledgers WHERE card_id=$1 AND user_id=$2`, cardID, userID).Scan(&total)
	return total, err
}

func (r *modelTokenCardRepository) GrantWithNotifications(ctx context.Context, input *service.ModelTokenCard, notifyInApp bool, policy string) (*service.ModelTokenCard, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// The cards table has no user FK. Keep the owner and personal email snapshot
	// stable until the card and both notification records have committed.
	var user service.User
	var emails string
	err = tx.QueryRowContext(ctx, `SELECT email,balance_notify_extra_emails FROM users
 WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, input.UserID).Scan(&user.Email, &emails)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	card, err := insertModelTokenCard(ctx, tx, input)
	if err != nil {
		return nil, err
	}
	if notifyInApp {
		mode, content := "silent", "奖励卡已生效，可在奖励卡页面查看使用详情。"
		if card.Status == service.ModelTokenCardStatusPendingClaim {
			mode, content = "popup", "您收到一张奖励卡，领取后即可使用。"
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO user_notifications
 (user_id,event_type,title,content,notify_mode,metadata,expires_at)
 VALUES ($1,$2::text,$3,$4,$5,jsonb_build_object('type',$2::text,'card_id',$6::bigint,'theme',$7::text,'action','claim'),$8)`,
			card.UserID, service.NotificationEmailEventRewardCardGranted, card.Title, content, mode, card.ID, card.Theme, card.ExpiresAt)
		if err != nil {
			return nil, err
		}
	}
	if policy != service.RewardEmailNone {
		user.BalanceNotifyExtraEmails = service.ParseNotifyEmails(emails)
		recipients, err := json.Marshal(service.RewardCardRecipients(&user, policy))
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO reward_notification_outbox
 (card_id,user_id,event_type,recipient_policy,recipients) VALUES ($1,$2,$3,$4,$5::jsonb)
 ON CONFLICT (card_id,event_type) DO NOTHING`, card.ID, card.UserID, service.NotificationEmailEventRewardCardGranted, policy, string(recipients))
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return card, nil
}

type rewardNotificationOutbox struct{ db *sql.DB }

func NewRewardNotificationOutbox(db *sql.DB) service.RewardNotificationOutbox {
	return &rewardNotificationOutbox{db: db}
}

// The claim is a single autocommitted statement. SMTP never holds an open
// transaction. An expired lease can be reclaimed after a process crash.
func (r *rewardNotificationOutbox) Claim(ctx context.Context) (*service.RewardNotificationJob, error) {
	var job service.RewardNotificationJob
	var raw []byte
	err := r.db.QueryRowContext(ctx, `WITH candidate AS (
 SELECT id FROM reward_notification_outbox
 WHERE event_type=$1 AND status IN ('pending','processing') AND next_retry_at<=NOW()
 ORDER BY next_retry_at,id LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE reward_notification_outbox o SET status='processing',next_retry_at=NOW()+INTERVAL '5 minutes'
 FROM candidate WHERE o.id=candidate.id
 RETURNING o.id,o.card_id,o.user_id,o.recipient_policy,o.recipients,o.retry_count,o.next_retry_at`, service.NotificationEmailEventRewardCardGranted).
		Scan(&job.ID, &job.CardID, &job.UserID, &job.Policy, &raw, &job.RetryCount, &job.LeaseUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &job.Recipients); err != nil {
		return nil, err
	}
	return &job, nil
}

func (r *rewardNotificationOutbox) Finish(ctx context.Context, job *service.RewardNotificationJob, status, reason string, retryAfter time.Duration) error {
	result, err := r.db.ExecContext(ctx, `UPDATE reward_notification_outbox
 SET status=$1::text,last_error=NULLIF($2,''),
 retry_count=retry_count+CASE WHEN $1='pending' THEN 1 ELSE 0 END,
 next_retry_at=NOW()+$3::bigint*INTERVAL '1 second',
 sent_at=CASE WHEN $1='sent' THEN NOW() ELSE NULL END
 WHERE id=$4 AND status='processing' AND next_retry_at=$5`,
		status, reason, int64(retryAfter/time.Second), job.ID, job.LeaseUntil)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return fmt.Errorf("lost reward notification lease for job %d", job.ID)
	}
	return err
}
