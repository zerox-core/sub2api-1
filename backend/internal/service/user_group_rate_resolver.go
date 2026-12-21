package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	gocache "github.com/patrickmn/go-cache"
	"golang.org/x/sync/singleflight"
)

type userRateDiscountReader interface {
	GetActiveRateDiscount(ctx context.Context, userID int64) (float64, *time.Time, error)
}

type cachedRateDiscount struct {
	multiplier float64
	expiresAt  time.Time
}

type userGroupRateResolver struct {
	repo         UserGroupRateRepository
	cache        *gocache.Cache
	cacheTTL     time.Duration
	sf           *singleflight.Group
	logComponent string
}

func newUserGroupRateResolver(repo UserGroupRateRepository, cache *gocache.Cache, cacheTTL time.Duration, sf *singleflight.Group, logComponent string) *userGroupRateResolver {
	if cacheTTL <= 0 {
		cacheTTL = defaultUserGroupRateCacheTTL
	}
	if cache == nil {
		cache = gocache.New(cacheTTL, time.Minute)
	}
	if logComponent == "" {
		logComponent = "service.gateway"
	}
	if sf == nil {
		sf = &singleflight.Group{}
	}

	return &userGroupRateResolver{
		repo:         repo,
		cache:        cache,
		cacheTTL:     cacheTTL,
		sf:           sf,
		logComponent: logComponent,
	}
}

func (r *userGroupRateResolver) Resolve(ctx context.Context, userID, groupID int64, groupDefaultMultiplier float64) float64 {
	if r == nil || userID <= 0 || groupID <= 0 {
		return groupDefaultMultiplier
	}

	base := r.resolveBaseMultiplier(ctx, userID, groupID, groupDefaultMultiplier)
	discount := r.resolveActiveDiscount(ctx, userID)
	if discount > 0 && discount < 1 {
		return base * discount
	}
	return base
}

func (r *userGroupRateResolver) resolveBaseMultiplier(ctx context.Context, userID, groupID int64, groupDefaultMultiplier float64) float64 {
	key := fmt.Sprintf("%d:%d", userID, groupID)
	if r.cache != nil {
		if cached, ok := r.cache.Get(key); ok {
			if multiplier, castOK := cached.(float64); castOK {
				userGroupRateCacheHitTotal.Add(1)
				return multiplier
			}
		}
	}
	if r.repo == nil {
		return groupDefaultMultiplier
	}
	userGroupRateCacheMissTotal.Add(1)

	value, err, shared := r.sf.Do(key, func() (any, error) {
		if r.cache != nil {
			if cached, ok := r.cache.Get(key); ok {
				if multiplier, castOK := cached.(float64); castOK {
					userGroupRateCacheHitTotal.Add(1)
					return multiplier, nil
				}
			}
		}

		userGroupRateCacheLoadTotal.Add(1)
		userRate, repoErr := r.repo.GetByUserAndGroup(ctx, userID, groupID)
		if repoErr != nil {
			return nil, repoErr
		}

		multiplier := groupDefaultMultiplier
		if userRate != nil {
			multiplier = *userRate
		}
		if r.cache != nil {
			r.cache.Set(key, multiplier, r.cacheTTL)
		}
		return multiplier, nil
	})
	if shared {
		userGroupRateCacheSFSharedTotal.Add(1)
	}
	if err != nil {
		userGroupRateCacheFallbackTotal.Add(1)
		logger.LegacyPrintf(r.logComponent, "get user group rate failed, fallback to group default: user=%d group=%d err=%v", userID, groupID, err)
		return groupDefaultMultiplier
	}

	multiplier, ok := value.(float64)
	if !ok {
		userGroupRateCacheFallbackTotal.Add(1)
		return groupDefaultMultiplier
	}
	return multiplier
}

func (r *userGroupRateResolver) resolveActiveDiscount(ctx context.Context, userID int64) float64 {
	if r == nil || r.repo == nil || userID <= 0 {
		return 1.0
	}
	reader, ok := r.repo.(userRateDiscountReader)
	if !ok {
		return 1.0
	}

	cacheKey := fmt.Sprintf("disc:%d", userID)
	now := time.Now()
	if r.cache != nil {
		if cached, found := r.cache.Get(cacheKey); found {
			if entry, castOK := cached.(cachedRateDiscount); castOK {
				if entry.expiresAt.IsZero() || !now.Before(entry.expiresAt) {
					return 1.0
				}
				return entry.multiplier
			}
		}
	}

	val, err, _ := r.sf.Do(cacheKey, func() (any, error) {
		m, exp, repoErr := reader.GetActiveRateDiscount(ctx, userID)
		if repoErr != nil {
			return nil, repoErr
		}
		entry := cachedRateDiscount{multiplier: 1.0}
		ttl := r.cacheTTL
		if ttl > 15*time.Second {
			ttl = 15 * time.Second
		}
		if m > 0 && m < 1 && exp != nil && exp.After(time.Now()) {
			entry = cachedRateDiscount{multiplier: m, expiresAt: *exp}
			rem := time.Until(*exp)
			if rem < r.cacheTTL {
				ttl = rem
			} else {
				ttl = r.cacheTTL
			}
			if ttl < time.Second {
				ttl = time.Second
			}
		}
		if r.cache != nil {
			r.cache.Set(cacheKey, entry, ttl)
		}
		return entry, nil
	})
	if err != nil {
		return 1.0
	}
	if entry, ok := val.(cachedRateDiscount); ok && !entry.expiresAt.IsZero() && time.Now().Before(entry.expiresAt) {
		return entry.multiplier
	}
	return 1.0
}
