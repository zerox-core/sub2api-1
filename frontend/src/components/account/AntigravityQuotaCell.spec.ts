import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { getAntigravityQuota } from '@/api/admin/accounts'
import AntigravityQuotaCell from './AntigravityQuotaCell.vue'

vi.mock('@/api/admin/accounts', () => ({ getAntigravityQuota: vi.fn() }))

const fetchQuota = vi.mocked(getAntigravityQuota)
const snapshot = {
  account_id: 52,
  fetched_at: '2026-11-23 02:42:00',
  source: 'https://daily-cloudcode-pa.googleapis.com',
  groups: [{
    key: 'gemini', display_name: 'Gemini Models', buckets: [
      { bucket_id: 'gemini-weekly', window: 'weekly', reset_time: '', remaining: 0.52989274 },
      { bucket_id: 'gemini-5h', window: '5h', reset_time: '', remaining: 0.31947953 },
    ],
  }],
}

describe('AntigravityQuotaCell', () => {
  it('shows Argon only when its own bucket is returned', async () => {
    fetchQuota.mockResolvedValueOnce({ ...snapshot, groups: [...snapshot.groups, {
      key: 'argon', display_name: 'Gemini 4 Argon', buckets: [
        { bucket_id: 'argon-weekly', window: 'weekly', reset_time: '', remaining: 1 },
      ],
    }] }).mockResolvedValueOnce(snapshot)
    const cell = mount(AntigravityQuotaCell, { props: { accountId: 52 } })
    try {
      await flushPromises()
      expect(cell.text()).toContain('G\u5468 53%')
      expect(cell.text()).toContain('G5h 32%')
      expect(cell.text()).toContain('Argon \u5468 100%')
      expect(cell.text()).not.toContain('Argon 5h')
      expect(cell.attributes('title')).toContain(snapshot.source)
      await cell.get('button').trigger('click')
      await flushPromises()
      expect(cell.text()).not.toContain('Argon')
    } finally {
      cell.unmount()
    }
  })

  it('marks a previous snapshot stale after a failed refresh', async () => {
    fetchQuota.mockResolvedValueOnce(snapshot).mockRejectedValueOnce(new Error('unavailable'))
    const cell = mount(AntigravityQuotaCell, { props: { accountId: 52 } })
    try {
      await flushPromises()
      await cell.get('button').trigger('click')
      await flushPromises()
      expect(fetchQuota).toHaveBeenLastCalledWith(52, true)
      expect(cell.text()).toContain('\u65e7\u6570\u636e')
      expect(cell.text()).toContain('G5h 32%')
    } finally {
      cell.unmount()
    }
  })
})
