import { apiClient } from './client'

export type RewardCardTheme = 'obsidian-gold' | 'holo-prism' | 'cyber-cyan'
export type RewardCardStatus = 'pending_claim' | 'active' | 'exhausted' | 'expired' | 'revoked'
export type EmailPolicy = 'login_email' | 'notify_emails' | 'both' | 'none'

export interface ModelTokenCard {
  id: number
  user_id: number
  title: string
  display_label?: string
  card_code?: string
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
  weight_policy_version?: number
  starts_at?: string | null
  claimed_at?: string | null
  revoked_at?: string | null
  expires_at: string | null
  created_by?: number
  created_at?: string
  updated_at?: string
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
  covered_cost: number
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
  priority: number
  require_claim: boolean
  expires_at: string | null
  notify_in_app: boolean
  email_policy: EmailPolicy
}

export interface AdminRewardCardQuery {
  user_id?: number
  status?: RewardCardStatus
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

export async function ledgers(id: number, limit = 20, offset = 0) {
  const { data } = await apiClient.get<{ ledgers: ModelTokenCardLedger[]; total: number }>(
    `/reward-cards/${id}/ledgers`,
    { params: { limit, offset } }
  )
  return data
}

export async function adminList(query: AdminRewardCardQuery = {}) {
  const { data } = await apiClient.get<{ items: ModelTokenCard[]; total: number }>(
    '/admin/reward-cards',
    { params: { page: 1, page_size: 20, ...query } }
  )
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
  ledgers,
  adminList,
  grant,
  revoke,
  pickerUsers,
  pickerModels
}
export default rewardCardsAPI
