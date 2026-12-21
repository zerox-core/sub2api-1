package admin

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// SetGatewayCache attaches the gateway cache used for sticky-session inspection and clearing.
func (h *AccountHandler) SetGatewayCache(cache service.GatewayCache) {
	if h != nil {
		h.gatewayCache = cache
	}
}

// SetGatewayCache attaches the gateway cache used for per-session sticky-session switching.
func (h *UsageHandler) SetGatewayCache(cache service.GatewayCache) {
	if h != nil {
		h.gatewayCache = cache
	}
}

// GetStickySessions returns the active sticky-session count bound to an account.
// GET /api/v1/admin/accounts/:id/sticky-sessions
func (h *AccountHandler) GetStickySessions(c *gin.Context) {
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	adminCache, ok := h.gatewayCache.(service.StickySessionAdminCache)
	if !ok || adminCache == nil {
		response.InternalError(c, "Sticky session cache unavailable")
		return
	}
	var groupID *int64
	if rawGroup := strings.TrimSpace(c.Query("group_id")); rawGroup != "" {
		gid, parseErr := strconv.ParseInt(rawGroup, 10, 64)
		if parseErr != nil || gid <= 0 {
			response.BadRequest(c, "Invalid group_id")
			return
		}
		groupID = &gid
	}
	count, err := adminCache.CountStickySessionsByAccount(c.Request.Context(), accountID, groupID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{
		"account_id":   accountID,
		"active_count": count,
	})
}

type clearStickySessionsRequest struct {
	GroupID *int64 `json:"group_id"`
}

// ClearStickySessions deletes all sticky-session routing keys bound to an account.
// POST /api/v1/admin/accounts/:id/clear-sticky-sessions
func (h *AccountHandler) ClearStickySessions(c *gin.Context) {
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	adminCache, ok := h.gatewayCache.(service.StickySessionAdminCache)
	if !ok || adminCache == nil {
		response.InternalError(c, "Sticky session cache unavailable")
		return
	}
	var req clearStickySessionsRequest
	if c.Request.ContentLength > 0 {
		_ = c.ShouldBindJSON(&req)
	}
	cleared, err := adminCache.ClearStickySessionsByAccount(c.Request.Context(), accountID, req.GroupID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{
		"account_id":    accountID,
		"cleared_count": cleared,
	})
}

type switchStickySessionRequest struct {
	GroupID          int64  `json:"group_id"`
	Platform         string `json:"platform"`
	SessionID        string `json:"session_id"`
	CurrentAccountID int64  `json:"current_account_id"`
	TargetAccountID  *int64 `json:"target_account_id"`
}

// SwitchStickySession breaks or rebinds a sticky session from the Usage Logs view.
// POST /api/v1/admin/usage/sticky-session/switch
func (h *UsageHandler) SwitchStickySession(c *gin.Context) {
	if h.gatewayCache == nil {
		response.InternalError(c, "Sticky session cache unavailable")
		return
	}
	var req switchStickySessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if req.GroupID <= 0 {
		response.BadRequest(c, "group_id is required")
		return
	}

	sessionID := strings.TrimSpace(req.SessionID)
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	targetID := int64(0)
	if req.TargetAccountID != nil {
		targetID = *req.TargetAccountID
	}

	// Fallback when usage_log has no explicit session_id: release all sticky sessions of current account in this group.
	if sessionID == "" {
		if targetID > 0 {
			response.BadRequest(c, "该记录没有显式 Session ID，无法单会话指定改绑；请改用释放当前账号粘性会话")
			return
		}
		if req.CurrentAccountID <= 0 {
			response.BadRequest(c, "current_account_id is required when session_id is empty")
			return
		}
		adminCache, ok := h.gatewayCache.(service.StickySessionAdminCache)
		if !ok || adminCache == nil {
			response.InternalError(c, "Sticky session cache unavailable")
			return
		}
		gid := req.GroupID
		cleared, err := adminCache.ClearStickySessionsByAccount(c.Request.Context(), req.CurrentAccountID, &gid)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		response.Success(c, gin.H{
			"mode":          "clear_account",
			"cleared_count": cleared,
		})
		return
	}

	// Compute cache keys matching gateway routing logic.
	var cacheKeys []string
	switch platform {
	case "", service.PlatformOpenAI:
		primaryKey, legacyKey := service.DeriveOpenAIStickySessionKeys(sessionID)
		if primaryKey != "" {
			cacheKeys = append(cacheKeys, primaryKey)
		}
		if legacyKey != "" && legacyKey != primaryKey {
			cacheKeys = append(cacheKeys, legacyKey)
		}
	default:
		sum := sha256.Sum256([]byte(sessionID))
		shaKey := hex.EncodeToString(sum[:])
		cacheKeys = append(cacheKeys, shaKey)
		if platform != "" {
			cacheKeys = append(cacheKeys, platform+":"+shaKey)
		}
	}

	if targetID <= 0 {
		affected := 0
		for _, k := range cacheKeys {
			if err := h.gatewayCache.DeleteSessionAccountID(c.Request.Context(), req.GroupID, k); err != nil {
				response.ErrorFrom(c, err)
				return
			}
			affected++
		}
		response.Success(c, gin.H{
			"mode":          "break",
			"affected_keys": affected,
		})
		return
	}

	// Validate target account exists and is schedulable.
	targetAcc, err := h.adminService.GetAccount(c.Request.Context(), targetID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if targetAcc == nil || targetAcc.Status != service.StatusActive || !targetAcc.Schedulable {
		response.BadRequest(c, "目标账号当前不可调度或未处于启用状态")
		return
	}

	ttl := service.OpenAIStickySessionDefaultTTL()
	affected := 0
	for _, k := range cacheKeys {
		if err := h.gatewayCache.SetSessionAccountID(c.Request.Context(), req.GroupID, k, targetID, ttl); err != nil {
			response.ErrorFrom(c, err)
			return
		}
		affected++
	}
	response.Success(c, gin.H{
		"mode":                "rebind",
		"target_account_id":   targetID,
		"target_account_name": targetAcc.Name,
		"affected_keys":       affected,
	})
}
