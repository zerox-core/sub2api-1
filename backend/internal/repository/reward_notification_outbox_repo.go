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

func (r *modelTokenCardRepository) ListPickerUsers(ctx context.Context, search, sortBy, order string, limit, offset int) ([]service.RewardCardPickerUser, int64, error) {
	pattern := ""
	if search != "" {
		pattern = "%" + search + "%"
	}
	var total int64
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users u
 WHERE u.deleted_at IS NULL
 AND ($1 = '' OR CAST(u.id AS TEXT) ILIKE $1 OR COALESCE(u.email,'') ILIKE $1 OR COALESCE(u.username,'') ILIKE $1 OR COALESCE(u.notes,'') ILIKE $1)`,
		pattern).Scan(&total)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []service.RewardCardPickerUser{}, 0, nil
	}

	dir := "DESC"
	if order == "asc" {
		dir = "ASC"
	}
	orderClause := "COALESCE(agg.recent_cost, 0) " + dir + ", COALESCE(agg.recent_tokens, 0) " + dir + ", u.id ASC"
	switch sortBy {
	case "total_cost":
		orderClause = "COALESCE(agg.total_cost, 0) " + dir + ", COALESCE(agg.total_tokens, 0) " + dir + ", u.id ASC"
	case "id":
		orderClause = "u.id " + dir
	}

	query := `WITH usage_agg AS (
	SELECT
		user_id,
		COALESCE(SUM(CASE WHEN created_at >= NOW() - INTERVAL '7 days' THEN COALESCE(gross_actual_cost, actual_cost, 0) ELSE 0 END), 0)::double precision AS recent_cost,
		COALESCE(SUM(CASE WHEN created_at >= NOW() - INTERVAL '7 days' THEN COALESCE(input_tokens, 0) + COALESCE(output_tokens, 0) + COALESCE(cache_creation_tokens, 0) + COALESCE(cache_read_tokens, 0) ELSE 0 END), 0)::bigint AS recent_tokens,
		COALESCE(SUM(COALESCE(gross_actual_cost, actual_cost, 0)), 0)::double precision AS total_cost,
		COALESCE(SUM(COALESCE(input_tokens, 0) + COALESCE(output_tokens, 0) + COALESCE(cache_creation_tokens, 0) + COALESCE(cache_read_tokens, 0)), 0)::bigint AS total_tokens,
		MAX(created_at) AS last_used_at
	FROM usage_logs
	GROUP BY user_id
)
SELECT
	u.id,
	COALESCE(u.username, ''),
	COALESCE(u.email, ''),
	COALESCE(u.notes, ''),
	COALESCE(u.status, ''),
	COALESCE(u.balance, 0)::double precision,
	COALESCE(agg.recent_cost, 0)::double precision,
	COALESCE(agg.recent_tokens, 0)::bigint,
	COALESCE(agg.total_cost, 0)::double precision,
	COALESCE(agg.total_tokens, 0)::bigint,
	agg.last_used_at
FROM users u
LEFT JOIN usage_agg agg ON agg.user_id = u.id
WHERE u.deleted_at IS NULL
  AND ($1 = '' OR CAST(u.id AS TEXT) ILIKE $1 OR COALESCE(u.email,'') ILIKE $1 OR COALESCE(u.username,'') ILIKE $1 OR COALESCE(u.notes,'') ILIKE $1)
ORDER BY ` + orderClause + `
LIMIT $2 OFFSET $3`

	rows, err := r.db.QueryContext(ctx, query, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.RewardCardPickerUser, 0, limit)
	for rows.Next() {
		var u service.RewardCardPickerUser
		var lastUsed sql.NullTime
		if err := rows.Scan(
			&u.ID, &u.Username, &u.Email, &u.Notes, &u.Status, &u.Balance,
			&u.RecentCost, &u.RecentTokens, &u.TotalCost, &u.TotalTokens, &lastUsed,
		); err != nil {
			return nil, 0, err
		}
		if lastUsed.Valid {
			t := lastUsed.Time
			u.LastUsedAt = &t
		}
		items = append(items, u)
	}
	return items, total, rows.Err()
}

func (r *modelTokenCardRepository) ListPickerModels(ctx context.Context, search string, limit int) ([]service.RewardCardPickerModel, error) {
	pattern := ""
	if search != "" {
		pattern = "%" + search + "%"
	}
	query := `SELECT
	m.model_name,
	COALESCE(SUM(CASE WHEN m.created_at >= NOW() - INTERVAL '30 days' THEN 1 ELSE 0 END), 0)::bigint AS recent_requests,
	COUNT(*)::bigint AS total_requests,
	COALESCE(SUM(CASE WHEN m.created_at >= NOW() - INTERVAL '30 days' THEN m.tokens ELSE 0 END), 0)::bigint AS recent_tokens,
	COALESCE(SUM(m.tokens), 0)::bigint AS total_tokens,
	MAX(m.created_at) AS last_used_at
FROM (
	SELECT
		COALESCE(NULLIF(effective_billing_model, ''), model) AS model_name,
		created_at,
		(COALESCE(input_tokens, 0) + COALESCE(output_tokens, 0) + COALESCE(cache_creation_tokens, 0) + COALESCE(cache_read_tokens, 0))::bigint AS tokens
	FROM usage_logs
	WHERE COALESCE(NULLIF(effective_billing_model, ''), model) <> ''
) m
WHERE ($1 = '' OR m.model_name ILIKE $1)
GROUP BY m.model_name
ORDER BY recent_tokens DESC, total_tokens DESC, m.model_name ASC
LIMIT $2`

	rows, err := r.db.QueryContext(ctx, query, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.RewardCardPickerModel, 0)
	for rows.Next() {
		var m service.RewardCardPickerModel
		var lastUsed sql.NullTime
		if err := rows.Scan(
			&m.Model, &m.RecentRequests, &m.TotalRequests,
			&m.RecentTokens, &m.TotalTokens, &lastUsed,
		); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			t := lastUsed.Time
			m.LastUsedAt = &t
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (r *modelTokenCardRepository) GrantWithNotifications(ctx context.Context, input *service.ModelTokenCard, notifyInApp bool, policy string) (*service.ModelTokenCard, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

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
			mode, content = "popup", "您收到一张奖励卡，领取后将进入卡包（未启用，可交易或手动启用）。"
		} else if card.Status == service.ModelTokenCardStatusSealed {
			mode, content = "silent", "您收到一张奖励卡（未启用），可在卡包中手动启用或交易。"
		}
		maxCoveredCost := ""
		if card.MaxCoveredCost != nil {
			maxCoveredCost = card.MaxCoveredCost.String()
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO user_notifications
 (user_id,event_type,title,content,notify_mode,metadata,expires_at)
 VALUES ($1,$2::text,$3,$4,$5,jsonb_build_object('type',$2::text,'card_id',$6::bigint,'theme',$7::text,'action','claim','max_covered_cost',NULLIF($8,'')::numeric,'used_covered_cost',$9::numeric),$10)`,
			card.UserID, service.NotificationEmailEventRewardCardGranted, card.Title, content, mode, card.ID, card.Theme, maxCoveredCost, card.UsedCoveredCost.String(), card.ExpiresAt)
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
