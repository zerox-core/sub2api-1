import { apiClient } from './client'
import { list as listRewardCards, claim as claimRewardCard, ledgers as rewardCardLedgers } from './rewardCards'
import type { DecimalJson, NullableDecimalJson } from '@/utils/rewardCard'

export { listRewardCards, claimRewardCard, rewardCardLedgers }

export interface WalletSummary {
  user_id: number
  paid_balance: number
  bonus_balance: number
  frozen_order_balance: number
  frozen_share_balance: number
  settled_share_balance: number
  weekly_eligible_cents: number
  weekly_rebate_cents: number
  weekly_cap_cents: number
}

export interface WalletLedgerEntry {
  id: number
  user_id: number
  idempotency_key?: string
  biz_type: string
  title: string
  detail: string
  delta_paid: number
  delta_bonus: number
  delta_frozen: number
  paid_after: number
  bonus_after: number
  frozen_after: number
  ref_id?: number
  created_at: string
}

export interface MarketSKU {
  sku_code: string
  title: string
  display_label: string
  theme?: string
  total_units: number
  max_covered_cost?: NullableDecimalJson
  used_covered_cost?: DecimalJson
  sealed_card_ids: number[]
}

export interface MarketListing {
  id: number
  card_id: number
  seller_id: number
  seller_name?: string
  sku_code: string
  price_cents: number
  status: string
  buyer_id?: number
  version: number
  matched_at?: string
  created_at: string
  updated_at: string
  title?: string
  display_label?: string
  card_code?: string
  theme?: string
  total_units?: number
  used_units?: number
  max_covered_cost?: NullableDecimalJson
  used_covered_cost?: DecimalJson
  expires_at?: string | null
}

export interface MarketBuyOrder {
  id: number
  buyer_id: number
  buyer_name?: string
  sku_code: string
  price_cents: number
  qty: number
  filled_qty: number
  frozen_cents: number
  status: string
  version: number
  created_at: string
  updated_at: string
}

export interface MarketTrade {
  id: number
  sku_code: string
  listing_id?: number
  buy_order_id?: number
  card_id: number
  buyer_id: number
  seller_id: number
  price_cents: number
  qty: number
  created_at: string
}

export interface CandleBar {
  time: string
  o: number
  h: number
  l: number
  c: number
  v: number
}

export interface CandleIndicatorSeries {
  bars: CandleBar[]
  ma5: (number | null)[]
  ma10: (number | null)[]
  ma20: (number | null)[]
  boll_up: (number | null)[]
  boll_dn: (number | null)[]
  dif: number[]
  dea: number[]
  hist: number[]
  rsi6: (number | null)[]
  rsi12: (number | null)[]
  vol_ma5: (number | null)[]
}

export interface PriceAlert {
  id: number
  user_id: number
  sku_code: string
  target_price_cents: number
  direction: 'above' | 'below'
  notify_in_app: boolean
  notify_email: boolean
  triggered_at?: string
  created_at: string
}

export interface ReferencePricing {
  sku_code: string
  floor_cents: number
  quick_sell_cents: number
  best_bid_cents: number
  vwap_24h_cents: number
  high_24h_cents: number
  low_24h_cents: number
  volume_24h: number
  change_24h_pct: number
  low_price_guard_cents: number
}

export interface OrderbookSnapshot {
  sku_code: string
  pricing: ReferencePricing
  asks: MarketListing[]
  bids: MarketBuyOrder[]
  trades: MarketTrade[]
}

export interface BatchCancelItem {
  listing_id: number
  card_id: number
  status: string
  price_cents: number
}

export interface BatchCancelResult {
  cancelled_count: number
  matched_count: number
  items: BatchCancelItem[]
}

export interface SweepResult {
  sku_code: string
  filled_qty: number
  total_cents: number
  trades: MarketTrade[]
  triggered_alert_ids?: number[]
}

export interface Friendship {
  id: number
  user_id: number
  friend_id: number
  friend_name: string
  email_mask: string
  status: string
  incoming: boolean
  created_at: string
}

export interface CardTransfer {
  id: number
  from_user_id: number
  to_user_id: number
  from_name?: string
  to_name?: string
  card_ids: number[]
  note: string
  status: string
  expires_at: string
  resolved_at?: string
  created_at: string
}

export interface DMMessage {
  id: number
  from_user_id: number
  to_user_id: number
  msg_type: string
  body: string
  ref_id?: number
  created_at: string
}

export interface CommunityPost {
  id: number
  author_id: number
  author_name: string
  category: string
  title: string
  content: string
  images: string[]
  listing_id?: number
  likes_count: number
  comments_count: number
  bookmarks_count: number
  views_count: number
  liked: boolean
  bookmarked: boolean
  hot_score: number
  created_at: string
}

export interface CommunityComment {
  id: number
  post_id: number
  author_id: number
  author_name: string
  content: string
  created_at: string
}

export interface PoolNode {
  id: number
  user_id: number
  provider: string
  credential_mask: string
  online: boolean
  latency_ms: number
  share_rate_bps: number
  created_at: string
  updated_at: string
}

export interface PoolRevenueShare {
  id: number
  owner_id: number
  caller_id: number
  node_id: number
  usage_log_id?: number
  paid_cents: number
  share_cents: number
  refunded_cents: number
  status: string
  settles_at: string
  settled_at?: string
  created_at: string
}

export interface MarketBroadcast {
  id: number
  event_type: 'admin_grant' | 'gacha_draw' | string
  card_id: number
  card_code: string
  sku_code: string
  title: string
  display_label: string
  theme: string
  total_units: number
  max_covered_cost?: NullableDecimalJson
  used_covered_cost?: DecimalJson
  actor_name: string
  recipient_name: string
  created_at: string
}

export interface CardProvenanceEvent {
  event_type: 'issued' | 'listed' | 'traded' | 'activated' | string
  actor: string
  target?: string
  price_cents?: number
  detail: string
  created_at: string
}

export interface CardProvenance {
  card_id: number
  card_code: string
  sku_code: string
  title: string
  display_label: string
  theme: string
  total_units: number
  max_covered_cost?: NullableDecimalJson
  used_covered_cost?: DecimalJson
  status: string
  source: string
  issuer_name: string
  recipient_name: string
  expires_at?: string | null
  created_at: string
  events: CardProvenanceEvent[]
}

export interface GachaPoolEntry {
  tier: 'common' | 'rare' | 'epic' | 'legendary' | string
  tier_label: string
  weight: number
  probability_pct: number
  sku_code: string
  title: string
  display_label: string
  total_units: number
}

export interface GachaPoolInfo {
  cost_cents: number
  entries: GachaPoolEntry[]
  themes: string[]
}

export interface GachaDrawResult {
  card_id: number
  card_code: string
  sku_code: string
  title: string
  display_label: string
  theme: string
  total_units: number
  max_covered_cost?: NullableDecimalJson
  used_covered_cost?: DecimalJson
  tier: string
  tier_label: string
  cost_cents: number
  paid_after: number
  created_at: string
}

export interface ListingInput {
  card_id: number
  sku_code: string
  price_cents?: number
}

export interface BatchListRequest {
  items: ListingInput[]
  pricing_mode?: 'manual' | 'floor' | 'quick_sell' | 'vwap'
  confirm_low_price?: boolean
}

export interface RepriceInput {
  listing_id: number
  price_cents: number
}

export interface PriceAlertInput {
  sku_code: string
  target_price_cents: number
  direction: PriceAlert['direction']
  notify_in_app?: boolean
  notify_email?: boolean
}

export interface CommunityQuery {
  category?: string
  sort?: 'hot' | 'latest' | 'bookmarked' | 'images'
  q?: string
  limit?: number
  offset?: number
}

export type CancelListingsRequest = { all: true } | { all?: false; listing_ids: number[] }
export type CandlePeriod = '15m' | '1h' | '4h' | '1d' | '1H' | '4H' | '1D'
type Success = { ok: boolean }

export async function reorderCards(card_ids: number[]) {
  const { data } = await apiClient.patch<Success>('/reward-cards/reorder', { card_ids })
  return data
}

export async function unpackCard(id: number) {
  const { data } = await apiClient.post<Success>(`/reward-cards/${id}/unpack`)
  return data
}

export async function walletSummary() {
  const { data } = await apiClient.get<WalletSummary>('/portal/wallet/summary')
  return data
}

export async function walletLedgers(limit = 30, offset = 0) {
  const { data } = await apiClient.get<{ ledgers: WalletLedgerEntry[] }>(
    '/portal/wallet/ledgers',
    { params: { limit, offset } }
  )
  return data
}

export async function redeemWeeklyReset(card_id: number) {
  const { data } = await apiClient.post<{ rebate_cents: number }>(
    '/portal/wallet/weekly-reset/redeem',
    { card_id }
  )
  return data
}

export async function marketOrderbook(sku: string) {
  const { data } = await apiClient.get<OrderbookSnapshot>(
    `/portal/market/skus/${encodeURIComponent(sku)}/orderbook`
  )
  return data
}

export async function marketCandles(sku: string, period: CandlePeriod = '1h', limit = 120) {
  const { data } = await apiClient.get<CandleIndicatorSeries>(
    `/portal/market/skus/${encodeURIComponent(sku)}/candles`,
    { params: { period, limit } }
  )
  return data
}

export async function marketBroadcasts(limit = 20) {
  const { data } = await apiClient.get<{ broadcasts: MarketBroadcast[] }>(
    '/portal/market/broadcasts',
    { params: { limit } }
  )
  return data
}

export async function cardProvenance(codeOrId: string) {
  const { data } = await apiClient.get<CardProvenance>(
    `/portal/market/cards/${encodeURIComponent(codeOrId.trim())}/provenance`
  )
  return data
}

export async function gachaPool() {
  const { data } = await apiClient.get<GachaPoolInfo>('/portal/market/gacha/pool')
  return data
}

export async function gachaDraw() {
  const { data } = await apiClient.post<GachaDrawResult>('/portal/market/gacha/draw')
  return data
}

export async function myListings() {
  const { data } = await apiClient.get<{ listings: MarketListing[]; skus?: MarketSKU[] }>('/portal/market/listings/mine')
  return data
}

export async function batchListCards(payload: BatchListRequest) {
  const { data } = await apiClient.post<{ listings: MarketListing[] }>(
    '/portal/market/listings/batch',
    payload
  )
  return data
}

export async function batchRepriceListings(updates: RepriceInput[]) {
  const { data } = await apiClient.patch<{ updated_count: number }>(
    '/portal/market/listings/batch-reprice',
    { updates }
  )
  return data
}

export async function batchCancelListings(payload: CancelListingsRequest) {
  const { data } = await apiClient.post<BatchCancelResult>(
    '/portal/market/listings/batch-cancel',
    payload
  )
  return data
}

export async function sweepBuy(payload: { sku_code: string; qty: number; max_price_cents?: number; listing_id?: number }) {
  const { data } = await apiClient.post<SweepResult>('/portal/market/buy', payload)
  return data
}

export async function myBuyOrders() {
  const { data } = await apiClient.get<{ orders: MarketBuyOrder[] }>(
    '/portal/market/buy-orders/mine'
  )
  return data
}

export async function placeBuyOrder(payload: { sku_code: string; price_cents: number; qty: number }) {
  const { data } = await apiClient.post<{ order: MarketBuyOrder }>(
    '/portal/market/buy-orders',
    payload
  )
  return data
}

export async function cancelBuyOrder(id: number) {
  const { data } = await apiClient.delete<Success>(`/portal/market/buy-orders/${id}`)
  return data
}

export async function listPriceAlerts(sku?: string) {
  const { data } = await apiClient.get<{ alerts: PriceAlert[] }>(
    '/portal/market/alerts',
    { params: { sku } }
  )
  return data
}

export async function createPriceAlert(payload: PriceAlertInput) {
  const { data } = await apiClient.post<{ alert: PriceAlert }>('/portal/market/alerts', payload)
  return data
}

export async function deletePriceAlert(id: number) {
  const { data } = await apiClient.delete<Success>(`/portal/market/alerts/${id}`)
  return data
}

export async function testTriggerPriceAlert(id: number) {
  const { data } = await apiClient.post<Success>(`/portal/market/alerts/${id}/test-trigger`)
  return data
}

export async function listFriends() {
  const { data } = await apiClient.get<{ friends: Friendship[] }>('/portal/friends')
  return data
}

export async function sendFriendRequest(target: string) {
  const { data } = await apiClient.post<{ friendship: Friendship }>(
    '/portal/friends/requests',
    { target }
  )
  return data
}

export async function respondFriendRequest(id: number, accept: boolean) {
  const { data } = await apiClient.post<Success>(
    `/portal/friends/requests/${id}/respond`,
    { accept }
  )
  return data
}

export async function listDMMessages(peerId: number, limit = 50) {
  const { data } = await apiClient.get<{ messages: DMMessage[] }>(
    `/portal/friends/dm/${peerId}`,
    { params: { limit } }
  )
  return data
}

export async function sendDMMessage(peerId: number, payload: { body: string; msg_type?: 'text' | 'listing_ref' | 'transfer_card'; ref_id?: number }) {
  const { data } = await apiClient.post<{ message: DMMessage }>(
    `/portal/friends/dm/${peerId}`,
    payload
  )
  return data
}

export async function listTransfers() {
  const { data } = await apiClient.get<{ transfers: CardTransfer[] }>('/portal/transfers')
  return data
}

export async function createTransfer(payload: { to_user_id: number; card_ids: number[]; note?: string }) {
  const { data } = await apiClient.post<{ transfer: CardTransfer }>('/portal/transfers', payload)
  return data
}

export async function respondTransfer(id: number, action: 'accepted' | 'rejected' | 'revoked') {
  const { data } = await apiClient.post<{ transfer: CardTransfer }>(
    `/portal/transfers/${id}/respond`,
    { action }
  )
  return data
}

export async function listCommunityPosts(params: CommunityQuery = {}) {
  const { data } = await apiClient.get<{ posts: CommunityPost[] }>(
    '/portal/community/posts',
    { params }
  )
  return data
}

export async function createCommunityPost(payload: { category?: string; title: string; content: string; images?: string[]; listing_id?: number }) {
  const { data } = await apiClient.post<{ post: CommunityPost }>('/portal/community/posts', payload)
  return data
}

export async function toggleCommunityReaction(id: number, kind: 'like' | 'bookmark') {
  const { data } = await apiClient.post<{ active: boolean }>(
    `/portal/community/posts/${id}/reaction`,
    { kind }
  )
  return data
}

export async function listCommunityComments(id: number) {
  const { data } = await apiClient.get<{ comments: CommunityComment[] }>(
    `/portal/community/posts/${id}/comments`
  )
  return data
}

export async function addCommunityComment(id: number, content: string) {
  const { data } = await apiClient.post<{ comment: CommunityComment }>(
    `/portal/community/posts/${id}/comments`,
    { content }
  )
  return data
}

export async function listPoolNodes() {
  const { data } = await apiClient.get<{ nodes: PoolNode[] }>('/portal/pool/nodes')
  return data
}

export async function upsertPoolNode(payload: { provider: string; credential_mask: string; encrypted_secret?: string }) {
  const { data } = await apiClient.post<{ node: PoolNode }>('/portal/pool/nodes', payload)
  return data
}

export async function togglePoolNode(id: number, online: boolean) {
  const { data } = await apiClient.patch<{ node: PoolNode }>(
    `/portal/pool/nodes/${id}/toggle`,
    { online }
  )
  return data
}

export async function listPoolShares(limit = 30) {
  const { data } = await apiClient.get<{ shares: PoolRevenueShare[] }>(
    '/portal/pool/shares',
    { params: { limit } }
  )
  return data
}

export async function reversePoolShare(id: number) {
  const { data } = await apiClient.post<Success>(`/portal/pool/shares/${id}/reverse`)
  return data
}

export const listMyListings = myListings
export const getOrderbook = marketOrderbook
export const getCandles = marketCandles
export const listMyBuyOrders = myBuyOrders
export const createBuyOrder = placeBuyOrder
export const buyListings = sweepBuy
export const batchReprice = batchRepriceListings
export const cancelListing = (id: number) => batchCancelListings({ listing_ids: [id] })

export const portalEcosystemAPI = {
  listMyListings,
  getOrderbook,
  getCandles,
  listMyBuyOrders,
  createBuyOrder,
  buyListings,
  batchReprice,
  cancelListing,
  listRewardCards,
  claimRewardCard,
  rewardCardLedgers,
  reorderCards,
  unpackCard,
  walletSummary,
  walletLedgers,
  redeemWeeklyReset,
  marketOrderbook,
  marketCandles,
  marketBroadcasts,
  cardProvenance,
  gachaPool,
  gachaDraw,
  myListings,
  batchListCards,
  batchRepriceListings,
  batchCancelListings,
  sweepBuy,
  myBuyOrders,
  placeBuyOrder,
  cancelBuyOrder,
  listPriceAlerts,
  createPriceAlert,
  deletePriceAlert,
  testTriggerPriceAlert,
  listFriends,
  sendFriendRequest,
  respondFriendRequest,
  listDMMessages,
  sendDMMessage,
  listTransfers,
  createTransfer,
  respondTransfer,
  listCommunityPosts,
  createCommunityPost,
  toggleCommunityReaction,
  listCommunityComments,
  addCommunityComment,
  listPoolNodes,
  upsertPoolNode,
  togglePoolNode,
  listPoolShares,
  reversePoolShare
}

export default portalEcosystemAPI
