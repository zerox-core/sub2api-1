package service

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// GachaDrawCostCents is the fixed paid-balance cost per draw ($0.25).
	GachaDrawCostCents int64 = 25
)

type MarketBroadcast struct {
	ID              int64            `json:"id"`
	EventType       string           `json:"event_type"` // admin_grant | gacha_draw
	CardID          int64            `json:"card_id"`
	CardCode        string           `json:"card_code"`
	SKUCode         string           `json:"sku_code"`
	Title           string           `json:"title"`
	DisplayLabel    string           `json:"display_label"`
	Theme           string           `json:"theme"`
	TotalUnits      int64            `json:"total_units"`
	MaxCoveredCost  *decimal.Decimal `json:"max_covered_cost,omitempty"`
	UsedCoveredCost decimal.Decimal  `json:"used_covered_cost"`
	ActorName       string           `json:"actor_name"`
	RecipientName   string           `json:"recipient_name"`
	CreatedAt       time.Time        `json:"created_at"`
}

type CardProvenanceEvent struct {
	EventType  string    `json:"event_type"` // issued | listed | traded | activated
	Actor      string    `json:"actor"`
	Target     string    `json:"target,omitempty"`
	PriceCents int64     `json:"price_cents,omitempty"`
	Detail     string    `json:"detail"`
	CreatedAt  time.Time `json:"created_at"`
}

type CardProvenance struct {
	CardID          int64                 `json:"card_id"`
	CardCode        string                `json:"card_code"`
	SKUCode         string                `json:"sku_code"`
	Title           string                `json:"title"`
	DisplayLabel    string                `json:"display_label"`
	Theme           string                `json:"theme"`
	TotalUnits      int64                 `json:"total_units"`
	MaxCoveredCost  *decimal.Decimal      `json:"max_covered_cost,omitempty"`
	UsedCoveredCost decimal.Decimal       `json:"used_covered_cost"`
	Status          string                `json:"status"`
	Source          string                `json:"source"`
	IssuerName      string                `json:"issuer_name"`
	RecipientName   string                `json:"recipient_name"`
	ExpiresAt       *time.Time            `json:"expires_at,omitempty"`
	CreatedAt       time.Time             `json:"created_at"`
	Events          []CardProvenanceEvent `json:"events"`
}

type GachaPoolEntry struct {
	Tier           string `json:"tier"` // common | rare | epic | legendary
	TierLabel      string `json:"tier_label"`
	Weight         int    `json:"weight"`
	ProbabilityPct int    `json:"probability_pct"`
	SKUCode        string `json:"sku_code"`
	Title          string `json:"title"`
	DisplayLabel   string `json:"display_label"`
	TotalUnits     int64  `json:"total_units"` // reward units (10 units = 1 eToken)
}

type GachaPoolInfo struct {
	CostCents int64            `json:"cost_cents"`
	Entries   []GachaPoolEntry `json:"entries"`
	Themes    []string         `json:"themes"`
}

type GachaDrawResult struct {
	CardID          int64            `json:"card_id"`
	CardCode        string           `json:"card_code"`
	SKUCode         string           `json:"sku_code"`
	Title           string           `json:"title"`
	DisplayLabel    string           `json:"display_label"`
	Theme           string           `json:"theme"`
	TotalUnits      int64            `json:"total_units"`
	MaxCoveredCost  *decimal.Decimal `json:"max_covered_cost,omitempty"`
	UsedCoveredCost decimal.Decimal  `json:"used_covered_cost"`
	Tier            string           `json:"tier"`
	TierLabel       string           `json:"tier_label"`
	CostCents       int64            `json:"cost_cents"`
	PaidAfter       float64          `json:"paid_after"`
	CreatedAt       time.Time        `json:"created_at"`
}

var gachaMaterialThemes = []string{
	"holo-prism",
	"obsidian-gold",
	"cyber-cyan",
	"aurora-nebula",
	"crimson-velvet",
	"emerald-jade",
	"rose-titanium",
	"royal-sapphire",
}

var gachaChineseWords = []string{
	"星河", "零号", "极光", "晨光", "追风", "流云", "破晓", "幻影", "清风", "玄铁",
	"赤焰", "沧溟", "凌霄", "听雨", "青岚", "霜华", "归墟", "天枢", "玉衡", "开阳",
}

var gachaAlphaWords = []string{
	"NOVA", "APEX", "LUNA", "ZERO", "ECHO", "VEX", "KAI", "LUX", "ORB", "ZEN",
}

func DefaultGachaPool() GachaPoolInfo {
	entries := []GachaPoolEntry{
		{
			Tier:           "common",
			TierLabel:      "普通",
			Weight:         55,
			ProbabilityPct: 55,
			SKUCode:        "GPT-6-LUNA-100K",
			Title:          "GPT-6 Luna 轻量卡 100K",
			DisplayLabel:   "gpt-6-luna",
			TotalUnits:     1000000, // 100,000 eToken
		},
		{
			Tier:           "rare",
			TierLabel:      "稀有",
			Weight:         28,
			ProbabilityPct: 28,
			SKUCode:        "GPT-6-LUNA-200K",
			Title:          "GPT-6 Luna 畅用卡 200K",
			DisplayLabel:   "gpt-6-luna",
			TotalUnits:     2000000, // 200,000 eToken
		},
		{
			Tier:           "epic",
			TierLabel:      "史诗",
			Weight:         12,
			ProbabilityPct: 12,
			SKUCode:        "GPT-6-LUNA-500K",
			Title:          "GPT-6 Luna 进阶卡 500K",
			DisplayLabel:   "gpt-6-luna",
			TotalUnits:     5000000, // 500,000 eToken
		},
		{
			Tier:           "legendary",
			TierLabel:      "传说",
			Weight:         5,
			ProbabilityPct: 5,
			SKUCode:        "GPT-6-LUNA-1M",
			Title:          "GPT-6 Luna 典藏卡 1M",
			DisplayLabel:   "gpt-6-luna",
			TotalUnits:     10000000, // 1,000,000 eToken
		},
	}
	return GachaPoolInfo{
		CostCents: GachaDrawCostCents,
		Entries:   entries,
		Themes:    append([]string(nil), gachaMaterialThemes...),
	}
}

func cryptoRandInt(max int) int {
	if max <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return int(time.Now().UnixNano() % int64(max))
	}
	return int(n.Int64())
}

func pickGachaEntry(pool GachaPoolInfo) GachaPoolEntry {
	total := 0
	for _, e := range pool.Entries {
		total += e.Weight
	}
	r := cryptoRandInt(total)
	acc := 0
	for _, e := range pool.Entries {
		acc += e.Weight
		if r < acc {
			return e
		}
	}
	return pool.Entries[0]
}

func pickGachaTheme() string {
	return gachaMaterialThemes[cryptoRandInt(len(gachaMaterialThemes))]
}

// GenerateGachaCardCode produces diverse custom card IDs:
// pure numeric, pure alpha, Chinese + number/word, or mixed code.
func GenerateGachaCardCode() string {
	mode := cryptoRandInt(4)
	switch mode {
	case 0:
		// Pure numeric (5-6 digits)
		return fmt.Sprintf("%05d", cryptoRandInt(90000)+10000)
	case 1:
		// Pure English (alpha + short letters)
		w := gachaAlphaWords[cryptoRandInt(len(gachaAlphaWords))]
		letters := "ABCDEFGHJKLMNPQRSTUVWXYZ"
		return fmt.Sprintf("%s%c%c", w, letters[cryptoRandInt(len(letters))], letters[cryptoRandInt(len(letters))])
	case 2:
		// Chinese
		w := gachaChineseWords[cryptoRandInt(len(gachaChineseWords))]
		if cryptoRandInt(2) == 0 {
			return w
		}
		return fmt.Sprintf("%s%02d", w, cryptoRandInt(99)+1)
	default:
		// Mixed
		w := gachaAlphaWords[cryptoRandInt(len(gachaAlphaWords))]
		return fmt.Sprintf("%s-%03d", w, cryptoRandInt(900)+100)
	}
}

func MaskPublicIdentity(name, email string, userID int64) string {
	s := strings.TrimSpace(name)
	if s != "" {
		runes := []rune(s)
		if len(runes) <= 2 {
			return string(runes[0]) + "*"
		}
		return string(runes[0]) + "***" + string(runes[len(runes)-1])
	}
	e := strings.TrimSpace(email)
	if e != "" {
		if at := strings.IndexByte(e, '@'); at > 0 {
			local := []rune(e[:at])
			return string(local[0]) + "***"
		}
	}
	if userID > 0 {
		return fmt.Sprintf("用户#%d", userID)
	}
	return "系统"
}
