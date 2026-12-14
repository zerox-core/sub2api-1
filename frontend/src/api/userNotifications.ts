import { apiClient } from './client'

export interface UserNotification {
  id: number
  user_id: number
  event_type: string
  title: string
  content: string
  notify_mode: 'silent' | 'popup'
  metadata: {
    card_id?: number
    action?: string
    [key: string]: unknown
  } | null
  read_at: string | null
  created_at: string
  expires_at?: string | null
}

export async function list(limit = 30) {
  const { data } = await apiClient.get<{ notifications: UserNotification[]; unread_count: number }>(
    '/user-notifications',
    { params: { limit } }
  )
  return data
}

export async function markRead(id: number) {
  const { data } = await apiClient.post<{ ok: boolean }>(`/user-notifications/${id}/read`)
  return data
}

export async function markAllRead() {
  const { data } = await apiClient.post<{ ok: boolean }>('/user-notifications/read-all')
  return data
}

export const userNotificationsAPI = { list, markRead, markAllRead }
export default userNotificationsAPI
