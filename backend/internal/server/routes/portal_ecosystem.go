package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func registerPortalEcosystemRoutes(authenticated *gin.RouterGroup, h *handler.Handlers) {
	if h == nil || h.PortalEcosystem == nil {
		return
	}
	RegisterPortalEcosystemRoutes(authenticated, h.PortalEcosystem)
}

func RegisterPortalEcosystemRoutes(authenticated *gin.RouterGroup, pe *handler.PortalEcosystemHandler) {
	if authenticated == nil || pe == nil {
		return
	}

	// Card priority & manual unpack
	cards := authenticated.Group("/reward-cards")
	{
		cards.PATCH("/reorder", pe.ReorderCards)
		cards.POST("/:id/unpack", pe.UnpackCard)
	}

	// Dual-bucket wallet & weekly reset redemption
	wallet := authenticated.Group("/portal/wallet")
	{
		wallet.GET("/summary", pe.WalletSummary)
		wallet.GET("/ledgers", pe.WalletLedgers)
		wallet.POST("/weekly-reset/redeem", pe.RedeemWeeklyReset)
	}

	// Market, dual orderbook, K-line indicators, one-click pricing & price alerts
	market := authenticated.Group("/portal/market")
	{
		market.GET("/skus/:sku/orderbook", pe.MarketOrderbook)
		market.GET("/skus/:sku/candles", pe.MarketCandles)
		market.GET("/broadcasts", pe.MarketBroadcasts)
		market.GET("/cards/:code/provenance", pe.CardProvenance)
		market.GET("/gacha/pool", pe.GachaPool)
		market.POST("/gacha/draw", pe.GachaDraw)
		market.GET("/listings/mine", pe.MyListings)
		market.POST("/listings/batch", pe.BatchListCards)
		market.PATCH("/listings/batch-reprice", pe.BatchRepriceListings)
		market.POST("/listings/batch-cancel", pe.BatchCancelListings)
		market.POST("/buy", pe.SweepBuy)

		market.GET("/buy-orders/mine", pe.MyBuyOrders)
		market.POST("/buy-orders", pe.PlaceBuyOrder)
		market.DELETE("/buy-orders/:id", pe.CancelBuyOrder)

		market.GET("/alerts", pe.ListPriceAlerts)
		market.POST("/alerts", pe.CreatePriceAlert)
		market.DELETE("/alerts/:id", pe.DeletePriceAlert)
		market.POST("/alerts/:id/test-trigger", pe.TestTriggerPriceAlert)
	}

	// Friends, DM & passwordless P2P card transfers
	friends := authenticated.Group("/portal/friends")
	{
		friends.GET("", pe.ListFriends)
		friends.POST("/requests", pe.SendFriendRequest)
		friends.POST("/requests/:id/respond", pe.RespondFriendRequest)
		friends.GET("/dm/:peerId", pe.ListDMMessages)
		friends.POST("/dm/:peerId", pe.SendDMMessage)
	}

	transfers := authenticated.Group("/portal/transfers")
	{
		transfers.GET("", pe.ListTransfers)
		transfers.POST("", pe.CreateTransfer)
		transfers.POST("/:id/respond", pe.RespondTransfer)
	}

	// Community feed & gravity hot ranking
	community := authenticated.Group("/portal/community")
	{
		community.GET("/posts", pe.ListCommunityPosts)
		community.POST("/posts", pe.CreateCommunityPost)
		community.POST("/posts/:id/reaction", pe.ToggleCommunityReaction)
		community.GET("/posts/:id/comments", pe.ListCommunityComments)
		community.POST("/posts/:id/comments", pe.AddCommunityComment)
	}

	// Self-pool nodes & T+7 revenue shares
	pool := authenticated.Group("/portal/pool")
	{
		pool.GET("/nodes", pe.ListPoolNodes)
		pool.POST("/nodes", pe.UpsertPoolNode)
		pool.PATCH("/nodes/:id/toggle", pe.TogglePoolNode)
		pool.GET("/shares", pe.ListPoolShares)
		pool.POST("/shares/:id/reverse", pe.ReversePoolShare)
	}
}
