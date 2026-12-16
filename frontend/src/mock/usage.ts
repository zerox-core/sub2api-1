import { models, sum, usePreviewStore } from './store'
import { previewUser } from './session'
import { formatDateLocalInput } from '@/utils/format'

export function usageData(path: string, params: Record<string, string>) {
  const p = usePreviewStore()
  const user = previewUser()
  const today = formatDateLocalInput(new Date())
  const logs = p.calls.map((c, i) => {
    const date = new Date(c.time)
    const input = Math.floor(c.tokens * 0.7)
    return {
      id: p.calls.length - i,
      request_id: 'preview-' + c.time,
      user_id: user.id,
      user,
      api_key_id: c.key,
      api_key: p.keys.find((k) => k.id === c.key),
      model: models[c.model],
      requested_model: models[c.model],
      account_id: 1,
      group_id: 1,
      stream: true,
      input_tokens: input,
      output_tokens: c.tokens - input,
      total_tokens: c.tokens,
      cache_creation_tokens: 0,
      cache_read_tokens: 0,
      cache_creation_cost: 0,
      cache_read_cost: 0,
      input_cost: c.fee / 200,
      output_cost: c.fee / 200,
      total_cost: c.fee / 100,
      actual_cost: (c.paid + c.bonus) / 100,
      paid_balance_charged: c.paid / 100,
      bonus_balance_charged: c.bonus / 100,
      rate_multiplier: 1,
      duration_ms: 820,
      first_token_ms: 136,
      billing_type: 0,
      created_at: date.toISOString(),
      date: formatDateLocalInput(date),
    }
  })
  type Rows = typeof logs
  function totals(rows: Rows) {
    const cost = sum(rows, (r) => r.total_cost)
    return {
      requests: rows.length,
      total_tokens: sum(rows, (r) => r.total_tokens),
      input_tokens: sum(rows, (r) => r.input_tokens),
      output_tokens: sum(rows, (r) => r.output_tokens),
      cache_creation_tokens: 0,
      cache_read_tokens: 0,
      cost,
      account_cost: cost * 0.8,
      actual_cost: sum(rows, (r) => r.actual_cost),
    }
  }
  function summary(rows: Rows) {
    const total = totals(rows)
    const daily = totals(rows.filter((r) => r.date === today))
    return {
      total_requests: total.requests,
      total_tokens: total.total_tokens,
      total_input_tokens: total.input_tokens,
      total_output_tokens: total.output_tokens,
      total_cache_creation_tokens: 0,
      total_cache_read_tokens: 0,
      total_cost: total.cost,
      total_actual_cost: total.actual_cost,
      total_account_cost: total.account_cost,
      today_tokens: daily.total_tokens,
      today_requests: daily.requests,
      today_input_tokens: daily.input_tokens,
      today_output_tokens: daily.output_tokens,
      today_cost: daily.cost,
      today_actual_cost: daily.actual_cost,
      today_account_cost: daily.account_cost,
      today_cache_creation_tokens: 0,
      today_cache_read_tokens: 0,
      average_duration_ms: 820,
      rpm: 4,
      tpm: 15600,
      total_api_keys: p.keys.length,
      active_api_keys: p.keys.filter((k) => k.status === 'active').length,
      total_accounts: 3,
      normal_accounts: 3,
      error_accounts: 0,
      today_new_users: 1,
      total_users: 2,
      active_users: 1,
    }
  }
  const rows = logs.filter(
    (r) =>
      (!params.start_date || r.date >= params.start_date.slice(0, 10)) &&
      (!params.end_date || r.date <= params.end_date.slice(0, 10)) &&
      (!params.api_key_id || r.api_key_id === Number(params.api_key_id)) &&
      (!params.model || r.model === params.model),
  )
  const stats = summary(path.includes('dashboard') ? logs : rows)
  const byModel = models.map((model) => ({ model, ...totals(rows.filter((r) => r.model === model)) }))
  if (path.endsWith('/stats'))
    return { ...stats, ...totals(rows), models: byModel, endpoints: [], groups: [] }
  if (path.endsWith('/models')) return { models: byModel }
  if (path.endsWith('api-keys-usage'))
    return {
      stats: Object.fromEntries(
        p.keys.map((k) => [k.id, summary(logs.filter((r) => r.api_key_id === k.id))]),
      ),
    }
  if (path.endsWith('users-ranking'))
    return { ...stats, ranking: [{ user_id: user.id, ...user, ...totals(rows) }] }
  if (path.includes('dashboard')) {
    const buckets = new Map<string, Rows>()
    for (const r of rows) {
      const bucket =
        r.date +
        (params.granularity === 'hour'
          ? ' ' + String(new Date(r.created_at).getHours()).padStart(2, '0') + ':00'
          : '')
      if (!buckets.has(bucket)) buckets.set(bucket, [])
      buckets.get(bucket)!.push(r)
    }
    const trend = Array.from(buckets, ([date, records]) => {
      const values = totals(records)
      return {
        date,
        ...values,
        tokens: values.total_tokens,
        user_id: user.id,
        email: user.email,
        username: user.username,
      }
    }).reverse()
    return { stats, trend, models: byModel, groups: [] }
  }
  return rows
}
