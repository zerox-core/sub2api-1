import type { AxiosAdapter, InternalAxiosRequestConfig } from 'axios'
import { usePreviewStore, models, series, day } from './store'
import { previewUser } from './session'
import { usageData } from './usage'
import { adminResponse } from './admin'

const created = new Date().toISOString()
const expires = new Date(Date.now() + 28 * day).toISOString()
const settings = {
  site_name: 'Sub2API',
  version: '1.0.0',
  site_logo: '',
  custom_menu_items: [],
  custom_endpoints: [],
  registration_enabled: true,
  subscription_enabled: true,
  affiliate_enabled: true,
  available_channels_enabled: true,
  channel_monitor_mode: 'v1',
  channel_monitor_enabled: true,
  payment_enabled: true,
  risk_control_enabled: true,
  plugin_management_enabled: true,
  model_plaza_enabled: true,
  ops_monitoring_enabled: true,
  ops_monitoring_default_interval_seconds: 60,
  email_verify_enabled: false,
  default_concurrency: 10,
  default_balance: 0,
  totp_enabled: false,
  default_subscriptions: [],
  registration_email_suffix_whitelist: [],
  backend_mode_enabled: false,
  api_base_url: location.origin,
  site_subtitle: 'Local preview',
  payment_balance_disabled: false,
}
const groups = ['openai', 'anthropic', 'gemini'].map((platform, i) => ({
  id: i + 1,
  platform,
  name: ['OpenAI Plus', 'Claude Pro', 'Gemini Studio'][i],
  description: models[[1, 0, 2][i]],
  rate_multiplier: 1,
  status: 'active',
  subscription_type: i === 1 ? 'subscription' : 'standard',
  is_exclusive: false,
  allow_batch_image_generation: true,
  account_count: 1,
  sort_order: i,
  daily_limit_usd: 30,
  weekly_limit_usd: 120,
  monthly_limit_usd: 400,
  created_at: created,
  updated_at: created,
}))
let keySerial = 3
function respond(config: InternalAxiosRequestConfig) {
  const p = usePreviewStore()
  const user = previewUser()
  const path = (config.url ?? '').split('?')[0].replace(/^\/api\/v1/, '')
  const params = config.params ?? {}
  const body = typeof config.data === 'string' ? JSON.parse(config.data) : (config.data ?? {})
  const method = config.method ?? 'get'
  const page = Number(params.page) || 1
  const size = Number(params.page_size) || 20
  function paginate<T>(items: T[]) {
    return {
      items: items.slice((page - 1) * size, page * size),
      page,
      page_size: size,
      total: items.length,
      pages: Math.ceil(items.length / size),
    }
  }
  if (path === '/settings/public' || path === '/admin/settings') {
    if (method === 'put') Object.assign(settings, body)
    return settings
  }
  if (['/auth/me', '/user', '/user/profile'].includes(path)) return user
  if (path === '/user/platform-quotas') return { platform_quotas: [] }
  if (path === '/user/aff')
    return {
      aff_code: 'DEMO',
      invitees: [],
      aff_count: 0,
      aff_quota: 0,
      aff_history_quota: 0,
      aff_frozen_quota: 0,
      effective_rebate_rate_percent: 10,
    }
  if (path === '/user/passkeys') return []
  if (path === '/groups/available' || path === '/admin/groups/all') return groups
  if (path === '/groups/rates') return {}
  if (path === '/keys' || path.startsWith('/keys/')) {
    const id = Number(path.split('/')[2])
    const key = p.keys.find((k) => k.id === id)
    if (method === 'post') {
      const id = ++keySerial
      const next = {
        id,
        key: body.custom_key || 'sk-preview-' + id,
        status: 'active',
        group_id: null,
        use_reward_cards: true,
        ip_whitelist: [],
        ip_blacklist: [],
        quota: 0,
        quota_used: 0,
        created_at: new Date().toISOString(),
        ...body,
      }
      if (body.expires_in_days)
        next.expires_at = new Date(Date.now() + body.expires_in_days * day).toISOString()
      p.keys.unshift(next)
      return next
    }
    if (key && method === 'delete') {
      p.keys = p.keys.filter((k) => k.id !== id)
      return {}
    }
    if (key && method !== 'get') Object.assign(key, body, body.reset_quota ? { quota_used: 0 } : {})
    const keys = p.keys.map((k) => ({
      user_id: user.id,
      last_used_ip: '192.0.2.8',
      last_used_at: created,
      current_concurrency: 0,
      rate_limit_5h: 0,
      rate_limit_1d: 0,
      rate_limit_7d: 0,
      usage_5h: 0,
      usage_1d: 0,
      usage_7d: 0,
      ...k,
      group: groups.find((g) => g.id === k.group_id),
    }))
    return id
      ? keys.find((k) => k.id === id)
      : paginate(
          keys.filter(
            (k) =>
              (!params.search || k.name.toLowerCase().includes(params.search.toLowerCase())) &&
              (!params.group_id || Number(k.group_id) === Number(params.group_id)) &&
              (!params.status || params.status === k.status),
          ),
        )
  }
  if (/^\/(admin\/)?(usage|dashboard)(\/|$)/.test(path)) {
    if (path.endsWith('/search-users')) return [user]
    if (path.endsWith('/search-api-keys')) return p.keys
    if (path.includes('/errors') || path.includes('cleanup-tasks')) return paginate([])
    const result = usageData(path, params)
    return Array.isArray(result) ? paginate(result) : result
  }
  if (path.includes('/reward-cards')) {
    if (path.endsWith('/ledger')) return paginate([])
    if (path.endsWith('picker-users')) return paginate([user])
    if (path.endsWith('picker-models')) return { models: models.map((model) => ({ model })) }
    const id = Number(path.match(/\/(\d+)/)?.[1])
    const card = p.cards.find((c) => c.id === id)
    if (card && path.endsWith('/claim') && card.status === 'pending_claim') p.unpack(card)
    const cards = p.cards
      .filter((c) => ['active', 'pending_claim', 'spent'].includes(c.status))
      .map((c, i) => ({
        id: c.id,
        user_id: user.id,
        title: series[c.sku].name,
        theme: 'holo-prism',
        priority: i + 1,
        model_patterns: series[c.sku].models.map((m) => models[m]),
        platforms: [],
        total_units: series[c.sku].units * 10,
        used_units: (series[c.sku].units - c.left) * 10,
        reserved_units: 0,
        max_covered_cost: c.max_covered_cost ?? null,
        used_covered_cost: c.used_covered_cost ?? 0,
        status: c.status === 'spent' ? 'exhausted' : c.status,
        expires_at: expires,
        created_at: created,
      }))
    if (id) return { card: cards.find((c) => c.id === id) }
    return { cards, ...paginate(cards) }
  }
  const subscriptions = [
    {
      id: 1,
      user_id: user.id,
      user,
      group: groups[1],
      group_id: 2,
      starts_at: created,
      expires_at: expires,
      status: 'active',
      daily_usage_usd: 2,
      weekly_usage_usd: 12,
      monthly_usage_usd: 26,
      created_at: created,
      updated_at: created,
    },
  ]
  const plans = [
    {
      id: 1,
      name: 'Claude Pro',
      group_id: 2,
      price: 29,
      validity_days: 30,
      validity_unit: 'day',
      features: [],
      description: 'Claude Sonnet',
      for_sale: true,
      group_name: groups[1].name,
      group: groups[1],
    },
  ]
  const notices = [
    {
      id: 1,
      title: 'Sub2API · Preview',
      content: 'Claude Sonnet / GPT-6.3 / Gemini 3 Pro',
      status: 'active',
      notify_mode: 'silent',
      created_at: created,
      updated_at: created,
      read_at: created,
    },
  ]
  const monitors = groups.map((g) => ({
    ...g,
    provider: g.platform,
    group_name: g.name,
    primary_model: g.description,
    primary_status: 'operational',
    primary_latency_ms: 128,
    primary_ping_latency_ms: 42,
    availability_7d: 99.9,
    extra_models: [],
    enabled: true,
    interval_seconds: 60,
    timeline: Array.from({ length: 24 }, (_, i) => ({
      checked_at: new Date(Date.now() - (24 - i) * 3600000).toISOString(),
      status: 'operational',
      latency_ms: 128,
      ping_latency_ms: 42,
    })),
  }))
  switch (path) {
    case '/subscriptions':
    case '/subscriptions/active':
      return subscriptions
    case '/subscriptions/progress':
      return subscriptions.map((subscription) => ({ subscription, progress: {} }))
    case '/subscriptions/summary':
      return { active_count: 1, subscriptions }
    case '/user-notifications':
      return { items: [], unread_count: 0 }
    case '/announcements':
      return notices
    case '/redeem/history':
      return paginate([
        {
          id: 1,
          code: 'PREVIEW',
          type: 'balance',
          status: 'used',
          value: 10,
          created_at: created,
          used_at: created,
        },
      ])
    case '/redeem':
      return { message: 'Preview', type: 'balance', value: 0, new_balance: user.balance }
    case '/channels/available':
      return [
        {
          name: 'Studio',
          description: 'Global',
          platforms: groups.map((g) => ({
            platform: g.platform,
            groups: [g],
            supported_models: [{ name: g.description, platform: g.platform, pricing: null }],
          })),
        },
      ]
    case '/channel-monitors':
    case '/admin/channel-monitors':
      return paginate(monitors)
    case '/admin/groups':
      return paginate(groups)
    case '/admin/subscriptions':
      return paginate(subscriptions)
    case '/admin/announcements':
      return paginate(notices)
    case '/payment/plans':
    case '/admin/payment/plans':
      return plans
    case '/payment/checkout-info':
      return { plans, methods: {}, limits: {}, balance_disabled: false }
    case '/payment/orders/my':
    case '/admin/payment/orders':
      return paginate([
        {
          id: 1,
          user,
          user_id: user.id,
          amount: 29,
          pay_amount: 29,
          status: 'completed',
          created_at: created,
          payment_type: 'alipay',
          order_type: 'subscription',
        },
      ])
    case '/payment/config':
    case '/admin/payment/config':
      return { enabled: true, payment_methods: [], enabled_payment_types: [] }
    case '/model-plaza':
      return {
        models: models.map((name) => ({ name, model: name, groups: [], providers: [] })),
        groups: [],
        platforms: [],
      }
  }
  return adminResponse(path, groups, paginate)
}

export const mockAdapter: AxiosAdapter = async (config) => ({
  config,
  status: 200,
  statusText: 'OK',
  headers: {},
  data: { code: 0, message: 'OK', data: JSON.parse(JSON.stringify(respond(config) ?? {})) },
})
