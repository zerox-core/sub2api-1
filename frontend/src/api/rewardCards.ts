import { apiClient } from './client'
import type { DecimalJson, NullableDecimalJson } from '@/utils/rewardCard'

export type RewardCardTheme =
  | 'obsidian-gold'
  | 'holo-prism'
  | 'cyber-cyan'
  | 'emerald-jade'
  | 'crimson-velvet'
  | 'royal-sapphire'
  | 'rose-titanium'
  | 'titanium-silver'
  | 'amber-sunset'
  | 'aurora-nebula'
export type RewardCardStatus = 'pending_claim' | 'sealed' | 'listed' | 'active' | 'exhausted' | 'expired' | 'revoked'
export type EmailPolicy = 'login_email' | 'notify_emails' | 'both' | 'none'

export interface ModelTokenCard {
  id: number
  user_id: number
  title: string
  display_label?: string
  card_code?: string
  sku_code?: string
  theme: RewardCardTheme
  source?: string
  grant_operation_id?: string
  model_patterns: string[]
  platforms: string[]
  priority: number
  status: RewardCardStatus
  total_units: number
  used_units: number
  reserved_units: number
  max_covered_cost?: NullableDecimalJson
  used_covered_cost?: DecimalJson
  reserved_covered_cost?: DecimalJson
  weight_policy_version?: number
  starts_at?: string | null
  claimed_at?: string | null
  revoked_at?: string | null
  expires_at: string | null
  created_by?: number
  created_at?: string
  updated_at?: string
}

export interface AdminRewardCardItem extends ModelTokenCard {
  sku_code?: string
  username?: string
  user_email?: string
  user_notes?: string
  is_seed_bot: boolean
  ledger_count: number
}

export interface AdminRewardCardSKUSummary {
  sku_code: string
  display_label: string
  total_cards: number
  sealed_cards: number
  listed_cards: number
  active_cards: number
  pending_claim_cards: number
  exhausted_cards: number
  total_units: number
  used_units: number
  remaining_units: number
  max_covered_cost?: NullableDecimalJson
  used_covered_cost?: DecimalJson
  remaining_covered_cost?: DecimalJson
}

export interface AdminRewardCardUserSummary {
  user_id: number
  username: string
  user_email: string
  user_notes: string
  is_seed_bot: boolean
  total_cards: number
  sealed_cards: number
  listed_cards: number
  active_cards: number
  pending_claim_cards: number
  exhausted_cards: number
  total_units: number
  used_units: number
  remaining_units: number
  last_granted_at?: string | null
}

export interface AdminRewardCardSummary {
  total_cards: number
  sealed_cards: number
  listed_cards: number
  active_cards: number
  pending_claim_cards: number
  exhausted_cards: number
  expired_cards: number
  revoked_cards: number
  total_units: number
  used_units: number
  reserved_units: number
  remaining_units: number
  total_max_covered_cost?: DecimalJson
  used_covered_cost?: DecimalJson
  capped_used_covered_cost?: DecimalJson
  reserved_covered_cost?: DecimalJson
  uncapped_cards?: number
  total_ledger_entries: number
  by_sku: AdminRewardCardSKUSummary[]
  by_user: AdminRewardCardUserSummary[]
}

export interface AdminRewardCardEvent {
  kind: 'grant' | 'claim' | 'listing' | 'trade' | 'transfer' | 'revoke' | string
  status?: string
  summary: string
  actor_id?: number
  actor_name?: string
  peer_id?: number
  peer_name?: string
  price_cents?: number
  created_at: string
}

export interface AdminRewardCardLedgerDetail {
  card: AdminRewardCardItem
  ledgers: ModelTokenCardLedger[]
  total_ledgers: number
  events: AdminRewardCardEvent[]
}

export interface ModelTokenCardLedger {
  id: number
  card_id: number
  user_id: number
  api_key_id: number
  request_id: string
  reservation_id?: string
  usage_log_id?: number
  requested_model: string
  effective_billing_model: string
  units_deducted: number
  token_breakdown: Record<string, unknown> | null
  covered_cost: DecimalJson
  remaining_cost_after?: NullableDecimalJson
  remaining_after: number
  created_at: string
}

export interface GrantRewardCardRequest {
  user_id: number
  title: string
  display_label?: string
  theme: RewardCardTheme
  model_patterns: string[]
  platforms: string[]
  total_tokens: number
  max_covered_cost?: NullableDecimalJson
  priority: number
  require_claim: boolean
  initial_status?: 'pending_claim' | 'active'
  expires_at: string | null
  notify_in_app: boolean
  email_policy: EmailPolicy
}

export interface AdminRewardCardQuery {
  user_id?: number
  status?: RewardCardStatus
  sku_code?: string
  search?: string
  exclude_seed_bots?: boolean
  page?: number
  page_size?: number
}

export type RewardCardPickerUserSort = 'recent_cost' | 'total_cost' | 'id'

export interface RewardCardPickerUser {
  id: number
  username: string
  email: string
  notes: string
  status: string
  balance: number
  recent_cost: number
  recent_tokens: number
  total_cost: number
  total_tokens: number
  last_used_at?: string | null
}

export interface RewardCardPickerModel {
  model: string
  recent_requests: number
  total_requests: number
  recent_tokens: number
  total_tokens: number
  last_used_at?: string | null
}

export interface PickerUsersQuery {
  search?: string
  sort?: RewardCardPickerUserSort
  order?: 'asc' | 'desc'
  page?: number
  page_size?: number
}

export async function list() {
  const { data } = await apiClient.get<{ cards: ModelTokenCard[] }>('/reward-cards')
  return data
}

export async function claim(id: number) {
  const { data } = await apiClient.post<{ card: ModelTokenCard }>(`/reward-cards/${id}/claim`)
  return data
}

export async function activate(id: number) {
  const { data } = await apiClient.post<{ card: ModelTokenCard }>(`/reward-cards/${id}/activate`)
  return data
}

export async function ledgers(id: number, limit = 20, offset = 0) {
  const { data } = await apiClient.get<{ ledgers: ModelTokenCardLedger[]; total: number }>(
    `/reward-cards/${id}/ledgers`,
    { params: { limit, offset } }
  )
  return data
}

export async function adminList(query: AdminRewardCardQuery = {}) {
  const { data } = await apiClient.get<{ items: AdminRewardCardItem[]; total: number }>(
    '/admin/reward-cards',
    { params: { page: 1, page_size: 20, ...query } }
  )
  return data
}

export async function adminSummary(query: Omit<AdminRewardCardQuery, 'page' | 'page_size'> = {}) {
  const { data } = await apiClient.get<AdminRewardCardSummary>('/admin/reward-cards/summary', {
    params: query
  })
  return data
}

export async function adminLedger(id: number, limit = 50, offset = 0) {
  const { data } = await apiClient.get<AdminRewardCardLedgerDetail>(`/admin/reward-cards/${id}/ledger`, {
    params: { limit, offset }
  })
  return data
}

export async function grant(payload: GrantRewardCardRequest) {
  const { data } = await apiClient.post<{ card: ModelTokenCard }>('/admin/reward-cards', payload)
  return data
}

export async function revoke(id: number) {
  const { data } = await apiClient.post<{ ok: boolean }>(`/admin/reward-cards/${id}/revoke`)
  return data
}

export async function pickerUsers(query: PickerUsersQuery = {}) {
  const { data } = await apiClient.get<{ items: RewardCardPickerUser[]; total: number }>(
    '/admin/reward-cards/picker-users',
    { params: { page: 1, page_size: 12, sort: 'recent_cost', order: 'desc', ...query } }
  )
  return data
}

export async function pickerModels(search = '', limit = 200) {
  const { data } = await apiClient.get<{ items: RewardCardPickerModel[] }>(
    '/admin/reward-cards/picker-models',
    { params: { search: search || undefined, limit } }
  )
  return data
}

export const rewardCardsAPI = {
  list,
  claim,
  activate,
  ledgers,
  adminList,
  adminSummary,
  adminLedger,
  grant,
  revoke,
  pickerUsers,
  pickerModels
}
export default rewardCardsAPI
