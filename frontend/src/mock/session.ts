import type { User } from '@/types'
import { usePreviewStore } from './store'

const created = new Date().toISOString()
export function previewUser(): User {
  const { user } = usePreviewStore()
  return {
    id: user.id,
    username: user.name,
    email: 'demo@example.test',
    role: user.role,
    balance: user.balance / 100,
    bonus_balance: user.bonus_balance / 100,
    concurrency: 10,
    status: 'active',
    allowed_groups: null,
    balance_notify_enabled: false,
    balance_notify_threshold: null,
    balance_notify_extra_emails: [],
    created_at: created,
    updated_at: created,
  }
}
