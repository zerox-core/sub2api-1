package service

import (
	"errors"
	"math"
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

var (
	ErrPortalInvalidInput     = errors.New("invalid input")
	ErrPortalNotFound         = errors.New("resource not found")
	ErrPortalConflict         = errors.New("concurrent state conflict")
	ErrPortalInsufficientFund = errors.New("insufficient paid balance")
	ErrPortalInsufficientCard = errors.New("insufficient sealed cards")
	ErrPortalLowPriceConfirm  = errors.New("price below 70% floor requires confirmation")
	ErrPortalSelfAction       = errors.New("self-targeted action is not allowed")
)

const (
	WeeklyResetCapCents        int64 = 5000 // $50.00 max rebate per weekly reset card
	LowPriceGuardRatio               = 0.70
	DefaultPoolShareRateBps          = 2000 // 20%
	DefaultTransferTTL               = 24 * time.Hour
	DefaultShareSettlementWait       = 7 * 24 * time.Hour
)

// ==================== Domain Types ====================

type WalletSummary struct {
	UserID              int64   `json:"user_id"`
	PaidBalance         float64 `json:"paid_balance"`
	BonusBalance        float64 `json:"bonus_balance"`
	FrozenOrderBalance  float64 `json:"frozen_order_balance"`
	FrozenShareBalance  float64 `json:"frozen_share_balance"`
	SettledShareBalance float64 `json:"settled_share_balance"`
	WeeklyEligibleCents int64   `json:"weekly_eligible_cents"`
	WeeklyRebateCents   int64   `json:"weekly_rebate_cents"`
	WeeklyCapCents      int64   `json:"weekly_cap_cents"`
}

type WalletLedgerEntry struct {
	ID             int64     `json:"id"`
	UserID         int64     `json:"user_id"`
	IdempotencyKey string    `json:"idempotency_key,omitempty"`
	BizType        string    `json:"biz_type"`
	Title          string    `json:"title"`
	Detail         string    `json:"detail"`
	DeltaPaid      float64   `json:"delta_paid"`
	DeltaBonus     float64   `json:"delta_bonus"`
	DeltaFrozen    float64   `json:"delta_frozen"`
	PaidAfter      float64   `json:"paid_after"`
	BonusAfter     float64   `json:"bonus_after"`
	FrozenAfter    float64   `json:"frozen_after"`
	RefID          *int64    `json:"ref_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type MarketListing struct {
	ID              int64            `json:"id"`
	CardID          int64            `json:"card_id"`
	SellerID        int64            `json:"seller_id"`
	SellerName      string           `json:"seller_name,omitempty"`
	SKUCode         string           `json:"sku_code"`
	PriceCents      int64            `json:"price_cents"`
	Status          string           `json:"status"`
	BuyerID         *int64           `json:"buyer_id,omitempty"`
	Version         int64            `json:"version"`
	MatchedAt       *time.Time       `json:"matched_at,omitempty"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
	Title           string           `json:"title,omitempty"`
	DisplayLabel    string           `json:"display_label,omitempty"`
	CardCode        string           `json:"card_code,omitempty"`
	Theme           string           `json:"theme,omitempty"`
	TotalUnits      int64            `json:"total_units,omitempty"`
	UsedUnits       int64            `json:"used_units,omitempty"`
	MaxCoveredCost  *decimal.Decimal `json:"max_covered_cost,omitempty"`
	UsedCoveredCost decimal.Decimal  `json:"used_covered_cost"`
	ExpiresAt       *time.Time       `json:"expires_at,omitempty"`
}

type MarketBuyOrder struct {
	ID          int64     `json:"id"`
	BuyerID     int64     `json:"buyer_id"`
	BuyerName   string    `json:"buyer_name,omitempty"`
	SKUCode     string    `json:"sku_code"`
	PriceCents  int64     `json:"price_cents"`
	Qty         int       `json:"qty"`
	FilledQty   int       `json:"filled_qty"`
	FrozenCents int64     `json:"frozen_cents"`
	Status      string    `json:"status"`
	Version     int64     `json:"version"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type MarketTrade struct {
	ID         int64     `json:"id"`
	SKUCode    string    `json:"sku_code"`
	ListingID  *int64    `json:"listing_id,omitempty"`
	BuyOrderID *int64    `json:"buy_order_id,omitempty"`
	CardID     int64     `json:"card_id"`
	BuyerID    int64     `json:"buyer_id"`
	SellerID   int64     `json:"seller_id"`
	PriceCents int64     `json:"price_cents"`
	Qty        int       `json:"qty"`
	CreatedAt  time.Time `json:"created_at"`
}

type CandleBar struct {
	Time       time.Time `json:"time"`
	OpenCents  int64     `json:"o"`
	HighCents  int64     `json:"h"`
	LowCents   int64     `json:"l"`
	CloseCents int64     `json:"c"`
	Volume     int64     `json:"v"`
}

type CandleIndicatorSeries struct {
	Bars   []CandleBar `json:"bars"`
	MA5    []*float64  `json:"ma5"`
	MA10   []*float64  `json:"ma10"`
	MA20   []*float64  `json:"ma20"`
	BollUp []*float64  `json:"boll_up"`
	BollDn []*float64  `json:"boll_dn"`
	DIF    []float64   `json:"dif"`
	DEA    []float64   `json:"dea"`
	Hist   []float64   `json:"hist"`
	RSI6   []*float64  `json:"rsi6"`
	RSI12  []*float64  `json:"rsi12"`
	VolMA5 []*float64  `json:"vol_ma5"`
}

type PriceAlert struct {
	ID               int64      `json:"id"`
	UserID           int64      `json:"user_id"`
	SKUCode          string     `json:"sku_code"`
	TargetPriceCents int64      `json:"target_price_cents"`
	Direction        string     `json:"direction"` // "above" | "below"
	NotifyInApp      bool       `json:"notify_in_app"`
	NotifyEmail      bool       `json:"notify_email"`
	TriggeredAt      *time.Time `json:"triggered_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

type ReferencePricing struct {
	SKUCode            string  `json:"sku_code"`
	FloorCents         int64   `json:"floor_cents"`
	QuickSellCents     int64   `json:"quick_sell_cents"`
	BestBidCents       int64   `json:"best_bid_cents"`
	VWAP24hCents       int64   `json:"vwap_24h_cents"`
	High24hCents       int64   `json:"high_24h_cents"`
	Low24hCents        int64   `json:"low_24h_cents"`
	Volume24h          int64   `json:"volume_24h"`
	Change24hPct       float64 `json:"change_24h_pct"`
	LowPriceGuardCents int64   `json:"low_price_guard_cents"`
}

type OrderbookSnapshot struct {
	SKUCode string           `json:"sku_code"`
	Pricing ReferencePricing `json:"pricing"`
	Asks    []MarketListing  `json:"asks"`
	Bids    []MarketBuyOrder `json:"bids"`
	Trades  []MarketTrade    `json:"trades"`
}

type BatchCancelItem struct {
	ListingID  int64  `json:"listing_id"`
	CardID     int64  `json:"card_id"`
	Status     string `json:"status"` // "cancelled" | "already_matched" | "not_found"
	PriceCents int64  `json:"price_cents"`
}

type BatchCancelResult struct {
	CancelledCount int               `json:"cancelled_count"`
	MatchedCount   int               `json:"matched_count"`
	Items          []BatchCancelItem `json:"items"`
}

type SweepResult struct {
	SKUCode      string        `json:"sku_code"`
	FilledQty    int           `json:"filled_qty"`
	TotalCents   int64         `json:"total_cents"`
	Trades       []MarketTrade `json:"trades"`
	TriggeredIDs []int64       `json:"triggered_alert_ids,omitempty"`
}

type Friendship struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	FriendID   int64     `json:"friend_id"`
	FriendName string    `json:"friend_name"`
	EmailMask  string    `json:"email_mask"`
	Status     string    `json:"status"`
	Incoming   bool      `json:"incoming"`
	CreatedAt  time.Time `json:"created_at"`
}

type CardTransfer struct {
	ID         int64      `json:"id"`
	FromUserID int64      `json:"from_user_id"`
	ToUserID   int64      `json:"to_user_id"`
	FromName   string     `json:"from_name,omitempty"`
	ToName     string     `json:"to_name,omitempty"`
	CardIDs    []int64    `json:"card_ids"`
	Note       string     `json:"note"`
	Status     string     `json:"status"` // pending|accepted|rejected|revoked|expired
	ExpiresAt  time.Time  `json:"expires_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type DMMessage struct {
	ID         int64     `json:"id"`
	FromUserID int64     `json:"from_user_id"`
	ToUserID   int64     `json:"to_user_id"`
	MsgType    string    `json:"msg_type"` // text|transfer_card|listing_ref
	Body       string    `json:"body"`
	RefID      *int64    `json:"ref_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type CommunityPost struct {
	ID             int64     `json:"id"`
	AuthorID       int64     `json:"author_id"`
	AuthorName     string    `json:"author_name"`
	Category       string    `json:"category"`
	Title          string    `json:"title"`
	Content        string    `json:"content"`
	Images         []string  `json:"images"`
	ListingID      *int64    `json:"listing_id,omitempty"`
	LikesCount     int       `json:"likes_count"`
	CommentsCount  int       `json:"comments_count"`
	BookmarksCount int       `json:"bookmarks_count"`
	ViewsCount     int       `json:"views_count"`
	Liked          bool      `json:"liked"`
	Bookmarked     bool      `json:"bookmarked"`
	HotScore       float64   `json:"hot_score"`
	CreatedAt      time.Time `json:"created_at"`
}

type CommunityComment struct {
	ID         int64     `json:"id"`
	PostID     int64     `json:"post_id"`
	AuthorID   int64     `json:"author_id"`
	AuthorName string    `json:"author_name"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

type PoolNode struct {
	ID             int64     `json:"id"`
	UserID         int64     `json:"user_id"`
	Provider       string    `json:"provider"`
	CredentialMask string    `json:"credential_mask"`
	Online         bool      `json:"online"`
	LatencyMs      int       `json:"latency_ms"`
	ShareRateBps   int       `json:"share_rate_bps"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type PoolRevenueShare struct {
	ID            int64      `json:"id"`
	OwnerID       int64      `json:"owner_id"`
	CallerID      int64      `json:"caller_id"`
	NodeID        int64      `json:"node_id"`
	UsageLogID    *int64     `json:"usage_log_id,omitempty"`
	PaidCents     int64      `json:"paid_cents"`
	ShareCents    int64      `json:"share_cents"`
	RefundedCents int64      `json:"refunded_cents"`
	Status        string     `json:"status"` // frozen|settled|reversed
	SettlesAt     time.Time  `json:"settles_at"`
	SettledAt     *time.Time `json:"settled_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type WeeklyUsageRow struct {
	UsageLogID    int64
	PaidCents     int64
	RefundedCents int64
}

type WeeklyResetAllocation struct {
	UsageLogID  int64
	RefundCents int64
}

// ==================== 1. Outlier-Resistant VWAP & Reference Pricing ====================

func portalMax64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func portalMin64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func portalMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ComputeReferencePricing calculates floor, quick-sell (-1 cent), 24h high/low,
// volume, 24h % change, 70% low-price guard threshold, and outlier-filtered VWAP.
func ComputeReferencePricing(skuCode string, floorCents, bestBidCents int64, trades24h []MarketTrade) ReferencePricing {
	out := ReferencePricing{
		SKUCode:      skuCode,
		FloorCents:   floorCents,
		BestBidCents: bestBidCents,
	}
	if floorCents > 0 {
		out.QuickSellCents = portalMax64(1, floorCents-1)
		out.LowPriceGuardCents = int64(math.Round(float64(floorCents) * LowPriceGuardRatio))
	}
	if len(trades24h) == 0 {
		out.VWAP24hCents = floorCents
		out.High24hCents = floorCents
		out.Low24hCents = floorCents
		return out
	}

	sorted := append([]MarketTrade(nil), trades24h...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].CreatedAt.Before(sorted[j].CreatedAt)
	})

	// Compute mean and standard deviation for 3-sigma outlier rejection
	var sumP float64
	for _, tr := range sorted {
		sumP += float64(tr.PriceCents)
	}
	mean := sumP / float64(len(sorted))
	var varSum float64
	for _, tr := range sorted {
		d := float64(tr.PriceCents) - mean
		varSum += d * d
	}
	stdDev := math.Sqrt(varSum / float64(len(sorted)))

	var vwapNum, vwapDen int64
	highCents, lowCents := sorted[0].PriceCents, sorted[0].PriceCents
	var totalVol int64
	for _, tr := range sorted {
		qty := int64(portalMaxInt(1, tr.Qty))
		totalVol += qty
		if tr.PriceCents > highCents {
			highCents = tr.PriceCents
		}
		if tr.PriceCents < lowCents {
			lowCents = tr.PriceCents
		}
		// Reject >3σ extreme spoof outliers from VWAP (when sample size >= 5)
		if len(sorted) >= 5 && stdDev > 0 && math.Abs(float64(tr.PriceCents)-mean) > 3*stdDev {
			continue
		}
		vwapNum += tr.PriceCents * qty
		vwapDen += qty
	}

	out.High24hCents = highCents
	out.Low24hCents = lowCents
	out.Volume24h = totalVol
	if vwapDen > 0 {
		out.VWAP24hCents = int64(math.Round(float64(vwapNum) / float64(vwapDen)))
	} else {
		out.VWAP24hCents = int64(math.Round(mean))
	}
	if sorted[0].PriceCents > 0 {
		last := sorted[len(sorted)-1].PriceCents
		out.Change24hPct = math.Round((float64(last-sorted[0].PriceCents)/float64(sorted[0].PriceCents))*10000) / 100
	}
	return out
}

// CheckLowPriceGuard returns true when a manual listing price is dangerously below 70% of floor.
func CheckLowPriceGuard(priceCents, floorCents int64) bool {
	if floorCents <= 0 || priceCents <= 0 {
		return false
	}
	return float64(priceCents) < float64(floorCents)*LowPriceGuardRatio
}

// ==================== 2. OHLCV Aggregation & Technical Indicators ====================

func PeriodDuration(period string) (time.Duration, bool) {
	switch period {
	case "15m":
		return 15 * time.Minute, true
	case "1h", "1H":
		return time.Hour, true
	case "4h", "4H":
		return 4 * time.Hour, true
	case "1d", "1D":
		return 24 * time.Hour, true
	default:
		return 0, false
	}
}

func CandleBucketStart(ts time.Time, span time.Duration) time.Time {
	return ts.UTC().Truncate(span)
}

func AggregateCandles(trades []MarketTrade, period string) []CandleBar {
	span, ok := PeriodDuration(period)
	if !ok || len(trades) == 0 {
		return nil
	}
	sorted := append([]MarketTrade(nil), trades...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].CreatedAt.Before(sorted[j].CreatedAt)
	})
	bars := make([]CandleBar, 0, len(sorted))
	for _, tr := range sorted {
		bucket := CandleBucketStart(tr.CreatedAt, span)
		qty := int64(portalMaxInt(1, tr.Qty))
		if len(bars) == 0 || !bars[len(bars)-1].Time.Equal(bucket) {
			open := tr.PriceCents
			if len(bars) > 0 {
				open = bars[len(bars)-1].CloseCents
			}
			bars = append(bars, CandleBar{
				Time:       bucket,
				OpenCents:  open,
				HighCents:  portalMax64(open, tr.PriceCents),
				LowCents:   portalMin64(open, tr.PriceCents),
				CloseCents: tr.PriceCents,
				Volume:     qty,
			})
		} else {
			last := &bars[len(bars)-1]
			if tr.PriceCents > last.HighCents {
				last.HighCents = tr.PriceCents
			}
			if tr.PriceCents < last.LowCents {
				last.LowCents = tr.PriceCents
			}
			last.CloseCents = tr.PriceCents
			last.Volume += qty
		}
	}
	return bars
}

func calcSMAFloat(vals []float64, n int) []*float64 {
	out := make([]*float64, len(vals))
	var acc float64
	for i, v := range vals {
		acc += v
		if i >= n {
			acc -= vals[i-n]
		}
		if i >= n-1 {
			avg := acc / float64(n)
			out[i] = &avg
		}
	}
	return out
}

func calcEMAFloat(vals []float64, n int) []float64 {
	out := make([]float64, len(vals))
	if len(vals) == 0 {
		return out
	}
	k := 2.0 / float64(n+1)
	prev := vals[0]
	for i, v := range vals {
		if i == 0 {
			prev = v
		} else {
			prev = v*k + prev*(1-k)
		}
		out[i] = prev
	}
	return out
}

func calcRSIFloat(vals []float64, n int) []*float64 {
	out := make([]*float64, len(vals))
	if len(vals) <= n {
		return out
	}
	var avgGain, avgLoss float64
	for i := 1; i < len(vals); i++ {
		diff := vals[i] - vals[i-1]
		gain, loss := 0.0, 0.0
		if diff > 0 {
			gain = diff
		} else {
			loss = -diff
		}
		if i <= n {
			avgGain += gain / float64(n)
			avgLoss += loss / float64(n)
			if i == n {
				r := 100.0
				if avgLoss > 0 {
					r = 100.0 - 100.0/(1.0+avgGain/avgLoss)
				}
				out[i] = &r
			}
		} else {
			avgGain = (avgGain*float64(n-1) + gain) / float64(n)
			avgLoss = (avgLoss*float64(n-1) + loss) / float64(n)
			r := 100.0
			if avgLoss > 0 {
				r = 100.0 - 100.0/(1.0+avgGain/avgLoss)
			}
			out[i] = &r
		}
	}
	return out
}

func ComputeCandleIndicators(bars []CandleBar) CandleIndicatorSeries {
	closes := make([]float64, len(bars))
	vols := make([]float64, len(bars))
	for i, b := range bars {
		closes[i] = float64(b.CloseCents)
		vols[i] = float64(b.Volume)
	}

	ma5 := calcSMAFloat(closes, 5)
	ma10 := calcSMAFloat(closes, 10)
	ma20 := calcSMAFloat(closes, 20)
	volMA5 := calcSMAFloat(vols, 5)

	bollUp := make([]*float64, len(bars))
	bollDn := make([]*float64, len(bars))
	for i := range closes {
		if ma20[i] == nil {
			continue
		}
		mid := *ma20[i]
		var variance float64
		for j := i - 19; j <= i; j++ {
			d := closes[j] - mid
			variance += d * d
		}
		sd := math.Sqrt(variance / 20.0)
		up := mid + 2*sd
		dn := mid - 2*sd
		bollUp[i] = &up
		bollDn[i] = &dn
	}

	ema12 := calcEMAFloat(closes, 12)
	ema26 := calcEMAFloat(closes, 26)
	dif := make([]float64, len(bars))
	for i := range closes {
		dif[i] = ema12[i] - ema26[i]
	}
	dea := calcEMAFloat(dif, 9)
	hist := make([]float64, len(bars))
	for i := range closes {
		hist[i] = (dif[i] - dea[i]) * 2
	}

	return CandleIndicatorSeries{
		Bars:   bars,
		MA5:    ma5,
		MA10:   ma10,
		MA20:   ma20,
		BollUp: bollUp,
		BollDn: bollDn,
		DIF:    dif,
		DEA:    dea,
		Hist:   hist,
		RSI6:   calcRSIFloat(closes, 6),
		RSI12:  calcRSIFloat(closes, 12),
		VolMA5: volMA5,
	}
}

// ==================== 3. Weekly Reset Rebate Allocation ====================

// PlanWeeklyResetAllocation deterministically allocates up to capCents across
// eligible paid usage logs without double-refunding previously covered amounts.
func PlanWeeklyResetAllocation(usages []WeeklyUsageRow, capCents int64) ([]WeeklyResetAllocation, int64) {
	if capCents <= 0 {
		return nil, 0
	}
	remaining := capCents
	allocs := make([]WeeklyResetAllocation, 0)
	var total int64
	for _, u := range usages {
		if remaining <= 0 {
			break
		}
		avail := u.PaidCents - u.RefundedCents
		if avail <= 0 {
			continue
		}
		take := portalMin64(avail, remaining)
		allocs = append(allocs, WeeklyResetAllocation{
			UsageLogID:  u.UsageLogID,
			RefundCents: take,
		})
		remaining -= take
		total += take
	}
	return allocs, total
}

// ==================== 4. Community Hot Score & Pool Share Math ====================

// ComputeHotScore ranks community posts with gravity time-decay.
func ComputeHotScore(likes, comments, bookmarks, views int, ageHours float64) float64 {
	if ageHours < 0 {
		ageHours = 0
	}
	engagement := float64(likes)*2.0 + float64(comments)*3.0 + float64(bookmarks)*2.0 + float64(views)*0.1 + 1.0
	return engagement / math.Pow(ageHours+2.0, 1.5)
}

// ComputePoolShareCents enforces anti-self-farming (caller != owner) and basis-point rounding.
func ComputePoolShareCents(ownerID, callerID, paidCents int64, rateBps int) (int64, error) {
	if ownerID <= 0 || callerID <= 0 || paidCents <= 0 || rateBps < 0 || rateBps > 5000 {
		return 0, ErrPortalInvalidInput
	}
	if ownerID == callerID {
		return 0, ErrPortalSelfAction
	}
	rate := int64(rateBps)
	share := paidCents/10000*rate + (paidCents%10000*rate+5000)/10000
	return share, nil
}

// EvaluateTriggeredAlerts returns active alerts crossed by newPriceCents.
func EvaluateTriggeredAlerts(alerts []PriceAlert, newPriceCents int64) []PriceAlert {
	if newPriceCents <= 0 {
		return nil
	}
	triggered := make([]PriceAlert, 0)
	for _, a := range alerts {
		if a.TriggeredAt != nil {
			continue
		}
		if a.Direction == "above" && newPriceCents >= a.TargetPriceCents {
			triggered = append(triggered, a)
		} else if a.Direction == "below" && newPriceCents <= a.TargetPriceCents {
			triggered = append(triggered, a)
		}
	}
	return triggered
}
