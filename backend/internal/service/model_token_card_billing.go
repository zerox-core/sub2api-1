package service

import (
	"context"
	"github.com/shopspring/decimal"
	"strings"
)

const (
	BillingStatusSettled          = "settled"
	BillingStatusFailed           = "failed"
	BillingStatusPendingReconcile = "pending_reconcile"
)

// Keep the actual pricing inputs common to admission and settlement. An
// upstream response-model override can only be known during settlement.
func (s *GatewayService) effectiveBillingModel(ctx context.Context, key *APIKey, fields ChannelUsageFields, model, upstream string) string {
	concrete := forwardResultBillingModel(model, upstream)
	chosen := concrete
	if fields.BillingModelSource == BillingModelSourceChannelMapped && fields.ChannelMappedModel != "" {
		chosen = fields.ChannelMappedModel
	}
	if fields.BillingModelSource == BillingModelSourceRequested && fields.OriginalModel != "" {
		chosen = fields.OriginalModel
	}
	if key.Group != nil && key.Group.Platform == PlatformComposite {
		chosen = s.compositeBillableModel(ctx, key, chosen, concrete)
	}
	return s.billableModelWithFallback(ctx, key, chosen, upstream, model)
}

func (s *GatewayService) RewardBillingModel(ctx context.Context, key *APIKey, account *Account, fields ChannelUsageFields, forward, dispatch string) string {
	model := s.effectiveBillingModel(ctx, key, fields, forward, account.GetMappedModel(forward))
	if price := s.resolveChannelPricing(ctx, model, key); price != nil && price.Mode != "" && price.Mode != BillingModeToken {
		return ""
	}
	return model
}

func (s *OpenAIGatewayService) effectiveBillingCandidates(ctx context.Context, account *Account, key *APIKey, fields ChannelUsageFields, model, upstream, billing string) []string {
	chosen := forwardResultBillingModel(model, upstream)
	if billing != "" {
		chosen = strings.TrimSpace(billing)
	}
	if fields.BillingModelSource == BillingModelSourceChannelMapped && fields.ChannelMappedModel != "" && fields.ChannelMappedModel != fields.OriginalModel {
		chosen = fields.ChannelMappedModel
	}
	if fields.BillingModelSource == BillingModelSourceRequested && fields.OriginalModel != "" {
		chosen = fields.OriginalModel
	}
	return s.filterCNProviderBillingModelCandidates(ctx, account, key, usageBillingModelCandidates(chosen, billing, fields.ChannelMappedModel, fields.OriginalModel, upstream, model))
}

func (s *OpenAIGatewayService) RewardBillingModel(ctx context.Context, key *APIKey, account *Account, fields ChannelUsageFields, forward, dispatch string) string {
	billing, upstream := resolveOpenAIForwardMappedModels(account, forward, false)
	if dispatch != "" {
		billing = resolveOpenAIForwardModel(account, forward, dispatch)
	}
	candidates := s.effectiveBillingCandidates(ctx, account, key, fields, forward, upstream, billing)
	for _, model := range candidates {
		if price := s.resolveOpenAIChannelPricing(ctx, model, key); price != nil {
			if price.Mode != "" && price.Mode != BillingModeToken {
				return ""
			}
			return model
		}
		if s.billingService != nil {
			if _, err := s.billingService.GetModelPricing(model); err == nil {
				return model
			}
		}
	}
	return firstUsageBillingModel(candidates)
}

// Price each bucket using the actual tariff breakdown, including long context,
// tier and group adjustments. Search and media charges remain payable.
type ModelTokenCardPrices struct {
	Input, Output, Creation, Read float64
	ExcludedCost                  float64
}

func modelTokenCardPrices(cost *CostBreakdown, searches int, multiplier float64, billing *BillingService, key *APIKey) ModelTokenCardPrices {
	if cost == nil {
		return ModelTokenCardPrices{}
	}
	p := ModelTokenCardPrices{Input: cost.InputCost, Output: cost.OutputCost, Creation: cost.CacheCreationCost, Read: cost.CacheReadCost}
	if searches > 0 {
		if search := billing.CalculateSearchCost(searches, groupSearchPricePer1kFromAPIKey(key), multiplier); search != nil {
			p.ExcludedCost = QuantizeUsageBillingAmount(search.ActualCost)
		}
	}
	if cost.ImageInputCost > 0 || cost.ImageOutputCost > 0 {
		p.ExcludedCost = QuantizeUsageBillingAmount(cost.ActualCost)
	}
	return p
}

func (c *UsageBillingCommand) RewardUnits() int64 {
	if c.GrossActualCost <= 0 || c.RewardPrices.ExcludedCost >= c.GrossActualCost || c.ImageCount > 0 || c.MediaType != "" {
		return 0
	}
	return ComputeTokenUnits(int64(c.InputTokens), int64(c.OutputTokens), int64(c.CacheCreationTokens), int64(c.CacheReadTokens))
}

// Allocate in input/output/cache-write/cache-read order. Round cumulative
// amounts, then difference them so a multi-card split never loses a cent.
func (c *UsageBillingCommand) RewardCost(units int64) float64 {
	return c.RewardCostDecimal(units).InexactFloat64()
}

// RewardCostDecimal is the exact cumulative F(u) curve used by admission and
// settlement. The float64 method remains for legacy callers and JSON DTOs.
func (c *UsageBillingCommand) RewardCostDecimal(units int64) decimal.Decimal {
	total := c.RewardUnits()
	if total <= 0 || units <= 0 {
		return decimal.Zero
	}
	p := c.RewardPrices
	eligible := decimal.NewFromFloat(c.GrossActualCost).Sub(decimal.NewFromFloat(p.ExcludedCost))
	if units >= total {
		return eligible.Round(UsageBillingMonetaryScale)
	}
	priced, covered := decimal.Zero, decimal.Zero
	left := units
	for _, b := range []struct {
		units int64
		cost  float64
	}{
		{ComputeTokenUnits(int64(c.InputTokens), 0, 0, 0), p.Input},
		{ComputeTokenUnits(0, int64(c.OutputTokens), 0, 0), p.Output},
		{ComputeTokenUnits(0, 0, int64(c.CacheCreationTokens), 0), p.Creation},
		{ComputeTokenUnits(0, 0, 0, int64(c.CacheReadTokens)), p.Read},
	} {
		if b.units <= 0 {
			continue
		}
		take := min(left, b.units)
		left -= take
		price := decimal.NewFromFloat(b.cost)
		priced = priced.Add(price)
		covered = covered.Add(price.Mul(decimal.NewFromInt(take)).DivRound(decimal.NewFromInt(b.units), 24))
	}
	if priced.IsZero() {
		covered = decimal.NewFromInt(units)
		priced = decimal.NewFromInt(total)
	}
	return eligible.Mul(covered).DivRound(priced, UsageBillingMonetaryScale)
}

func (log *UsageLog) SetRewardSettlement(result *UsageBillingApplyResult) {
	log.BillingStatus = BillingStatusSettled
	log.RewardCoveredCost = result.RewardCoveredCost
	log.RewardUnitsUsed = result.RewardUnitsUsed
	log.ActualCost = result.SubscriptionCharged + result.BalanceCharged
}
