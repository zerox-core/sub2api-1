package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type PortalEcosystemHandler struct {
	svc *service.PortalEcosystemService
}

func NewPortalEcosystemHandler(svc *service.PortalEcosystemService) *PortalEcosystemHandler {
	return &PortalEcosystemHandler{svc: svc}
}

func writePortalErr(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, service.ErrPortalLowPriceConfirm):
		c.JSON(http.StatusBadRequest, gin.H{"code": "LOW_PRICE_CONFIRM_REQUIRED", "message": err.Error()})
	case errors.Is(err, service.ErrPortalInvalidInput), errors.Is(err, service.ErrPortalSelfAction):
		response.BadRequest(c, err.Error())
	case errors.Is(err, service.ErrPortalInsufficientFund):
		c.JSON(http.StatusBadRequest, gin.H{"code": "INSUFFICIENT_PAID_BALANCE", "message": err.Error()})
	case errors.Is(err, service.ErrPortalInsufficientCard):
		c.JSON(http.StatusBadRequest, gin.H{"code": "INSUFFICIENT_SEALED_CARDS", "message": err.Error()})
	case errors.Is(err, service.ErrPortalNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, service.ErrPortalConflict):
		c.JSON(http.StatusConflict, gin.H{"code": "CONCURRENT_STATE_CONFLICT", "message": err.Error()})
	default:
		response.ErrorFrom(c, err)
	}
	return true
}

// ==================== Wallet & Card Priority ====================

func (h *PortalEcosystemHandler) WalletSummary(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	summary, err := h.svc.GetWalletSummary(c.Request.Context(), subject.UserID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, summary)
}

func (h *PortalEcosystemHandler) WalletLedgers(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	items, err := h.svc.ListWalletLedgers(c.Request.Context(), subject.UserID, limit, offset)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"ledgers": items})
}

func (h *PortalEcosystemHandler) RedeemWeeklyReset(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		CardID int64 `json:"card_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid card_id")
		return
	}
	rebateCents, err := h.svc.RedeemWeeklyResetCard(c.Request.Context(), subject.UserID, body.CardID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"rebate_cents": rebateCents})
}

func (h *PortalEcosystemHandler) ReorderCards(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		CardIDs []int64 `json:"card_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid card_ids")
		return
	}
	if writePortalErr(c, h.svc.ReorderActiveCards(c.Request.Context(), subject.UserID, body.CardIDs)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *PortalEcosystemHandler) UnpackCard(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid card ID")
		return
	}
	if writePortalErr(c, h.svc.UnpackSealedCard(c.Request.Context(), subject.UserID, id)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}

// ==================== Market, Orderbook, K-Line & Price Alerts ====================

func (h *PortalEcosystemHandler) MarketOrderbook(c *gin.Context) {
	sku := c.Param("sku")
	snap, err := h.svc.GetOrderbook(c.Request.Context(), sku)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, snap)
}

func (h *PortalEcosystemHandler) MarketCandles(c *gin.Context) {
	sku := c.Param("sku")
	period := c.DefaultQuery("period", "1h")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "120"))
	series, err := h.svc.GetCandlesWithIndicators(c.Request.Context(), sku, period, limit)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, series)
}

func (h *PortalEcosystemHandler) MarketBroadcasts(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	items, err := h.svc.ListMarketBroadcasts(c.Request.Context(), limit)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"broadcasts": items})
}

func (h *PortalEcosystemHandler) CardProvenance(c *gin.Context) {
	code := c.Param("code")
	prov, err := h.svc.GetCardProvenance(c.Request.Context(), code)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, prov)
}

func (h *PortalEcosystemHandler) GachaPool(c *gin.Context) {
	response.Success(c, h.svc.GetGachaPool())
}

func (h *PortalEcosystemHandler) GachaDraw(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	res, err := h.svc.DrawGachaCard(c.Request.Context(), subject.UserID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, res)
}

func (h *PortalEcosystemHandler) MyListings(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	items, err := h.svc.ListMyListings(c.Request.Context(), subject.UserID)
	if writePortalErr(c, err) {
		return
	}
	skus, err := h.svc.ListMarketSKUs(c.Request.Context(), subject.UserID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"listings": items, "skus": skus})
}

func (h *PortalEcosystemHandler) BatchListCards(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var req service.BatchListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid listing request")
		return
	}
	created, err := h.svc.BatchListCards(c.Request.Context(), subject.UserID, req)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"listings": created})
}

func (h *PortalEcosystemHandler) BatchRepriceListings(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		Updates []service.RepriceInput `json:"updates" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid updates")
		return
	}
	count, err := h.svc.BatchRepriceListings(c.Request.Context(), subject.UserID, body.Updates)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"updated_count": count})
}

func (h *PortalEcosystemHandler) BatchCancelListings(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		ListingIDs []int64 `json:"listing_ids"`
		All        bool    `json:"all"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid cancel request")
		return
	}
	var (
		res *service.BatchCancelResult
		err error
	)
	if body.All {
		res, err = h.svc.CancelAllMyListings(c.Request.Context(), subject.UserID)
	} else {
		res, err = h.svc.BatchCancelListings(c.Request.Context(), subject.UserID, body.ListingIDs)
	}
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, res)
}

func (h *PortalEcosystemHandler) SweepBuy(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		SKUCode       string `json:"sku_code" binding:"required"`
		Qty           int    `json:"qty" binding:"required"`
		MaxPriceCents int64  `json:"max_price_cents"`
		ListingID     *int64 `json:"listing_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid buy request")
		return
	}
	res, err := h.svc.SweepBuy(c.Request.Context(), subject.UserID, body.SKUCode, body.Qty, body.MaxPriceCents, body.ListingID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, res)
}

func (h *PortalEcosystemHandler) PlaceBuyOrder(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		SKUCode    string `json:"sku_code" binding:"required"`
		PriceCents int64  `json:"price_cents" binding:"required"`
		Qty        int    `json:"qty" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid buy order")
		return
	}
	ord, err := h.svc.PlaceBuyOrder(c.Request.Context(), subject.UserID, body.SKUCode, body.PriceCents, body.Qty)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"order": ord})
}

func (h *PortalEcosystemHandler) CancelBuyOrder(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid order ID")
		return
	}
	if writePortalErr(c, h.svc.CancelBuyOrder(c.Request.Context(), subject.UserID, id)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *PortalEcosystemHandler) MyBuyOrders(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	orders, err := h.svc.ListMyBuyOrders(c.Request.Context(), subject.UserID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"orders": orders})
}

func (h *PortalEcosystemHandler) ListPriceAlerts(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	alerts, err := h.svc.ListPriceAlerts(c.Request.Context(), subject.UserID, c.Query("sku"))
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"alerts": alerts})
}

func (h *PortalEcosystemHandler) CreatePriceAlert(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		SKUCode          string `json:"sku_code" binding:"required"`
		TargetPriceCents int64  `json:"target_price_cents" binding:"required"`
		Direction        string `json:"direction" binding:"required"`
		NotifyInApp      bool   `json:"notify_in_app"`
		NotifyEmail      bool   `json:"notify_email"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid alert request")
		return
	}
	alert, err := h.svc.CreatePriceAlert(c.Request.Context(), subject.UserID, body.SKUCode, body.TargetPriceCents, body.Direction, body.NotifyInApp, body.NotifyEmail)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"alert": alert})
}

func (h *PortalEcosystemHandler) DeletePriceAlert(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid alert ID")
		return
	}
	if writePortalErr(c, h.svc.DeletePriceAlert(c.Request.Context(), subject.UserID, id)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *PortalEcosystemHandler) TestTriggerPriceAlert(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid alert ID")
		return
	}
	if writePortalErr(c, h.svc.TestTriggerPriceAlert(c.Request.Context(), subject.UserID, id)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}

// ==================== Friends, DM & P2P Passwordless Transfers ====================

func (h *PortalEcosystemHandler) ListFriends(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	items, err := h.svc.ListFriends(c.Request.Context(), subject.UserID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"friends": items})
}

func (h *PortalEcosystemHandler) SendFriendRequest(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		Target string `json:"target" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid target")
		return
	}
	item, err := h.svc.SendFriendRequest(c.Request.Context(), subject.UserID, body.Target)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"friendship": item})
}

func (h *PortalEcosystemHandler) RespondFriendRequest(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid request ID")
		return
	}
	var body struct {
		Accept bool `json:"accept"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid payload")
		return
	}
	if writePortalErr(c, h.svc.RespondFriendRequest(c.Request.Context(), subject.UserID, id, body.Accept)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *PortalEcosystemHandler) ListTransfers(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	items, err := h.svc.ListTransfers(c.Request.Context(), subject.UserID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"transfers": items})
}

func (h *PortalEcosystemHandler) CreateTransfer(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		ToUserID int64   `json:"to_user_id" binding:"required"`
		CardIDs  []int64 `json:"card_ids" binding:"required"`
		Note     string  `json:"note"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid transfer request")
		return
	}
	tr, err := h.svc.CreateTransfer(c.Request.Context(), subject.UserID, body.ToUserID, body.CardIDs, body.Note)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"transfer": tr})
}

func (h *PortalEcosystemHandler) RespondTransfer(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid transfer ID")
		return
	}
	var body struct {
		Action string `json:"action" binding:"required"` // accepted | rejected | revoked
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid action")
		return
	}
	tr, err := h.svc.RespondTransfer(c.Request.Context(), subject.UserID, id, body.Action)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"transfer": tr})
}

func (h *PortalEcosystemHandler) ListDMMessages(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	peerID, err := strconv.ParseInt(c.Param("peerId"), 10, 64)
	if err != nil || peerID <= 0 {
		response.BadRequest(c, "Invalid peerId")
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	items, err := h.svc.ListDMMessages(c.Request.Context(), subject.UserID, peerID, limit)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"messages": items})
}

func (h *PortalEcosystemHandler) SendDMMessage(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	peerID, err := strconv.ParseInt(c.Param("peerId"), 10, 64)
	if err != nil || peerID <= 0 {
		response.BadRequest(c, "Invalid peerId")
		return
	}
	var body struct {
		MsgType string `json:"msg_type"`
		Body    string `json:"body"`
		RefID   *int64 `json:"ref_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid message")
		return
	}
	msg, err := h.svc.SendDMMessage(c.Request.Context(), subject.UserID, peerID, body.MsgType, body.Body, body.RefID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"message": msg})
}

// ==================== Community Feed ====================

func (h *PortalEcosystemHandler) ListCommunityPosts(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	posts, err := h.svc.ListCommunityPosts(
		c.Request.Context(),
		subject.UserID,
		c.Query("category"),
		c.Query("sort"),
		c.Query("q"),
		limit,
		offset,
	)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"posts": posts})
}

func (h *PortalEcosystemHandler) CreateCommunityPost(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		Category  string   `json:"category"`
		Title     string   `json:"title" binding:"required"`
		Content   string   `json:"content" binding:"required"`
		Images    []string `json:"images"`
		ListingID *int64   `json:"listing_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid post")
		return
	}
	post, err := h.svc.CreateCommunityPost(c.Request.Context(), subject.UserID, body.Category, body.Title, body.Content, body.Images, body.ListingID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"post": post})
}

func (h *PortalEcosystemHandler) ToggleCommunityReaction(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	postID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || postID <= 0 {
		response.BadRequest(c, "Invalid post ID")
		return
	}
	var body struct {
		Kind string `json:"kind" binding:"required"` // like | bookmark
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid reaction kind")
		return
	}
	active, err := h.svc.ToggleCommunityReaction(c.Request.Context(), subject.UserID, postID, body.Kind)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"active": active})
}

func (h *PortalEcosystemHandler) ListCommunityComments(c *gin.Context) {
	postID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || postID <= 0 {
		response.BadRequest(c, "Invalid post ID")
		return
	}
	items, err := h.svc.ListCommunityComments(c.Request.Context(), postID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"comments": items})
}

func (h *PortalEcosystemHandler) AddCommunityComment(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	postID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || postID <= 0 {
		response.BadRequest(c, "Invalid post ID")
		return
	}
	var body struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid comment")
		return
	}
	item, err := h.svc.AddCommunityComment(c.Request.Context(), subject.UserID, postID, body.Content)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"comment": item})
}

// ==================== Self-Pool & T+7 Revenue Shares ====================

func (h *PortalEcosystemHandler) ListPoolNodes(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	nodes, err := h.svc.ListPoolNodes(c.Request.Context(), subject.UserID)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"nodes": nodes})
}

func (h *PortalEcosystemHandler) UpsertPoolNode(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	var body struct {
		Provider        string `json:"provider" binding:"required"`
		CredentialMask  string `json:"credential_mask" binding:"required"`
		EncryptedSecret string `json:"encrypted_secret"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid node payload")
		return
	}
	node, err := h.svc.UpsertPoolNode(c.Request.Context(), subject.UserID, body.Provider, body.CredentialMask, body.EncryptedSecret)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"node": node})
}

func (h *PortalEcosystemHandler) TogglePoolNode(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	nodeID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || nodeID <= 0 {
		response.BadRequest(c, "Invalid node ID")
		return
	}
	var body struct {
		Online bool `json:"online"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BadRequest(c, "Invalid toggle payload")
		return
	}
	node, err := h.svc.TogglePoolNode(c.Request.Context(), subject.UserID, nodeID, body.Online)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"node": node})
}

func (h *PortalEcosystemHandler) ListPoolShares(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	shares, err := h.svc.ListPoolShares(c.Request.Context(), subject.UserID, limit)
	if writePortalErr(c, err) {
		return
	}
	response.Success(c, gin.H{"shares": shares})
}

func (h *PortalEcosystemHandler) ReversePoolShare(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	shareID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || shareID <= 0 {
		response.BadRequest(c, "Invalid share ID")
		return
	}
	if writePortalErr(c, h.svc.ReversePoolShare(c.Request.Context(), subject.UserID, shareID)) {
		return
	}
	response.Success(c, gin.H{"ok": true})
}
