package service

import (
	"math"
	"sync"
	"testing"
	"time"
)

func TestPortalReferencePricingAndLowPriceGuard(t *testing.T) {
	now := time.Now().UTC()
	// 9 normal trades around $10.00 (1000 cents) + 1 extreme wash-trade spoof at $99.00 (9900 cents)
	trades := []MarketTrade{
		{PriceCents: 980, Qty: 1, CreatedAt: now.Add(-10 * time.Hour)},
		{PriceCents: 1000, Qty: 2, CreatedAt: now.Add(-9 * time.Hour)},
		{PriceCents: 1010, Qty: 1, CreatedAt: now.Add(-8 * time.Hour)},
		{PriceCents: 990, Qty: 2, CreatedAt: now.Add(-7 * time.Hour)},
		{PriceCents: 1005, Qty: 1, CreatedAt: now.Add(-6 * time.Hour)},
		{PriceCents: 1020, Qty: 1, CreatedAt: now.Add(-5 * time.Hour)},
		{PriceCents: 995, Qty: 2, CreatedAt: now.Add(-4 * time.Hour)},
		{PriceCents: 1000, Qty: 1, CreatedAt: now.Add(-3 * time.Hour)},
		{PriceCents: 1015, Qty: 1, CreatedAt: now.Add(-2 * time.Hour)},
		{PriceCents: 9900, Qty: 1, CreatedAt: now.Add(-90 * time.Minute)}, // >3σ spoof
		{PriceCents: 1020, Qty: 2, CreatedAt: now.Add(-1 * time.Hour)},
	}

	p := ComputeReferencePricing("claude-sonnet-1m", 1000, 985, trades)
	if p.QuickSellCents != 999 {
		t.Fatalf("expected quick_sell_cents=999, got %d", p.QuickSellCents)
	}
	if p.LowPriceGuardCents != 700 {
		t.Fatalf("expected low_price_guard_cents=700, got %d", p.LowPriceGuardCents)
	}
	// Outlier $99.00 must be rejected so VWAP stays right around $10.00 (980..1030)
	if p.VWAP24hCents < 980 || p.VWAP24hCents > 1030 {
		t.Fatalf("expected outlier-filtered VWAP near 1000, got %d", p.VWAP24hCents)
	}
	if !CheckLowPriceGuard(699, 1000) {
		t.Fatal("expected 699 < 70% of 1000 to trigger low price guard")
	}
	if CheckLowPriceGuard(700, 1000) {
		t.Fatal("expected 700 == 70% of 1000 NOT to trigger low price guard")
	}
}

func TestPortalOHLCVAndIndicators(t *testing.T) {
	base := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	trades := make([]MarketTrade, 0, 30)
	for i := 0; i < 30; i++ {
		price := int64(1000 + i*10 + (i%3)*5)
		trades = append(trades, MarketTrade{
			PriceCents: price,
			Qty:        1 + (i % 4),
			CreatedAt:  base.Add(time.Duration(i) * time.Hour),
		})
	}
	bars := AggregateCandles(trades, "1h")
	if len(bars) != 30 {
		t.Fatalf("expected 30 hourly bars, got %d", len(bars))
	}
	series := ComputeCandleIndicators(bars)
	if series.MA5[4] == nil || series.MA5[3] != nil {
		t.Fatal("MA5 warm-up boundary mismatch")
	}
	if series.MA20[19] == nil || series.BollUp[19] == nil || series.BollDn[19] == nil {
		t.Fatal("MA20/BOLL warm-up boundary mismatch")
	}
	if *series.BollUp[29] <= *series.MA20[29] || *series.BollDn[29] >= *series.MA20[29] {
		t.Fatal("BOLL bands should bracket MA20")
	}
	if series.RSI6[6] == nil || *series.RSI6[6] < 50 || *series.RSI6[6] > 100 {
		t.Fatalf("expected bullish RSI6 in [50,100], got %v", series.RSI6[6])
	}
	if len(series.DIF) != 30 || len(series.DEA) != 30 || len(series.Hist) != 30 {
		t.Fatal("MACD series length mismatch")
	}
}

func TestPortalWeeklyResetAllocation(t *testing.T) {
	rows := []WeeklyUsageRow{
		{UsageLogID: 1, PaidCents: 2000, RefundedCents: 2000}, // already fully refunded
		{UsageLogID: 2, PaidCents: 3000, RefundedCents: 500},  // 2500 remaining
		{UsageLogID: 3, PaidCents: 4000, RefundedCents: 0},    // should only take 2500 to hit $50 cap
		{UsageLogID: 4, PaidCents: 1000, RefundedCents: 0},    // untouched
	}
	allocs, total := PlanWeeklyResetAllocation(rows, WeeklyResetCapCents)
	if total != 5000 {
		t.Fatalf("expected total=5000, got %d", total)
	}
	if len(allocs) != 2 || allocs[0].UsageLogID != 2 || allocs[0].RefundCents != 2500 ||
		allocs[1].UsageLogID != 3 || allocs[1].RefundCents != 2500 {
		t.Fatalf("unexpected allocations: %+v", allocs)
	}
}

func TestPortalCommunityHotScoreAndPoolShareGuard(t *testing.T) {
	fresh := ComputeHotScore(10, 5, 4, 100, 1.0)
	stale := ComputeHotScore(10, 5, 4, 100, 48.0)
	if fresh <= stale || math.IsNaN(fresh) {
		t.Fatalf("expected fresher post to rank higher: fresh=%f stale=%f", fresh, stale)
	}

	if _, err := ComputePoolShareCents(1001, 1001, 1000, DefaultPoolShareRateBps); err != ErrPortalSelfAction {
		t.Fatalf("expected ErrPortalSelfAction for self-farming, got %v", err)
	}
	share, err := ComputePoolShareCents(1001, 1002, 1250, DefaultPoolShareRateBps)
	if err != nil || share != 250 {
		t.Fatalf("expected 20%% of 1250 = 250, got %d (err=%v)", share, err)
	}
}

func TestPortalPriceAlertEvaluation(t *testing.T) {
	now := time.Now().UTC()
	alerts := []PriceAlert{
		{ID: 1, TargetPriceCents: 900, Direction: "below"},
		{ID: 2, TargetPriceCents: 1100, Direction: "above"},
		{ID: 3, TargetPriceCents: 950, Direction: "below", TriggeredAt: &now},
	}
	hit := EvaluateTriggeredAlerts(alerts, 880)
	if len(hit) != 1 || hit[0].ID != 1 {
		t.Fatalf("expected only alert #1 to trigger, got %+v", hit)
	}
}

// ==================== 50-Goroutine Concurrent Delist vs SweepBuy Stress Test ====================

type concurrentMarketSim struct {
	mu       sync.Mutex
	listings map[int64]*MarketListing
	cards    map[int64]string // cardID -> status ("listed" | "sealed")
	owners   map[int64]int64  // cardID -> ownerUserID
}

func newConcurrentMarketSim(sellerID int64, count int) *concurrentMarketSim {
	sim := &concurrentMarketSim{
		listings: make(map[int64]*MarketListing, count),
		cards:    make(map[int64]string, count),
		owners:   make(map[int64]int64, count),
	}
	for i := 1; i <= count; i++ {
		id := int64(i)
		sim.listings[id] = &MarketListing{
			ID:         id,
			CardID:     1000 + id,
			SellerID:   sellerID,
			SKUCode:    "claude-sonnet-1m",
			PriceCents: 1000,
			Status:     "active",
		}
		sim.cards[1000+id] = "listed"
		sim.owners[1000+id] = sellerID
	}
	return sim
}

func (s *concurrentMarketSim) batchCancel(sellerID int64, ids []int64) BatchCancelResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := BatchCancelResult{}
	for _, id := range ids {
		l, ok := s.listings[id]
		if !ok || l.SellerID != sellerID {
			res.Items = append(res.Items, BatchCancelItem{ListingID: id, Status: "not_found"})
			continue
		}
		if l.Status == "active" {
			l.Status = "cancelled"
			s.cards[l.CardID] = "sealed"
			res.CancelledCount++
			res.Items = append(res.Items, BatchCancelItem{ListingID: id, CardID: l.CardID, Status: "cancelled", PriceCents: l.PriceCents})
		} else {
			res.MatchedCount++
			res.Items = append(res.Items, BatchCancelItem{ListingID: id, CardID: l.CardID, Status: "already_matched", PriceCents: l.PriceCents})
		}
	}
	return res
}

func (s *concurrentMarketSim) sweepBuyOne(buyerID int64, listingID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.listings[listingID]
	if !ok || l.Status != "active" || l.SellerID == buyerID {
		return false
	}
	l.Status = "matched"
	b := buyerID
	l.BuyerID = &b
	s.cards[l.CardID] = "sealed"
	s.owners[l.CardID] = buyerID
	return true
}

func TestPortalConcurrentCancelVsSweepBuyRace(t *testing.T) {
	const totalListings = 40
	const sellerID int64 = 1001
	sim := newConcurrentMarketSim(sellerID, totalListings)

	var (
		wg            sync.WaitGroup
		buyWins       int64
		cancelWins    int64
		cancelMatched int64
		mu            sync.Mutex
	)

	// 40 concurrent buyers racing to sweep each listing + 10 concurrent seller batch-cancel workers
	for i := 1; i <= totalListings; i++ {
		listingID := int64(i)
		buyerID := int64(2000 + i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if sim.sweepBuyOne(buyerID, listingID) {
				mu.Lock()
				buyWins++
				mu.Unlock()
			}
		}()
	}

	// 10 seller cancel goroutines each cancelling a 4-listing slice simultaneously
	for g := 0; g < 10; g++ {
		start := int64(g*4 + 1)
		slice := []int64{start, start + 1, start + 2, start + 3}
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := sim.batchCancel(sellerID, slice)
			mu.Lock()
			cancelWins += int64(res.CancelledCount)
			cancelMatched += int64(res.MatchedCount)
			mu.Unlock()
		}()
	}

	wg.Wait()

	if buyWins+cancelWins != totalListings {
		t.Fatalf("conservation violated: buyWins(%d) + cancelWins(%d) != %d", buyWins, cancelWins, totalListings)
	}
	if cancelMatched != buyWins {
		t.Fatalf("partial-success reporting mismatch: cancelMatched(%d) != buyWins(%d)", cancelMatched, buyWins)
	}
	for id, l := range sim.listings {
		if l.Status != "matched" && l.Status != "cancelled" {
			t.Fatalf("listing #%d left in unexpected status %s", id, l.Status)
		}
		if sim.cards[l.CardID] != "sealed" {
			t.Fatalf("card #%d should be unlocked back to sealed, got %s", l.CardID, sim.cards[l.CardID])
		}
		if l.Status == "matched" && sim.owners[l.CardID] == sellerID {
			t.Fatalf("matched card #%d still owned by seller", l.CardID)
		}
		if l.Status == "cancelled" && sim.owners[l.CardID] != sellerID {
			t.Fatalf("cancelled card #%d lost seller ownership", l.CardID)
		}
	}
}
