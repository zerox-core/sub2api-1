package service

import (
	"context"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

// PortalEcosystemRepository defines atomic persistence for Wallet, Market,
// Friends/P2P Transfers, Community, and Self-Pool T+7 Settlement.
type PortalEcosystemRepository interface {
	// Wallet & Weekly Reset
	GetWalletSummary(ctx context.Context, userID int64) (*WalletSummary, error)
	ListWalletLedgers(ctx context.Context, userID int64, limit, offset int) ([]WalletLedgerEntry, error)
	RedeemWeeklyResetCard(ctx context.Context, userID, cardID int64, capCents int64) (int64, error)

	// Reward Card Priority & Vault
	ReorderActiveCards(ctx context.Context, userID int64, orderedCardIDs []int64) error
	UnpackSealedCard(ctx context.Context, userID, cardID int64) error

	// Market: Listings, Concurrency-Safe Cancel/Buy, Buy Orders, Candles & Alerts
	GetOrderbook(ctx context.Context, skuCode string) (*OrderbookSnapshot, error)
	ListMarketSKUs(ctx context.Context, userID int64) ([]MarketSKU, error)
	GetReferencePricing(ctx context.Context, skuCode string) (ReferencePricing, error)
	ListMyListings(ctx context.Context, sellerID int64) ([]MarketListing, error)
	BatchListCards(ctx context.Context, sellerID int64, items []ListingInput) ([]MarketListing, error)
	BatchRepriceListings(ctx context.Context, sellerID int64, updates []RepriceInput) (int, error)
	BatchCancelListings(ctx context.Context, sellerID int64, listingIDs []int64) (*BatchCancelResult, error)
	CancelAllMyListings(ctx context.Context, sellerID int64) (*BatchCancelResult, error)
	SweepBuy(ctx context.Context, buyerID int64, skuCode string, qty int, maxPriceCents int64, specificListingID *int64) (*SweepResult, error)
	PlaceBuyOrder(ctx context.Context, buyerID int64, skuCode string, priceCents int64, qty int) (*MarketBuyOrder, error)
	CancelBuyOrder(ctx context.Context, buyerID, orderID int64) error
	ListMyBuyOrders(ctx context.Context, buyerID int64) ([]MarketBuyOrder, error)
	GetCandles(ctx context.Context, skuCode, period string, limit int) ([]CandleBar, error)
	CreatePriceAlert(ctx context.Context, alert *PriceAlert) (*PriceAlert, error)
	ListPriceAlerts(ctx context.Context, userID int64, skuCode string) ([]PriceAlert, error)
	DeletePriceAlert(ctx context.Context, userID, alertID int64) error
	MarkAlertsTriggered(ctx context.Context, alertIDs []int64, ownerID *int64) ([]PriceAlert, error)
	ListActiveAlertsBySKU(ctx context.Context, skuCode string) ([]PriceAlert, error)
	GetUserEmail(ctx context.Context, userID int64) (string, error)
	InsertUserNotification(ctx context.Context, userID int64, eventType, title, content string) error

	// Friends, DM & Passwordless P2P Transfers
	ListFriends(ctx context.Context, userID int64) ([]Friendship, error)
	SendFriendRequest(ctx context.Context, userID int64, targetQuery string) (*Friendship, error)
	RespondFriendRequest(ctx context.Context, userID, requestID int64, accept bool) error
	ListTransfers(ctx context.Context, userID int64) ([]CardTransfer, error)
	CreateTransfer(ctx context.Context, fromUserID, toUserID int64, cardIDs []int64, note string, ttl time.Duration) (*CardTransfer, error)
	RespondTransfer(ctx context.Context, actorID, transferID int64, action string) (*CardTransfer, error)
	ExpirePendingTransfers(ctx context.Context, now time.Time) (int64, error)
	ListDMMessages(ctx context.Context, userID, peerID int64, limit int) ([]DMMessage, error)
	SendDMMessage(ctx context.Context, fromUserID, toUserID int64, msgType, body string, refID *int64) (*DMMessage, error)

	// Community Feed
	ListCommunityPosts(ctx context.Context, viewerID int64, category, sortBy, query string, limit, offset int) ([]CommunityPost, error)
	CreateCommunityPost(ctx context.Context, authorID int64, category, title, content string, images []string, listingID *int64) (*CommunityPost, error)
	ToggleCommunityReaction(ctx context.Context, userID, postID int64, kind string) (bool, error)
	ListCommunityComments(ctx context.Context, postID int64) ([]CommunityComment, error)
	AddCommunityComment(ctx context.Context, authorID, postID int64, content string) (*CommunityComment, error)

	// Self-Pool & T+7 Revenue Shares
	ListPoolNodes(ctx context.Context, userID int64) ([]PoolNode, error)
	UpsertPoolNode(ctx context.Context, userID int64, provider, mask, encryptedSecret string, shareRateBps int) (*PoolNode, error)
	TogglePoolNode(ctx context.Context, userID, nodeID int64, online bool) (*PoolNode, error)
	ListPoolShares(ctx context.Context, ownerID int64, limit int) ([]PoolRevenueShare, error)
	RecordPoolShare(ctx context.Context, ownerID, callerID, nodeID int64, usageLogID *int64, paidCents, shareCents int64, settlesAt time.Time) (*PoolRevenueShare, error)
	ReversePoolShare(ctx context.Context, ownerID, shareID int64) error
	SettleMaturedPoolShares(ctx context.Context, now time.Time) (int64, error)

	// Transparency Broadcasts, Single-Card Provenance & Gacha
	ListMarketBroadcasts(ctx context.Context, limit int) ([]MarketBroadcast, error)
	GetCardProvenance(ctx context.Context, codeOrID string) (*CardProvenance, error)
	DrawGachaCard(ctx context.Context, userID int64, costCents int64, entry GachaPoolEntry, theme, cardCode string) (*GachaDrawResult, error)
}

type ListingInput struct {
	CardID     int64  `json:"card_id"`
	SKUCode    string `json:"sku_code"`
	PriceCents int64  `json:"price_cents"`
}

type RepriceInput struct {
	ListingID  int64 `json:"listing_id"`
	PriceCents int64 `json:"price_cents"`
}

type BatchListRequest struct {
	CardIDs         []int64        `json:"card_ids"`
	Items           []ListingInput `json:"items"`
	PricingMode     string         `json:"pricing_mode"` // manual | floor | quick_sell | vwap
	ConfirmLowPrice bool           `json:"confirm_low_price"`
}

type PortalEcosystemService struct {
	repo         PortalEcosystemRepository
	emailService *EmailService
}

func NewPortalEcosystemService(
	repo PortalEcosystemRepository,
	emailService *EmailService,
) *PortalEcosystemService {
	return &PortalEcosystemService{
		repo:         repo,
		emailService: emailService,
	}
}

// ==================== Wallet & Cards ====================

func (s *PortalEcosystemService) GetWalletSummary(ctx context.Context, userID int64) (*WalletSummary, error) {
	return s.repo.GetWalletSummary(ctx, userID)
}

func (s *PortalEcosystemService) ListWalletLedgers(ctx context.Context, userID int64, limit, offset int) ([]WalletLedgerEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.ListWalletLedgers(ctx, userID, limit, offset)
}

func (s *PortalEcosystemService) RedeemWeeklyResetCard(ctx context.Context, userID, cardID int64) (int64, error) {
	if userID <= 0 || cardID <= 0 {
		return 0, ErrPortalInvalidInput
	}
	return s.repo.RedeemWeeklyResetCard(ctx, userID, cardID, WeeklyResetCapCents)
}

func (s *PortalEcosystemService) ReorderActiveCards(ctx context.Context, userID int64, cardIDs []int64) error {
	if userID <= 0 || len(cardIDs) == 0 {
		return ErrPortalInvalidInput
	}
	return s.repo.ReorderActiveCards(ctx, userID, cardIDs)
}

func (s *PortalEcosystemService) UnpackSealedCard(ctx context.Context, userID, cardID int64) error {
	if userID <= 0 || cardID <= 0 {
		return ErrPortalInvalidInput
	}
	return s.repo.UnpackSealedCard(ctx, userID, cardID)
}

// ==================== Market & Concurrency-Safe Trading ====================

func (s *PortalEcosystemService) GetOrderbook(ctx context.Context, skuCode string) (*OrderbookSnapshot, error) {
	skuCode = strings.TrimSpace(skuCode)
	if skuCode == "" {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.GetOrderbook(ctx, skuCode)
}

func (s *PortalEcosystemService) GetCandlesWithIndicators(ctx context.Context, skuCode, period string, limit int) (*CandleIndicatorSeries, error) {
	if _, ok := PeriodDuration(period); !ok {
		period = "1h"
	}
	if limit <= 0 || limit > 300 {
		limit = 120
	}
	bars, err := s.repo.GetCandles(ctx, strings.TrimSpace(skuCode), strings.ToLower(period), limit)
	if err != nil {
		return nil, err
	}
	series := ComputeCandleIndicators(bars)
	return &series, nil
}

type MarketSKU struct {
	Code            string           `json:"sku_code"`
	Title           string           `json:"title"`
	DisplayLabel    string           `json:"display_label"`
	Theme           string           `json:"theme,omitempty"`
	TotalUnits      int64            `json:"total_units"`
	MaxCoveredCost  *decimal.Decimal `json:"max_covered_cost,omitempty"`
	UsedCoveredCost decimal.Decimal  `json:"used_covered_cost"`
	SealedCardIDs   []int64          `json:"sealed_card_ids"`
}

func (s *PortalEcosystemService) ListMarketSKUs(ctx context.Context, userID int64) ([]MarketSKU, error) {
	return s.repo.ListMarketSKUs(ctx, userID)
}

func (s *PortalEcosystemService) ListMyListings(ctx context.Context, sellerID int64) ([]MarketListing, error) {
	return s.repo.ListMyListings(ctx, sellerID)
}

// BatchListCards supports per-SKU one-click market pricing (floor / quick_sell / vwap)
// and enforces the 70% low-price guard unless confirm_low_price is explicitly true.
func (s *PortalEcosystemService) BatchListCards(ctx context.Context, sellerID int64, req BatchListRequest) ([]MarketListing, error) {
	if sellerID <= 0 || len(req.Items) == 0 {
		return nil, ErrPortalInvalidInput
	}
	mode := strings.ToLower(strings.TrimSpace(req.PricingMode))
	if mode == "" {
		mode = "manual"
	}
	if mode != "manual" && mode != "floor" && mode != "quick_sell" && mode != "vwap" {
		return nil, ErrPortalInvalidInput
	}
	pricingCache := make(map[string]ReferencePricing)
	resolved := make([]ListingInput, 0, len(req.Items))

	for _, it := range req.Items {
		it.SKUCode = strings.TrimSpace(it.SKUCode)
		if it.CardID <= 0 || strings.TrimSpace(it.SKUCode) == "" {
			return nil, ErrPortalInvalidInput
		}
		ref, ok := pricingCache[it.SKUCode]
		if !ok {
			var err error
			ref, err = s.repo.GetReferencePricing(ctx, it.SKUCode)
			if err != nil {
				return nil, err
			}
			pricingCache[it.SKUCode] = ref
		}
		price := it.PriceCents
		switch mode {
		case "floor":
			if ref.FloorCents > 0 {
				price = ref.FloorCents
			}
		case "quick_sell":
			if ref.QuickSellCents > 0 {
				price = ref.QuickSellCents
			}
		case "vwap":
			if ref.VWAP24hCents > 0 {
				price = ref.VWAP24hCents
			}
		}
		if price <= 0 {
			return nil, ErrPortalInvalidInput
		}
		if !req.ConfirmLowPrice && CheckLowPriceGuard(price, ref.FloorCents) {
			return nil, ErrPortalLowPriceConfirm
		}
		resolved = append(resolved, ListingInput{
			CardID:     it.CardID,
			SKUCode:    it.SKUCode,
			PriceCents: price,
		})
	}
	return s.repo.BatchListCards(ctx, sellerID, resolved)
}

func (s *PortalEcosystemService) BatchRepriceListings(ctx context.Context, sellerID int64, updates []RepriceInput) (int, error) {
	if sellerID <= 0 || len(updates) == 0 {
		return 0, ErrPortalInvalidInput
	}
	for _, u := range updates {
		if u.ListingID <= 0 || u.PriceCents <= 0 {
			return 0, ErrPortalInvalidInput
		}
	}
	return s.repo.BatchRepriceListings(ctx, sellerID, updates)
}

func (s *PortalEcosystemService) BatchCancelListings(ctx context.Context, sellerID int64, listingIDs []int64) (*BatchCancelResult, error) {
	if sellerID <= 0 || len(listingIDs) == 0 {
		return nil, ErrPortalInvalidInput
	}
	// Deterministic ascending lock order eliminates cross-transaction deadlocks.
	sorted := append([]int64(nil), listingIDs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return s.repo.BatchCancelListings(ctx, sellerID, sorted)
}

func (s *PortalEcosystemService) CancelAllMyListings(ctx context.Context, sellerID int64) (*BatchCancelResult, error) {
	if sellerID <= 0 {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.CancelAllMyListings(ctx, sellerID)
}

func (s *PortalEcosystemService) SweepBuy(
	ctx context.Context,
	buyerID int64,
	skuCode string,
	qty int,
	maxPriceCents int64,
	specificListingID *int64,
) (*SweepResult, error) {
	if buyerID <= 0 || strings.TrimSpace(skuCode) == "" || qty <= 0 {
		return nil, ErrPortalInvalidInput
	}
	res, err := s.repo.SweepBuy(ctx, buyerID, strings.TrimSpace(skuCode), qty, maxPriceCents, specificListingID)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, ErrPortalConflict
	}
	if len(res.Trades) > 0 {
		lastPrice := res.Trades[len(res.Trades)-1].PriceCents
		res.TriggeredIDs = s.evaluateAndDispatchAlerts(ctx, strings.TrimSpace(skuCode), lastPrice)
	}
	return res, nil
}

func (s *PortalEcosystemService) PlaceBuyOrder(ctx context.Context, buyerID int64, skuCode string, priceCents int64, qty int) (*MarketBuyOrder, error) {
	if buyerID <= 0 || strings.TrimSpace(skuCode) == "" || priceCents <= 0 || qty <= 0 || qty > math.MaxInt32 || priceCents > math.MaxInt64/int64(qty) {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.PlaceBuyOrder(ctx, buyerID, strings.TrimSpace(skuCode), priceCents, qty)
}

func (s *PortalEcosystemService) CancelBuyOrder(ctx context.Context, buyerID, orderID int64) error {
	if buyerID <= 0 || orderID <= 0 {
		return ErrPortalInvalidInput
	}
	return s.repo.CancelBuyOrder(ctx, buyerID, orderID)
}

func (s *PortalEcosystemService) ListMyBuyOrders(ctx context.Context, buyerID int64) ([]MarketBuyOrder, error) {
	return s.repo.ListMyBuyOrders(ctx, buyerID)
}

// ==================== Price Alerts (In-App + Email) ====================

func (s *PortalEcosystemService) CreatePriceAlert(ctx context.Context, userID int64, skuCode string, targetPriceCents int64, direction string, notifyInApp, notifyEmail bool) (*PriceAlert, error) {
	if userID <= 0 || strings.TrimSpace(skuCode) == "" || targetPriceCents <= 0 {
		return nil, ErrPortalInvalidInput
	}
	if direction != "above" && direction != "below" {
		return nil, ErrPortalInvalidInput
	}
	if !notifyInApp && !notifyEmail {
		notifyInApp = true
	}
	return s.repo.CreatePriceAlert(ctx, &PriceAlert{
		UserID:           userID,
		SKUCode:          strings.TrimSpace(skuCode),
		TargetPriceCents: targetPriceCents,
		Direction:        direction,
		NotifyInApp:      notifyInApp,
		NotifyEmail:      notifyEmail,
	})
}

func (s *PortalEcosystemService) ListPriceAlerts(ctx context.Context, userID int64, skuCode string) ([]PriceAlert, error) {
	return s.repo.ListPriceAlerts(ctx, userID, strings.TrimSpace(skuCode))
}

func (s *PortalEcosystemService) DeletePriceAlert(ctx context.Context, userID, alertID int64) error {
	return s.repo.DeletePriceAlert(ctx, userID, alertID)
}

func (s *PortalEcosystemService) TestTriggerPriceAlert(ctx context.Context, userID, alertID int64) error {
	alerts, err := s.repo.MarkAlertsTriggered(ctx, []int64{alertID}, &userID)
	if err != nil {
		return err
	}
	if len(alerts) == 0 {
		return ErrPortalNotFound
	}
	for _, a := range alerts {
		if a.UserID == userID {
			s.dispatchSingleAlert(ctx, a, a.TargetPriceCents)
		}
	}
	return nil
}

func (s *PortalEcosystemService) evaluateAndDispatchAlerts(ctx context.Context, skuCode string, latestPriceCents int64) []int64 {
	active, err := s.repo.ListActiveAlertsBySKU(ctx, skuCode)
	if err != nil || len(active) == 0 {
		return nil
	}
	matched := EvaluateTriggeredAlerts(active, latestPriceCents)
	if len(matched) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(matched))
	for _, m := range matched {
		ids = append(ids, m.ID)
	}
	marked, err := s.repo.MarkAlertsTriggered(ctx, ids, nil)
	if err != nil {
		return nil
	}
	triggeredIDs := make([]int64, 0, len(marked))
	for _, a := range marked {
		triggeredIDs = append(triggeredIDs, a.ID)
		s.dispatchSingleAlert(ctx, a, latestPriceCents)
	}
	return triggeredIDs
}

func (s *PortalEcosystemService) dispatchSingleAlert(ctx context.Context, alert PriceAlert, hitPriceCents int64) {
	dirText := "涨破"
	if alert.Direction == "below" {
		dirText = "跌破"
	}
	title := fmt.Sprintf("价格预警触发 · %s", alert.SKUCode)
	body := fmt.Sprintf("%s 最新成交价 $%.2f 已%s您设定的预警线 $%.2f。",
		alert.SKUCode, float64(hitPriceCents)/100.0, dirText, float64(alert.TargetPriceCents)/100.0)

	if alert.NotifyInApp {
		_ = s.repo.InsertUserNotification(ctx, alert.UserID, "market_price_alert", title, body)
	}
	if alert.NotifyEmail && s.emailService != nil {
		if email, err := s.repo.GetUserEmail(ctx, alert.UserID); err == nil && email != "" {
			go func(to, subj, content string) {
				sendCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if err := s.emailService.SendEmail(sendCtx, to, subj, content); err != nil {
					log.Printf("[PriceAlert] SendEmail to %s failed: %v", to, err)
				}
			}(email, title, body)
		}
	}
}

// ==================== Friends, DM & Passwordless P2P Transfers ====================

func (s *PortalEcosystemService) ListFriends(ctx context.Context, userID int64) ([]Friendship, error) {
	return s.repo.ListFriends(ctx, userID)
}

func (s *PortalEcosystemService) SendFriendRequest(ctx context.Context, userID int64, targetQuery string) (*Friendship, error) {
	if userID <= 0 || strings.TrimSpace(targetQuery) == "" {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.SendFriendRequest(ctx, userID, strings.TrimSpace(targetQuery))
}

func (s *PortalEcosystemService) RespondFriendRequest(ctx context.Context, userID, requestID int64, accept bool) error {
	return s.repo.RespondFriendRequest(ctx, userID, requestID, accept)
}

func (s *PortalEcosystemService) ListTransfers(ctx context.Context, userID int64) ([]CardTransfer, error) {
	return s.repo.ListTransfers(ctx, userID)
}

func (s *PortalEcosystemService) CreateTransfer(ctx context.Context, fromUserID, toUserID int64, cardIDs []int64, note string) (*CardTransfer, error) {
	if fromUserID <= 0 || toUserID <= 0 || len(cardIDs) == 0 {
		return nil, ErrPortalInvalidInput
	}
	if fromUserID == toUserID {
		return nil, ErrPortalSelfAction
	}
	sorted := append([]int64(nil), cardIDs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return s.repo.CreateTransfer(ctx, fromUserID, toUserID, sorted, strings.TrimSpace(note), DefaultTransferTTL)
}

func (s *PortalEcosystemService) RespondTransfer(ctx context.Context, actorID, transferID int64, action string) (*CardTransfer, error) {
	if action != "accepted" && action != "rejected" && action != "revoked" {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.RespondTransfer(ctx, actorID, transferID, action)
}

func (s *PortalEcosystemService) ListDMMessages(ctx context.Context, userID, peerID int64, limit int) ([]DMMessage, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return s.repo.ListDMMessages(ctx, userID, peerID, limit)
}

func (s *PortalEcosystemService) SendDMMessage(ctx context.Context, fromUserID, toUserID int64, msgType, body string, refID *int64) (*DMMessage, error) {
	if fromUserID <= 0 || toUserID <= 0 || fromUserID == toUserID {
		return nil, ErrPortalInvalidInput
	}
	if msgType == "" {
		msgType = "text"
	}
	if msgType == "text" && strings.TrimSpace(body) == "" {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.SendDMMessage(ctx, fromUserID, toUserID, msgType, strings.TrimSpace(body), refID)
}

// ==================== Community Feed ====================

func (s *PortalEcosystemService) ListCommunityPosts(ctx context.Context, viewerID int64, category, sortBy, query string, limit, offset int) ([]CommunityPost, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	posts, err := s.repo.ListCommunityPosts(ctx, viewerID, strings.TrimSpace(category), strings.TrimSpace(sortBy), strings.TrimSpace(query), limit, offset)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range posts {
		posts[i].HotScore = ComputeHotScore(
			posts[i].LikesCount,
			posts[i].CommentsCount,
			posts[i].BookmarksCount,
			posts[i].ViewsCount,
			now.Sub(posts[i].CreatedAt).Hours(),
		)
	}
	if sortBy == "hot" {
		sort.SliceStable(posts, func(i, j int) bool {
			return posts[i].HotScore > posts[j].HotScore
		})
	}
	return posts, nil
}

func (s *PortalEcosystemService) CreateCommunityPost(ctx context.Context, authorID int64, category, title, content string, images []string, listingID *int64) (*CommunityPost, error) {
	if authorID <= 0 || strings.TrimSpace(title) == "" || strings.TrimSpace(content) == "" {
		return nil, ErrPortalInvalidInput
	}
	if category == "" {
		category = "discussion"
	}
	return s.repo.CreateCommunityPost(ctx, authorID, category, strings.TrimSpace(title), strings.TrimSpace(content), images, listingID)
}

func (s *PortalEcosystemService) ToggleCommunityReaction(ctx context.Context, userID, postID int64, kind string) (bool, error) {
	if kind != "like" && kind != "bookmark" {
		return false, ErrPortalInvalidInput
	}
	return s.repo.ToggleCommunityReaction(ctx, userID, postID, kind)
}

func (s *PortalEcosystemService) ListCommunityComments(ctx context.Context, postID int64) ([]CommunityComment, error) {
	return s.repo.ListCommunityComments(ctx, postID)
}

func (s *PortalEcosystemService) AddCommunityComment(ctx context.Context, authorID, postID int64, content string) (*CommunityComment, error) {
	if authorID <= 0 || postID <= 0 || strings.TrimSpace(content) == "" {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.AddCommunityComment(ctx, authorID, postID, strings.TrimSpace(content))
}

// ==================== Self-Pool & T+7 Revenue Shares ====================

func (s *PortalEcosystemService) ListPoolNodes(ctx context.Context, userID int64) ([]PoolNode, error) {
	return s.repo.ListPoolNodes(ctx, userID)
}

func (s *PortalEcosystemService) UpsertPoolNode(ctx context.Context, userID int64, provider, mask, encryptedSecret string) (*PoolNode, error) {
	if userID <= 0 || strings.TrimSpace(provider) == "" || strings.TrimSpace(mask) == "" {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.UpsertPoolNode(ctx, userID, strings.TrimSpace(provider), strings.TrimSpace(mask), encryptedSecret, DefaultPoolShareRateBps)
}

func (s *PortalEcosystemService) TogglePoolNode(ctx context.Context, userID, nodeID int64, online bool) (*PoolNode, error) {
	return s.repo.TogglePoolNode(ctx, userID, nodeID, online)
}

func (s *PortalEcosystemService) ListPoolShares(ctx context.Context, ownerID int64, limit int) ([]PoolRevenueShare, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	return s.repo.ListPoolShares(ctx, ownerID, limit)
}

func (s *PortalEcosystemService) RecordPoolShare(ctx context.Context, ownerID, callerID, nodeID int64, usageLogID *int64, paidCents int64, rateBps int) (*PoolRevenueShare, error) {
	shareCents, err := ComputePoolShareCents(ownerID, callerID, paidCents, rateBps)
	if err != nil {
		return nil, err
	}
	settlesAt := time.Now().UTC().Add(DefaultShareSettlementWait)
	return s.repo.RecordPoolShare(ctx, ownerID, callerID, nodeID, usageLogID, paidCents, shareCents, settlesAt)
}

func (s *PortalEcosystemService) ReversePoolShare(ctx context.Context, ownerID, shareID int64) error {
	return s.repo.ReversePoolShare(ctx, ownerID, shareID)
}

// ==================== Transparency Broadcasts, Provenance & Gacha ====================

func (s *PortalEcosystemService) ListMarketBroadcasts(ctx context.Context, limit int) ([]MarketBroadcast, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.repo.ListMarketBroadcasts(ctx, limit)
}

func (s *PortalEcosystemService) GetCardProvenance(ctx context.Context, codeOrID string) (*CardProvenance, error) {
	cleaned := strings.TrimSpace(codeOrID)
	if cleaned == "" || len([]rune(cleaned)) > 32 {
		return nil, ErrPortalInvalidInput
	}
	return s.repo.GetCardProvenance(ctx, cleaned)
}

func (s *PortalEcosystemService) GetGachaPool() GachaPoolInfo {
	return DefaultGachaPool()
}

func (s *PortalEcosystemService) DrawGachaCard(ctx context.Context, userID int64) (*GachaDrawResult, error) {
	if userID <= 0 {
		return nil, ErrPortalInvalidInput
	}
	pool := DefaultGachaPool()
	entry := pickGachaEntry(pool)
	theme := pickGachaTheme()

	// Retry up to 3 times if a randomly generated card_code hits a unique constraint.
	var lastErr error
	for i := 0; i < 3; i++ {
		code := GenerateGachaCardCode()
		res, err := s.repo.DrawGachaCard(ctx, userID, pool.CostCents, entry, theme, code)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if err != ErrPortalConflict {
			return nil, err
		}
	}
	return nil, lastErr
}

// ==================== Background Settlement & Expiry Worker ====================

type PortalEcosystemWorker struct {
	repo     PortalEcosystemRepository
	interval time.Duration
	stopCh   chan struct{}
	once     sync.Once
}

func NewPortalEcosystemWorker(repo PortalEcosystemRepository) *PortalEcosystemWorker {
	return &PortalEcosystemWorker{
		repo:     repo,
		interval: time.Minute,
		stopCh:   make(chan struct{}),
	}
}

func (w *PortalEcosystemWorker) Start() {
	if w == nil || w.repo == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-w.stopCh:
				return
			case now := <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				if n, err := w.repo.ExpirePendingTransfers(ctx, now); err != nil {
					log.Printf("[PortalEcosystemWorker] ExpirePendingTransfers error: %v", err)
				} else if n > 0 {
					log.Printf("[PortalEcosystemWorker] Auto-returned %d expired P2P card transfers", n)
				}
				if n, err := w.repo.SettleMaturedPoolShares(ctx, now); err != nil {
					log.Printf("[PortalEcosystemWorker] SettleMaturedPoolShares error: %v", err)
				} else if n > 0 {
					log.Printf("[PortalEcosystemWorker] Settled %d matured T+7 pool shares", n)
				}
				cancel()
			}
		}
	}()
}

func (w *PortalEcosystemWorker) Stop() {
	if w == nil {
		return
	}
	w.once.Do(func() { close(w.stopCh) })
}
