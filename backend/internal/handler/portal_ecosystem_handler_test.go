package handler_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type portalCard struct {
	owner int64
	state string
}
type portalStore struct {
	cards           map[int64]portalCard
	priority        []int64
	paid            map[int64]int64
	bonus, eligible int64
	ledger          []service.WalletLedgerEntry
	listings        []service.MarketListing
	trades          []service.MarketTrade
	orders          []service.MarketBuyOrder
	alerts          []service.PriceAlert
	notified        []int64
	friends         []service.Friendship
	messages        []service.DMMessage
	transfers       []service.CardTransfer
	posts           []service.CommunityPost
	reactions       map[reactionKey]bool
	comments        []service.CommunityComment
	nodes           []service.PoolNode
	shares          []service.PoolRevenueShare
}
type reactionKey struct {
	user, post int64
	kind       string
}
type portalFixture struct {
	store  *portalStore
	svc    *service.PortalEcosystemService
	server *httptest.Server
	test   *testing.T
}

func newPortalFixture(test *testing.T) *portalFixture {
	store := &portalStore{cards: map[int64]portalCard{1: {1, "active"}, 2: {1, "active"}, 3: {1, "reset"}}, paid: map[int64]int64{1: 1000, 2: 10000}, eligible: 6200, reactions: make(map[reactionKey]bool)}
	for id := int64(4); id <= 12; id++ {
		store.cards[id] = portalCard{1, "sealed"}
	}
	svc := service.NewPortalEcosystemService(store, nil)
	router := gin.New()
	group := router.Group("/api/v1", func(ctx *gin.Context) {
		if id, err := strconv.ParseInt(ctx.GetHeader("X-Test-User"), 10, 64); err == nil && id > 0 {
			ctx.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
		}
	})
	routes.RegisterPortalEcosystemRoutes(group, handler.NewPortalEcosystemHandler(svc))
	server := httptest.NewServer(router)
	test.Cleanup(server.Close)
	return &portalFixture{store, svc, server, test}
}
func (fixture *portalFixture) request(user int, route, body string, status int) gjson.Result {
	test := fixture.test
	test.Helper()
	method, path, _ := strings.Cut(route, " ")
	request, err := http.NewRequest(method, fixture.server.URL+"/api/v1"+path, strings.NewReader(body))
	require.NoError(test, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Test-User", strconv.Itoa(user))
	response, err := fixture.server.Client().Do(request)
	require.NoError(test, err)
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	require.NoError(test, err)
	require.Equal(test, status, response.StatusCode, "%s: %s", route, raw)
	require.True(test, gjson.ValidBytes(raw))
	result := gjson.ParseBytes(raw)
	if status != 200 {
		return result
	}
	require.Equal(test, "0", result.Get("code").Raw)
	require.True(test, result.Get("data").Exists())
	return result.Get("data")
}
func (fixture *portalFixture) expect(user int, route, body, path, want string) {
	fixture.test.Helper()
	data := fixture.request(user, route, body, 200)
	require.Equal(fixture.test, want, data.Get(path).Raw, "%s: %s", route, data.Raw)
}

func TestPortalEcosystemWallet(test *testing.T) {
	fixture := newPortalFixture(test)
	fixture.request(0, "GET /portal/wallet/summary", "", 401)
	fixture.expect(1, "GET /portal/wallet/summary", "", "weekly_eligible_cents", "6200")
	fixture.expect(1, "POST /portal/wallet/weekly-reset/redeem", `{"card_id":3}`, "rebate_cents", "5000")
	fixture.request(1, "POST /portal/wallet/weekly-reset/redeem", `{"card_id":3}`, 409)
	summary := fixture.request(1, "GET /portal/wallet/summary", "", 200)
	require.Equal(test, 50.0, summary.Get("bonus_balance").Float())
	require.Equal(test, 10.0, summary.Get("paid_balance").Float())
	require.Equal(test, int64(1200), summary.Get("weekly_rebate_cents").Int())
	fixture.expect(1, "GET /portal/wallet/ledgers?limit=1&offset=0", "", "ledgers.0.biz_type", `"weekly_reset"`)
}
func TestPortalEcosystemCards(test *testing.T) {
	fixture := newPortalFixture(test)
	fixture.request(2, "POST /reward-cards/4/unpack", "", 409)
	fixture.expect(1, "POST /reward-cards/4/unpack", "", "ok", "true")
	fixture.request(1, "POST /reward-cards/4/unpack", "", 409)
	fixture.expect(1, "PATCH /reward-cards/reorder", `{"card_ids":[2,4,1]}`, "ok", "true")
	fixture.request(1, "PATCH /reward-cards/reorder", `{"card_ids":[]}`, 400)
	require.Equal(test, []int64{2, 4, 1}, fixture.store.priority)
}
func TestPortalEcosystemMarket(test *testing.T) {
	fixture := newPortalFixture(test)
	const batch = "POST /portal/market/listings/batch"
	const cancel = "POST /portal/market/listings/batch-cancel"
	const book = "GET /portal/market/skus/A/orderbook"
	const buy = "POST /portal/market/buy"
	fixture.expect(1, batch, `{"items":[{"card_id":4,"sku_code":"A","price_cents":100},{"card_id":5,"sku_code":"A","price_cents":120}]}`, "listings.#", "2")
	low := fixture.request(1, batch, `{"items":[{"card_id":6,"sku_code":"A","price_cents":69}]}`, 400)
	require.Equal(test, "LOW_PRICE_CONFIRM_REQUIRED", low.Get("code").String())
	fixture.expect(1, "GET /portal/market/listings/mine", "", "listings.#", "2")
	fixture.expect(1, batch, `{"items":[{"card_id":6,"sku_code":"A","price_cents":70}]}`, "listings.0.price_cents", "70")
	fixture.expect(1, batch, `{"confirm_low_price":true,"items":[{"card_id":7,"sku_code":"A","price_cents":40}]}`, "listings.0.price_cents", "40")
	fixture.expect(1, "PATCH /portal/market/listings/batch-reprice", `{"updates":[{"listing_id":4,"price_cents":60}]}`, "updated_count", "1")
	fixture.expect(2, book, "", "pricing.floor_cents", "60")
	fixture.request(1, buy, `{"sku_code":"A","qty":1}`, 409)
	fixture.request(2, buy, `{"sku_code":"A","listing_id":1,"qty":1,"max_price_cents":99}`, 409)
	fixture.request(2, buy, `{"sku_code":"A","qty":2,"max_price_cents":69}`, 409)
	fixture.expect(2, buy, `{"sku_code":"A","qty":2,"max_price_cents":70}`, "total_cents", "130")
	fixture.expect(2, "GET /portal/wallet/summary", "", "paid_balance", "98.7")
	fixture.expect(1, "GET /portal/wallet/summary", "", "paid_balance", "11.3")
	fixture.expect(2, "POST /reward-cards/7/unpack", "", "ok", "true")
	partial := fixture.request(1, cancel, `{"listing_ids":[99,3,1]}`, 200)
	require.Equal(test, "1", partial.Get("cancelled_count").Raw)
	require.Equal(test, "1", partial.Get("matched_count").Raw)
	require.JSONEq(test, `["cancelled","already_matched","not_found"]`, partial.Get("items.#.status").Raw)
	fixture.expect(1, cancel, `{"all":true}`, "cancelled_count", "1")
	fixture.expect(1, cancel, `{"all":true}`, "cancelled_count", "0")
	fixture.expect(2, book, "", "asks.#", "0")
	fixture.request(2, "POST /portal/market/buy-orders", `{"sku_code":"A","price_cents":10000,"qty":1}`, 400)
	fixture.expect(2, "POST /portal/market/buy-orders", `{"sku_code":"A","price_cents":75,"qty":4}`, "order.frozen_cents", "300")
	fixture.expect(2, "GET /portal/wallet/summary", "", "frozen_order_balance", "3")
	fixture.expect(1, book, "", "bids.0.price_cents", "75")
	fixture.request(1, "DELETE /portal/market/buy-orders/1", "", 409)
	fixture.expect(2, "DELETE /portal/market/buy-orders/1", "", "ok", "true")
	fixture.expect(2, "GET /portal/market/buy-orders/mine", "", "orders.0.status", `"cancelled"`)
	fixture.expect(2, "GET /portal/wallet/summary", "", "paid_balance", "98.7")
	fixture.expect(2, "GET /portal/market/skus/A/candles?period=1h", "", "bars.0.v", "2")
}
func TestPortalEcosystemIndicatorsAndAlerts(test *testing.T) {
	fixture := newPortalFixture(test)
	for index := int64(1); index <= 24; index++ {
		fixture.store.trades = append(fixture.store.trades, service.MarketTrade{SKUCode: "A", PriceCents: index, Qty: 1, CreatedAt: time.Unix(1600000000+index*3600, 0)})
	}
	series := fixture.request(2, "GET /portal/market/skus/A/candles?period=1h&limit=20", "", 200)
	require.Equal(test, "20", series.Get("bars.#").Raw)
	require.Equal(test, "null", series.Get("ma5.0").Raw)
	require.Equal(test, "22", series.Get("ma5.19").Raw)
	require.Equal(test, "14.5", series.Get("ma20.19").Raw)
	require.Greater(test, series.Get("boll_up.19").Float(), 14.5)
	require.Equal(test, "100", series.Get("rsi6.19").Raw)
	require.Equal(test, "20", series.Get("dif.#").Raw)
	const create = "POST /portal/market/alerts"
	fixture.expect(2, create, `{"sku_code":"A","target_price_cents":100,"direction":"above"}`, "alert.notify_in_app", "true")
	fixture.expect(2, create, `{"sku_code":"A","target_price_cents":50,"direction":"below"}`, "alert.id", "2")
	fixture.request(1, "POST /portal/market/alerts/1/test-trigger", "", 404)
	fixture.request(1, "POST /portal/market/listings/batch", `{"items":[{"card_id":4,"sku_code":"A","price_cents":101}]}`, 200)
	fixture.expect(2, "POST /portal/market/buy", `{"sku_code":"A","qty":1}`, "triggered_alert_ids", "[1]")
	fixture.expect(2, "POST /portal/market/alerts/2/test-trigger", "", "ok", "true")
	fixture.request(2, "POST /portal/market/alerts/2/test-trigger", "", 404)
	require.Equal(test, []int64{2, 2}, fixture.store.notified)
	fixture.expect(2, "DELETE /portal/market/alerts/2", "", "ok", "true")
	fixture.expect(2, "GET /portal/market/alerts?sku=A", "", "alerts.#", "1")
}
func TestPortalEcosystemFriendsAndTransfers(test *testing.T) {
	fixture := newPortalFixture(test)
	fixture.expect(1, "POST /portal/friends/requests", `{"target":"2"}`, "friendship.status", `"pending"`)
	fixture.expect(2, "GET /portal/friends", "", "friends.0.incoming", "true")
	fixture.expect(2, "POST /portal/friends/requests/1/respond", `{"accept":true}`, "ok", "true")
	fixture.expect(1, "GET /portal/friends", "", "friends.0.status", `"accepted"`)
	fixture.expect(1, "POST /portal/friends/dm/2", `{"body":" hello "}`, "message.msg_type", `"text"`)
	fixture.expect(2, "GET /portal/friends/dm/1", "", "messages.0.body", `"hello"`)
	fixture.request(1, "POST /portal/transfers", `{"to_user_id":1,"card_ids":[4]}`, 400)
	fixture.expect(1, "POST /portal/transfers", `{"to_user_id":2,"card_ids":[5,4],"note":"gift"}`, "transfer.card_ids", "[4,5]")
	fixture.expect(2, "GET /portal/friends/dm/1?limit=1", "", "messages.0.msg_type", `"transfer_card"`)
	fixture.request(1, "POST /reward-cards/4/unpack", "", 409)
	fixture.request(1, "POST /portal/transfers/1/respond", `{"action":"accepted"}`, 400)
	fixture.expect(2, "POST /portal/transfers/1/respond", `{"action":"accepted"}`, "transfer.status", `"accepted"`)
	fixture.request(2, "POST /portal/transfers/1/respond", `{"action":"accepted"}`, 409)
	fixture.expect(1, "GET /portal/transfers", "", "transfers.0.status", `"accepted"`)
	fixture.expect(2, "POST /reward-cards/4/unpack", "", "ok", "true")
	for index, action := range []string{"rejected", "revoked"} {
		fixture.request(1, "POST /portal/transfers", `{"to_user_id":2,"card_ids":[6]}`, 200)
		fixture.expect(2-index, "POST /portal/transfers/"+strconv.Itoa(index+2)+"/respond", `{"action":"`+action+`"}`, "transfer.status", strconv.Quote(action))
	}
	fixture.expect(1, "POST /reward-cards/6/unpack", "", "ok", "true")
}
func TestPortalEcosystemCommunity(test *testing.T) {
	fixture := newPortalFixture(test)
	fixture.expect(1, "POST /portal/community/posts", `{"title":"First","content":"Hello","images":["photo.png"]}`, "post.category", `"discussion"`)
	const reaction = "POST /portal/community/posts/1/reaction"
	fixture.expect(2, reaction, `{"kind":"like"}`, "active", "true")
	fixture.expect(2, reaction, `{"kind":"bookmark"}`, "active", "true")
	fixture.request(2, reaction, `{"kind":"other"}`, 400)
	fixture.expect(2, "POST /portal/community/posts/1/comments", `{"content":" nice "}`, "comment.author_id", "2")
	fixture.expect(1, "GET /portal/community/posts/1/comments", "", "comments.0.content", `"nice"`)
	feed := fixture.request(2, "GET /portal/community/posts?category=discussion&sort=hot&q=hello", "", 200)
	require.True(test, feed.Get("posts.0.liked").Bool())
	require.Equal(test, "1", feed.Get("posts.0.comments_count").Raw)
	require.Positive(test, feed.Get("posts.0.hot_score").Float())
	fixture.expect(1, "GET /portal/community/posts?sort=bookmarked", "", "posts.#", "0")
	fixture.expect(2, "GET /portal/community/posts?sort=bookmarked", "", "posts.0.images.0", `"photo.png"`)
	fixture.expect(2, reaction, `{"kind":"like"}`, "active", "false")
	fixture.expect(1, "GET /portal/community/posts", "", "posts.0.likes_count", "0")
}
func TestPortalEcosystemPool(test *testing.T) {
	fixture := newPortalFixture(test)
	node := fixture.request(1, "POST /portal/pool/nodes", `{"provider":"local","credential_mask":"masked","encrypted_secret":"private-value"}`, 200)
	require.NotContains(test, node.Raw, "private-value")
	require.Equal(test, "true", node.Get("node.online").Raw)
	fixture.expect(1, "PATCH /portal/pool/nodes/1/toggle", `{"online":false}`, "node.online", "false")
	fixture.expect(1, "GET /portal/pool/nodes", "", "nodes.0.online", "false")
	fixture.expect(1, "PATCH /portal/pool/nodes/1/toggle", `{"online":true}`, "node.online", "true")
	ctx := context.Background()
	_, err := fixture.svc.RecordPoolShare(ctx, 1, 1, 1, nil, 1000, 1500)
	require.ErrorIs(test, err, service.ErrPortalSelfAction)
	fixture.expect(1, "GET /portal/pool/shares", "", "shares.#", "0")
	start := time.Now()
	share, err := fixture.svc.RecordPoolShare(ctx, 1, 2, 1, nil, 1000, 1500)
	require.NoError(test, err)
	require.WithinDuration(test, start.Add(7*24*time.Hour), share.SettlesAt, time.Second)
	fixture.expect(1, "GET /portal/pool/shares?limit=1", "", "shares.0.share_cents", "150")
	fixture.expect(2, "GET /portal/pool/shares", "", "shares.#", "0")
	fixture.request(2, "POST /portal/pool/shares/1/reverse", "", 409)
	fixture.expect(1, "POST /portal/pool/shares/1/reverse", "", "ok", "true")
	fixture.expect(1, "GET /portal/pool/shares", "", "shares.0.status", `"reversed"`)
}

func (store *portalStore) GetWalletSummary(ctx context.Context, userID int64) (*service.WalletSummary, error) {
	summary := &service.WalletSummary{UserID: userID, PaidBalance: float64(store.paid[userID]) / 100, WeeklyCapCents: service.WeeklyResetCapCents}
	if userID == 1 {
		summary.WeeklyEligibleCents = store.eligible
		summary.WeeklyRebateCents = min(store.eligible, summary.WeeklyCapCents)
		summary.BonusBalance = float64(store.bonus) / 100
	}
	for _, order := range store.orders {
		if order.BuyerID == userID && order.Status == "open" {
			summary.FrozenOrderBalance += float64(order.FrozenCents) / 100
		}
	}
	return summary, nil
}

func (store *portalStore) ListWalletLedgers(ctx context.Context, userID int64, limit, offset int) ([]service.WalletLedgerEntry, error) {
	var entries []service.WalletLedgerEntry
	for _, entry := range store.ledger {
		if entry.UserID == userID {
			entries = append(entries, entry)
		}
	}
	return entries[min(offset, len(entries)):min(offset+limit, len(entries))], nil
}

func (store *portalStore) RedeemWeeklyResetCard(ctx context.Context, userID, cardID, capCents int64) (int64, error) {
	if store.cards[cardID] != (portalCard{userID, "reset"}) {
		return 0, service.ErrPortalConflict
	}
	amount := min(capCents, store.eligible)
	store.eligible -= amount
	store.bonus += amount
	store.cards[cardID] = portalCard{userID, "spent"}
	store.ledger = append(store.ledger, service.WalletLedgerEntry{UserID: userID, BizType: "weekly_reset", DeltaBonus: float64(amount) / 100})
	return amount, nil
}

func (store *portalStore) ReorderActiveCards(ctx context.Context, userID int64, orderedCardIDs []int64) error {
	for _, id := range orderedCardIDs {
		if store.cards[id] != (portalCard{userID, "active"}) {
			return service.ErrPortalConflict
		}
	}
	store.priority = orderedCardIDs
	return nil
}

func (store *portalStore) UnpackSealedCard(ctx context.Context, userID, cardID int64) error {
	if store.cards[cardID] != (portalCard{userID, "sealed"}) {
		return service.ErrPortalConflict
	}
	store.cards[cardID] = portalCard{userID, "active"}
	return nil
}

func (store *portalStore) GetReferencePricing(ctx context.Context, skuCode string) (service.ReferencePricing, error) {
	book, err := store.GetOrderbook(ctx, skuCode)
	return book.Pricing, err
}

func (store *portalStore) GetOrderbook(ctx context.Context, skuCode string) (*service.OrderbookSnapshot, error) {
	book := &service.OrderbookSnapshot{SKUCode: skuCode, Asks: []service.MarketListing{}, Bids: []service.MarketBuyOrder{}, Trades: []service.MarketTrade{}}
	var floor, bid int64
	for _, listing := range store.listings {
		if listing.SKUCode == skuCode && listing.Status == "active" {
			book.Asks = append(book.Asks, listing)
			if floor == 0 || listing.PriceCents < floor {
				floor = listing.PriceCents
			}
		}
	}
	sort.SliceStable(book.Asks, func(left, right int) bool { return book.Asks[left].PriceCents < book.Asks[right].PriceCents })
	for _, order := range store.orders {
		if order.SKUCode == skuCode && order.Status == "open" {
			book.Bids = append(book.Bids, order)
			bid = max(bid, order.PriceCents)
		}
	}
	for _, trade := range store.trades {
		if trade.SKUCode == skuCode {
			book.Trades = append(book.Trades, trade)
		}
	}
	book.Pricing = service.ComputeReferencePricing(skuCode, floor, bid, book.Trades)
	return book, nil
}

func (store *portalStore) ListMarketSKUs(ctx context.Context, userID int64) ([]service.MarketSKU, error) {
	return []service.MarketSKU{}, nil
}

func (store *portalStore) ListMyListings(ctx context.Context, sellerID int64) ([]service.MarketListing, error) {
	var result []service.MarketListing
	for _, listing := range store.listings {
		if listing.SellerID == sellerID {
			result = append(result, listing)
		}
	}
	return result, nil
}

func (store *portalStore) BatchListCards(ctx context.Context, sellerID int64, items []service.ListingInput) ([]service.MarketListing, error) {
	seen := map[int64]bool{}
	for _, item := range items {
		if seen[item.CardID] || store.cards[item.CardID] != (portalCard{sellerID, "sealed"}) {
			return nil, service.ErrPortalInsufficientCard
		}
		seen[item.CardID] = true
	}
	start := len(store.listings)
	for _, item := range items {
		store.cards[item.CardID] = portalCard{sellerID, "listed"}
		store.listings = append(store.listings, service.MarketListing{ID: int64(len(store.listings) + 1), CardID: item.CardID, SellerID: sellerID, SKUCode: item.SKUCode, PriceCents: item.PriceCents, Status: "active"})
	}
	return store.listings[start:], nil
}

func (store *portalStore) BatchRepriceListings(ctx context.Context, sellerID int64, updates []service.RepriceInput) (int, error) {
	count := 0
	for _, update := range updates {
		for index, listing := range store.listings {
			if listing.SellerID == sellerID && listing.ID == update.ListingID && listing.Status == "active" {
				store.listings[index].PriceCents = update.PriceCents
				count++
			}
		}
	}
	return count, nil
}

func (store *portalStore) BatchCancelListings(ctx context.Context, sellerID int64, listingIDs []int64) (*service.BatchCancelResult, error) {
	result := &service.BatchCancelResult{}
	for _, id := range listingIDs {
		item := service.BatchCancelItem{ListingID: id, Status: "not_found"}
		for index, listing := range store.listings {
			if listing.ID != id || listing.SellerID != sellerID {
				continue
			}
			item.CardID = listing.CardID
			item.Status = listing.Status
			switch listing.Status {
			case "matched":
				item.Status = "already_matched"
				result.MatchedCount++
			case "active":
				item.Status = "cancelled"
				store.listings[index].Status = item.Status
				store.cards[listing.CardID] = portalCard{sellerID, "sealed"}
				result.CancelledCount++
			}
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func (store *portalStore) CancelAllMyListings(ctx context.Context, sellerID int64) (*service.BatchCancelResult, error) {
	var ids []int64
	for _, listing := range store.listings {
		if listing.SellerID == sellerID && listing.Status == "active" {
			ids = append(ids, listing.ID)
		}
	}
	return store.BatchCancelListings(ctx, sellerID, ids)
}

func (store *portalStore) SweepBuy(
	ctx context.Context,
	buyerID int64,
	skuCode string,
	qty int,
	maxPriceCents int64,
	specificListingID *int64,
) (*service.SweepResult, error) {
	book, _ := store.GetOrderbook(ctx, skuCode)
	result := &service.SweepResult{SKUCode: skuCode}
	for _, ask := range book.Asks {
		if ask.SellerID == buyerID || specificListingID != nil && ask.ID != *specificListingID || maxPriceCents > 0 && ask.PriceCents > maxPriceCents {
			continue
		}
		result.TotalCents += ask.PriceCents
		result.Trades = append(result.Trades, service.MarketTrade{SKUCode: skuCode, CardID: ask.CardID, ListingID: &ask.ID, SellerID: ask.SellerID, BuyerID: buyerID, PriceCents: ask.PriceCents, Qty: 1, CreatedAt: time.Unix(1700000000, 0)})
		result.FilledQty++
		if result.FilledQty == qty {
			break
		}
	}
	if result.FilledQty != qty {
		return nil, service.ErrPortalConflict
	}
	if store.paid[buyerID] < result.TotalCents {
		return nil, service.ErrPortalInsufficientFund
	}
	store.paid[buyerID] -= result.TotalCents
	for _, trade := range result.Trades {
		store.listings[*trade.ListingID-1].Status = "matched"
		store.paid[trade.SellerID] += trade.PriceCents
		store.cards[trade.CardID] = portalCard{buyerID, "sealed"}
	}
	store.trades = append(store.trades, result.Trades...)
	return result, nil
}

func (store *portalStore) PlaceBuyOrder(ctx context.Context, buyerID int64, skuCode string, priceCents int64, qty int) (*service.MarketBuyOrder, error) {
	cost := priceCents * int64(qty)
	if cost > store.paid[buyerID] {
		return nil, service.ErrPortalInsufficientFund
	}
	store.paid[buyerID] -= cost
	order := service.MarketBuyOrder{ID: int64(len(store.orders) + 1), BuyerID: buyerID, PriceCents: priceCents, Qty: qty, FrozenCents: cost, SKUCode: skuCode, Status: "open"}
	store.orders = append(store.orders, order)
	return &order, nil
}

func (store *portalStore) CancelBuyOrder(ctx context.Context, buyerID, orderID int64) error {
	for index, order := range store.orders {
		if order.ID == orderID && order.BuyerID == buyerID && order.Status == "open" {
			store.orders[index].Status = "cancelled"
			store.paid[buyerID] += order.FrozenCents
			return nil
		}
	}
	return service.ErrPortalConflict
}

func (store *portalStore) ListMyBuyOrders(ctx context.Context, buyerID int64) ([]service.MarketBuyOrder, error) {
	var orders []service.MarketBuyOrder
	for _, order := range store.orders {
		if order.BuyerID == buyerID {
			orders = append(orders, order)
		}
	}
	return orders, nil
}

func (store *portalStore) GetCandles(ctx context.Context, skuCode, period string, limit int) ([]service.CandleBar, error) {
	book, _ := store.GetOrderbook(ctx, skuCode)
	bars := service.AggregateCandles(book.Trades, period)
	return bars[max(0, len(bars)-limit):], nil
}

func (store *portalStore) CreatePriceAlert(ctx context.Context, alert *service.PriceAlert) (*service.PriceAlert, error) {
	alert.ID = int64(len(store.alerts) + 1)
	store.alerts = append(store.alerts, *alert)
	return alert, nil
}

func (store *portalStore) ListPriceAlerts(ctx context.Context, userID int64, skuCode string) ([]service.PriceAlert, error) {
	result := []service.PriceAlert{}
	for _, alert := range store.alerts {
		if alert.UserID == userID && (skuCode == "" || alert.SKUCode == skuCode) {
			result = append(result, alert)
		}
	}
	return result, nil
}

func (store *portalStore) DeletePriceAlert(ctx context.Context, userID, alertID int64) error {
	for index, alert := range store.alerts {
		if alert.UserID == userID && alert.ID == alertID {
			store.alerts[index] = service.PriceAlert{}
			return nil
		}
	}
	return service.ErrPortalNotFound
}

func (store *portalStore) ListActiveAlertsBySKU(ctx context.Context, skuCode string) ([]service.PriceAlert, error) {
	var result []service.PriceAlert
	for _, alert := range store.alerts {
		if alert.SKUCode == skuCode && alert.TriggeredAt == nil {
			result = append(result, alert)
		}
	}
	return result, nil
}

func (store *portalStore) MarkAlertsTriggered(ctx context.Context, alertIDs []int64, ownerID *int64) ([]service.PriceAlert, error) {
	now := time.Now()
	var result []service.PriceAlert
	for _, id := range alertIDs {
		for index, alert := range store.alerts {
			if alert.ID == id && alert.TriggeredAt == nil && (ownerID == nil || alert.UserID == *ownerID) {
				store.alerts[index].TriggeredAt = &now
				result = append(result, store.alerts[index])
			}
		}
	}
	return result, nil
}

func (store *portalStore) GetUserEmail(ctx context.Context, userID int64) (string, error) {
	return strconv.FormatInt(userID, 10) + "@example.invalid", nil
}

func (store *portalStore) InsertUserNotification(ctx context.Context, userID int64, eventType, title, content string) error {
	store.notified = append(store.notified, userID)
	return nil
}

func (store *portalStore) ListFriends(ctx context.Context, userID int64) ([]service.Friendship, error) {
	var result []service.Friendship
	for _, friend := range store.friends {
		if friend.FriendID == userID {
			friend.Incoming = true
			friend.FriendID, friend.UserID = friend.UserID, userID
		}
		if friend.UserID == userID && friend.Status != "ignored" {
			result = append(result, friend)
		}
	}
	return result, nil
}

func (store *portalStore) SendFriendRequest(ctx context.Context, userID int64, targetQuery string) (*service.Friendship, error) {
	target, err := strconv.ParseInt(targetQuery, 10, 64)
	if err != nil {
		return nil, service.ErrPortalNotFound
	}
	if userID == target {
		return nil, service.ErrPortalSelfAction
	}
	friend := service.Friendship{ID: int64(len(store.friends) + 1), UserID: userID, FriendID: target, Status: "pending"}
	store.friends = append(store.friends, friend)
	return &friend, nil
}

func (store *portalStore) RespondFriendRequest(ctx context.Context, userID, requestID int64, accept bool) error {
	for index, friend := range store.friends {
		if friend.ID == requestID && friend.FriendID == userID && friend.Status == "pending" {
			store.friends[index].Status = "ignored"
			if accept {
				store.friends[index].Status = "accepted"
			}
			return nil
		}
	}
	return service.ErrPortalNotFound
}

func (store *portalStore) ListTransfers(ctx context.Context, userID int64) ([]service.CardTransfer, error) {
	result := []service.CardTransfer{}
	for _, transfer := range store.transfers {
		if transfer.FromUserID == userID || transfer.ToUserID == userID {
			result = append(result, transfer)
		}
	}
	return result, nil
}

func (store *portalStore) CreateTransfer(ctx context.Context, fromUserID, toUserID int64, cardIDs []int64, note string, ttl time.Duration) (*service.CardTransfer, error) {
	for _, id := range cardIDs {
		if store.cards[id] != (portalCard{fromUserID, "sealed"}) {
			return nil, service.ErrPortalInsufficientCard
		}
	}
	for _, id := range cardIDs {
		store.cards[id] = portalCard{fromUserID, "transfer_pending"}
	}
	transfer := service.CardTransfer{ID: int64(len(store.transfers) + 1), FromUserID: fromUserID, ToUserID: toUserID, Note: note, CardIDs: cardIDs, Status: "pending", ExpiresAt: time.Now().Add(ttl)}
	store.transfers = append(store.transfers, transfer)
	_, err := store.SendDMMessage(ctx, fromUserID, toUserID, "transfer_card", note, &transfer.ID)
	return &transfer, err
}

func (store *portalStore) RespondTransfer(ctx context.Context, actorID, transferID int64, action string) (*service.CardTransfer, error) {
	for index := range store.transfers {
		transfer := &store.transfers[index]
		if transfer.ID != transferID {
			continue
		}
		if transfer.Status != "pending" {
			return nil, service.ErrPortalConflict
		}
		allowed := transfer.ToUserID
		if action == "revoked" {
			allowed = transfer.FromUserID
		}
		if actorID != allowed {
			return nil, service.ErrPortalInvalidInput
		}
		owner := transfer.FromUserID
		if action == "accepted" {
			owner = transfer.ToUserID
		}
		for _, id := range transfer.CardIDs {
			store.cards[id] = portalCard{owner, "sealed"}
		}
		transfer.Status = action
		return transfer, nil
	}
	return nil, service.ErrPortalNotFound
}

func (store *portalStore) ExpirePendingTransfers(ctx context.Context, now time.Time) (int64, error) {
	var count int64
	for _, transfer := range store.transfers {
		if transfer.Status == "pending" && !transfer.ExpiresAt.After(now) {
			if _, err := store.RespondTransfer(ctx, transfer.ToUserID, transfer.ID, "expired"); err != nil {
				return count, err
			}
			count++
		}
	}
	return count, nil
}

func (store *portalStore) ListDMMessages(ctx context.Context, userID, peerID int64, limit int) ([]service.DMMessage, error) {
	result := []service.DMMessage{}
	for _, message := range store.messages {
		if message.FromUserID == userID && message.ToUserID == peerID || message.FromUserID == peerID && message.ToUserID == userID {
			result = append(result, message)
		}
	}
	return result[max(0, len(result)-limit):], nil
}

func (store *portalStore) SendDMMessage(ctx context.Context, fromUserID, toUserID int64, msgType, body string, refID *int64) (*service.DMMessage, error) {
	message := service.DMMessage{ID: int64(len(store.messages) + 1), FromUserID: fromUserID, ToUserID: toUserID, MsgType: msgType, Body: body, RefID: refID}
	store.messages = append(store.messages, message)
	return &message, nil
}

func (store *portalStore) ListCommunityPosts(ctx context.Context, viewerID int64, category, sortBy, query string, limit, offset int) ([]service.CommunityPost, error) {
	result := []service.CommunityPost{}
	for _, post := range store.posts {
		post.Liked = store.reactions[reactionKey{viewerID, post.ID, "like"}]
		post.Bookmarked = store.reactions[reactionKey{viewerID, post.ID, "bookmark"}]
		if category != "" && category != "all" && post.Category != category || sortBy == "bookmarked" && !post.Bookmarked || sortBy == "images" && len(post.Images) == 0 || !strings.Contains(strings.ToLower(post.Title+post.Content), strings.ToLower(query)) {
			continue
		}
		result = append(result, post)
	}
	return result[min(offset, len(result)):min(offset+limit, len(result))], nil
}

func (store *portalStore) CreateCommunityPost(ctx context.Context, authorID int64, category, title, content string, images []string, listingID *int64) (*service.CommunityPost, error) {
	post := service.CommunityPost{ID: int64(len(store.posts) + 1), AuthorID: authorID, Category: category, Title: title, Content: content, Images: append([]string{}, images...), ListingID: listingID, CreatedAt: time.Now()}
	store.posts = append(store.posts, post)
	return &post, nil
}

func (store *portalStore) ToggleCommunityReaction(ctx context.Context, userID, postID int64, kind string) (bool, error) {
	if postID < 1 || postID > int64(len(store.posts)) {
		return false, service.ErrPortalNotFound
	}
	key := reactionKey{userID, postID, kind}
	delta := 1
	if store.reactions[key] {
		delta = -1
	}
	store.reactions[key] = !store.reactions[key]
	post := &store.posts[postID-1]
	if kind == "like" {
		post.LikesCount += delta
	} else {
		post.BookmarksCount += delta
	}
	return store.reactions[key], nil
}

func (store *portalStore) ListCommunityComments(ctx context.Context, postID int64) ([]service.CommunityComment, error) {
	var result []service.CommunityComment
	for _, comment := range store.comments {
		if comment.PostID == postID {
			result = append(result, comment)
		}
	}
	return result, nil
}

func (store *portalStore) AddCommunityComment(ctx context.Context, authorID, postID int64, content string) (*service.CommunityComment, error) {
	if postID < 1 || postID > int64(len(store.posts)) {
		return nil, service.ErrPortalNotFound
	}
	comment := service.CommunityComment{ID: int64(len(store.comments) + 1), PostID: postID, AuthorID: authorID, Content: content}
	store.comments = append(store.comments, comment)
	store.posts[postID-1].CommentsCount++
	return &comment, nil
}

func (store *portalStore) ListPoolNodes(ctx context.Context, userID int64) ([]service.PoolNode, error) {
	result := []service.PoolNode{}
	for _, node := range store.nodes {
		if node.UserID == userID {
			result = append(result, node)
		}
	}
	return result, nil
}

func (store *portalStore) UpsertPoolNode(ctx context.Context, userID int64, provider, mask, encryptedSecret string, shareRateBps int) (*service.PoolNode, error) {
	node := service.PoolNode{ID: int64(len(store.nodes) + 1), UserID: userID, Provider: provider, CredentialMask: mask, Online: true, ShareRateBps: shareRateBps}
	store.nodes = append(store.nodes, node)
	return &node, nil
}

func (store *portalStore) TogglePoolNode(ctx context.Context, userID, nodeID int64, online bool) (*service.PoolNode, error) {
	for index, node := range store.nodes {
		if node.ID == nodeID && node.UserID == userID {
			store.nodes[index].Online = online
			return &store.nodes[index], nil
		}
	}
	return nil, service.ErrPortalNotFound
}

func (store *portalStore) ListPoolShares(ctx context.Context, ownerID int64, limit int) ([]service.PoolRevenueShare, error) {
	result := []service.PoolRevenueShare{}
	for _, share := range store.shares {
		if share.OwnerID == ownerID {
			result = append(result, share)
		}
	}
	return result[:min(limit, len(result))], nil
}

func (store *portalStore) RecordPoolShare(ctx context.Context, ownerID, callerID, nodeID int64, usageLogID *int64, paidCents, shareCents int64, settlesAt time.Time) (*service.PoolRevenueShare, error) {
	share := service.PoolRevenueShare{ID: int64(len(store.shares) + 1), OwnerID: ownerID, CallerID: callerID, NodeID: nodeID, UsageLogID: usageLogID, PaidCents: paidCents, ShareCents: shareCents, Status: "frozen", SettlesAt: settlesAt}
	store.shares = append(store.shares, share)
	return &share, nil
}

func (store *portalStore) ReversePoolShare(ctx context.Context, ownerID, shareID int64) error {
	for index, share := range store.shares {
		if share.ID == shareID && share.OwnerID == ownerID && share.Status == "frozen" {
			store.shares[index].Status = "reversed"
			store.shares[index].RefundedCents = share.ShareCents
			return nil
		}
	}
	return service.ErrPortalConflict
}

func (store *portalStore) SettleMaturedPoolShares(ctx context.Context, now time.Time) (int64, error) {
	var count int64
	for index, share := range store.shares {
		if share.Status == "frozen" && !share.SettlesAt.After(now) {
			store.shares[index].Status = "settled"
			store.paid[share.OwnerID] += share.ShareCents
			count++
		}
	}
	return count, nil
}

func (store *portalStore) ListMarketBroadcasts(ctx context.Context, limit int) ([]service.MarketBroadcast, error) {
	return []service.MarketBroadcast{
		{
			ID:            1,
			EventType:     "admin_grant",
			CardID:        101,
			CardCode:      "NOVA-888",
			SKUCode:       "GPT-6-LUNA-100K",
			Title:         "GPT-6 Luna 轻量卡 100K",
			DisplayLabel:  "gpt-6-luna",
			Theme:         "obsidian-gold",
			TotalUnits:    1000000,
			ActorName:     "A***n",
			RecipientName: "U***1",
			CreatedAt:     time.Now().UTC(),
		},
	}, nil
}

func (store *portalStore) GetCardProvenance(ctx context.Context, codeOrID string) (*service.CardProvenance, error) {
	if codeOrID == "MISSING" {
		return nil, service.ErrPortalNotFound
	}
	now := time.Now().UTC()
	return &service.CardProvenance{
		CardID:        101,
		CardCode:      codeOrID,
		SKUCode:       "GPT-6-LUNA-100K",
		Title:         "GPT-6 Luna 轻量卡 100K",
		DisplayLabel:  "gpt-6-luna",
		Theme:         "obsidian-gold",
		TotalUnits:    1000000,
		Status:        "sealed",
		Source:        "admin_grant",
		IssuerName:    "A***n",
		RecipientName: "U***1",
		CreatedAt:     now,
		Events: []service.CardProvenanceEvent{
			{
				EventType: "issued",
				Actor:     "A***n",
				Target:    "U***1",
				Detail:    "管理员发放 GPT-6 Luna 轻量卡 100K",
				CreatedAt: now,
			},
		},
	}, nil
}

func (store *portalStore) DrawGachaCard(ctx context.Context, userID int64, costCents int64, entry service.GachaPoolEntry, theme, cardCode string) (*service.GachaDrawResult, error) {
	if store.paid[userID] < costCents {
		return nil, service.ErrPortalInsufficientFund
	}
	store.paid[userID] -= costCents
	return &service.GachaDrawResult{
		CardID:       int64(len(store.cards) + 900),
		CardCode:     cardCode,
		SKUCode:      entry.SKUCode,
		Title:        entry.Title,
		DisplayLabel: entry.DisplayLabel,
		Theme:        theme,
		TotalUnits:   entry.TotalUnits,
		Tier:         entry.Tier,
		TierLabel:    entry.TierLabel,
		CostCents:    costCents,
		PaidAfter:    float64(store.paid[userID]) / 100.0,
		CreatedAt:    time.Now().UTC(),
	}, nil
}
