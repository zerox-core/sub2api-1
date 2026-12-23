package handler_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func rewardRouter(t *testing.T) (*gin.Engine, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { defer func() { _ = db.Close() }(); require.NoError(t, mock.ExpectationsWereMet()) })
	cards := service.NewRewardCardService(repository.NewRewardCardRepository(db))
	notifications := service.NewUserNotificationService(repository.NewUserNotificationRepository(db))
	handlers := &handler.Handlers{
		RewardCard:       handler.NewRewardCardHandler(cards),
		UserNotification: handler.NewUserNotificationHandler(notifications),
		Admin:            &handler.AdminHandlers{RewardCard: admin.NewRewardCardHandler(cards)},
	}
	router := gin.New()
	v1 := router.Group("/api/v1")
	auth := func(id int64) func(*gin.Context) {
		return func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
			c.Next()
		}
	}
	next := func(c *gin.Context) { c.Next() }
	routes.RegisterUserRoutes(v1, handlers, auth(7), next, nil, nil)
	routes.RegisterAdminRoutes(v1, handlers, auth(99), next, next, nil, nil)
	return router, mock
}

func rewardRequest(t *testing.T, router *gin.Engine, method, path, body string, status int) gjson.Result {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, status, rec.Code, rec.Body.String())
	result := gjson.Parse(rec.Body.String())
	if status == http.StatusOK {
		require.Equal(t, "0", result.Get("code").Raw)
		require.Equal(t, "success", result.Get("message").String())
		require.True(t, result.Get("data").IsObject())
	}
	return result.Get("data")
}

func rewardCardRows(status string) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows(strings.Fields("id user_id title display_label card_code theme source op model_patterns platforms total_units used_units reserved_units priority max_covered_cost used_covered_cost reserved_covered_cost unit_multiplier status version starts_at expires_at claimed_at revoked_at created_by created_at updated_at")).
		AddRow(42, 7, "Gift", "OpenAI", "RC-2612-K8M4P2", "cyber-cyan", "admin_grant", "", `["gpt-*"]`, `["openai"]`, 1230, 0, 0, 2, nil, 0, 0, "1.0000", status, 1, nil, nil, nil, nil, 99, now, now)
}

const rewardGrantJSON = `{"user_id":7,"title":"Gift","display_label":"OpenAI","theme":"cyber-cyan","model_patterns":["gpt-*"],"platforms":["openai"],"total_tokens":123,"priority":2,"require_claim":true,"expires_at":null,"notify_in_app":true,"email_policy":"both"}`

func TestRewardCardGrantTransaction(t *testing.T) {
	for _, tc := range []struct {
		name, status, mode, policy string
		fail                       bool
	}{
		{"claim", "pending_claim", "popup", "both", false},
		{"active", "active", "silent", "none", false},
		{"rollback", "pending_claim", "popup", "both", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router, mock := rewardRouter(t)
			payload := strings.Replace(rewardGrantJSON, "both", tc.policy, 1)
			if tc.status == "active" {
				payload = strings.Replace(payload, "true", "false", 1)
			}
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT email,.*FROM users .*FOR SHARE").WithArgs(7).
				WillReturnRows(sqlmock.NewRows([]string{"email", "emails"}).AddRow("owner@example.com", `[{"email":"extra@example.com","verified":true}]`))
			mock.ExpectQuery("INSERT INTO user_model_token_cards").
				WithArgs(7, "Gift", "OpenAI", sqlmock.AnyArg(), "cyber-cyan", "admin_grant", "", sqlmock.AnyArg(), sqlmock.AnyArg(), 1230, nil, 2, tc.status, 1, nil, nil, 99).
				WillReturnRows(rewardCardRows(tc.status))
			mock.ExpectExec("INSERT INTO user_notifications .*jsonb_build_object.*'action','claim'").
				WithArgs(7, "reward_card.granted", "Gift", sqlmock.AnyArg(), tc.mode, 42, "cyber-cyan", sqlmock.AnyArg(), sqlmock.AnyArg(), nil).
				WillReturnResult(sqlmock.NewResult(1, 1))
			if tc.policy != "none" {
				insert := mock.ExpectExec("INSERT INTO reward_notification_outbox .*ON CONFLICT .*DO NOTHING").
					WithArgs(42, 7, "reward_card.granted", "both", `["owner@example.com","extra@example.com"]`)
				if tc.fail {
					insert.WillReturnError(errors.New("outbox unavailable"))
					mock.ExpectRollback()
					rewardRequest(t, router, "POST", "/admin/reward-cards", payload, 500)
					return
				}
				insert.WillReturnResult(sqlmock.NewResult(1, 1))
			}
			mock.ExpectCommit()
			data := rewardRequest(t, router, "POST", "/admin/reward-cards", payload, 200)
			require.Equal(t, tc.status, data.Get("card.status").String())
			require.Equal(t, "OpenAI", data.Get("card.display_label").String())
			require.Equal(t, "RC-2612-K8M4P2", data.Get("card.card_code").String())
			require.Equal(t, "1230", data.Get("card.total_units").Raw)
			require.Equal(t, "99", data.Get("card.created_by").Raw)
		})
	}
}

func adminRewardCardRows(status string) *sqlmock.Rows {
	now := time.Now()
	return sqlmock.NewRows(strings.Fields("id user_id title display_label card_code theme source op model_patterns platforms total_units used_units reserved_units priority max_covered_cost used_covered_cost reserved_covered_cost status version starts_at expires_at claimed_at revoked_at created_by created_at updated_at sku_code username user_email user_notes is_seed_bot ledger_count")).
		AddRow(42, 7, "Gift", "OpenAI", "RC-2612-K8M4P2", "cyber-cyan", "admin_grant", "", `["gpt-*"]`, `["openai"]`, 1230, 0, 0, 2, nil, 0, 0, status, 1, nil, nil, nil, nil, 99, now, now, "", "alice", "alice@example.com", "", false, 0)
}

func TestRewardCardHTTPContracts(t *testing.T) {
	router, mock := rewardRouter(t)
	mock.ExpectQuery("FROM user_model_token_cards WHERE user_id").WithArgs(7).WillReturnRows(rewardCardRows("pending_claim"))
	data := rewardRequest(t, router, "GET", "/reward-cards?user_id=8", "", 200)
	require.Equal(t, "42", data.Get("cards.0.id").Raw)
	require.False(t, data.Get("cards.0.max_covered_cost").Exists())
	require.False(t, data.Get("cards.0.used_covered_cost").Exists())
	require.False(t, data.Get("cards.0.reserved_covered_cost").Exists())
	require.False(t, data.Get("cards.0.unit_multiplier").Exists())
	// Claim now transitions pending_claim -> sealed (unactivated / tradable)
	mock.ExpectQuery("UPDATE user_model_token_cards .*SET status = 'sealed'.*AND user_id").WithArgs(42, 7).WillReturnRows(rewardCardRows("sealed"))
	data = rewardRequest(t, router, "POST", "/reward-cards/42/claim", "", 200)
	require.Equal(t, "sealed", data.Get("card.status").String())
	require.False(t, data.Get("card.used_covered_cost").Exists())
	// Manual activate transitions sealed -> active
	mock.ExpectQuery("UPDATE user_model_token_cards .*SET status = 'active'.*status = 'sealed'").WithArgs(42, 7).WillReturnRows(rewardCardRows("active"))
	data = rewardRequest(t, router, "POST", "/reward-cards/42/activate", "", 200)
	require.Equal(t, "active", data.Get("card.status").String())
	require.False(t, data.Get("card.used_covered_cost").Exists())
	mock.ExpectQuery("FROM user_model_token_card_ledgers WHERE card_id .*AND user_id").WithArgs(42, 7, 20, 40).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery("SELECT COUNT.*FROM user_model_token_card_ledgers").WithArgs(42, 7).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(31))
	data = rewardRequest(t, router, "GET", "/reward-cards/42/ledgers?offset=40", "", 200)
	require.JSONEq(t, `{"ledgers":[],"total":31}`, data.Raw)
	mock.ExpectQuery("SELECT COUNT.*FROM user_model_token_cards c").WithArgs(int64(7), "active", "", "", "", false).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(21))
	mock.ExpectQuery("FROM user_model_token_cards c").WithArgs(int64(7), "active", "", "", "", false, 20, 20).WillReturnRows(adminRewardCardRows("active"))
	data = rewardRequest(t, router, "GET", "/admin/reward-cards?user_id=7&status=active&page=2&page_size=20", "", 200)
	require.Equal(t, "42", data.Get("items.0.id").Raw)
	require.Equal(t, "21", data.Get("total").Raw)
	mock.ExpectExec("UPDATE user_model_token_cards .*revoked").WithArgs(42).WillReturnResult(sqlmock.NewResult(0, 1))
	require.JSONEq(t, `{"ok":true}`, rewardRequest(t, router, "POST", "/admin/reward-cards/42/revoke", "", 200).Raw)
}

func TestRewardNotificationHTTPContracts(t *testing.T) {
	router, mock := rewardRouter(t)
	mock.ExpectQuery("COUNT.*OVER .*FROM user_notifications WHERE user_id").WithArgs(7, 30).
		WillReturnRows(sqlmock.NewRows(strings.Fields("id user_id event title content mode metadata read_at created_at expires_at unread")).
			AddRow(13, 7, "reward_card.granted", "Gift", "Claim", "popup", []byte(`{"card_id":42}`), nil, time.Now(), nil, 39))
	data := rewardRequest(t, router, "GET", "/user-notifications?user_id=8", "", 200)
	require.Equal(t, "39", data.Get("unread_count").Raw)
	require.Equal(t, "42", data.Get("notifications.0.metadata.card_id").Raw)
	require.Equal(t, "null", data.Get("notifications.0.read_at").Raw)
	mock.ExpectExec("UPDATE user_notifications .*WHERE user_id=.*AND id=").WithArgs(7, 13).WillReturnResult(sqlmock.NewResult(0, 1))
	require.JSONEq(t, `{"ok":true}`, rewardRequest(t, router, "POST", "/user-notifications/13/read", "", 200).Raw)
	mock.ExpectExec("UPDATE user_notifications .*WHERE user_id=.*AND read_at IS NULL").WithArgs(7).WillReturnResult(sqlmock.NewResult(0, 38))
	require.JSONEq(t, `{"ok":true}`, rewardRequest(t, router, "POST", "/user-notifications/read-all", "", 200).Raw)
}

func TestRewardCardRejectsInvalidRequests(t *testing.T) {
	router, _ := rewardRouter(t)
	for _, payload := range []string{
		strings.Replace(rewardGrantJSON, "123", "922337203685477581", 1),
		strings.Replace(rewardGrantJSON, "both", "admin", 1),
		strings.Replace(rewardGrantJSON, "null", `"2000-01-01T00:00:00Z"`, 1),
		strings.Replace(rewardGrantJSON, `"total_tokens":123`, `"total_tokens":123,"max_covered_cost":"1000000000000"`, 1),
	} {
		rewardRequest(t, router, "POST", "/admin/reward-cards", payload, 400)
	}
	rewardRequest(t, router, "GET", "/reward-cards/42/ledgers?offset=-1", "", 400)
	rewardRequest(t, router, "POST", "/reward-cards/0/claim", "", 400)
	rewardRequest(t, router, "POST", "/user-notifications/0/read", "", 400)
	rewardRequest(t, router, "GET", "/admin/reward-cards?user_id=-1", "", 400)
}
