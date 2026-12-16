import { previewUser } from './session'
import { usePreviewStore } from './store'

type Group = { id: number; name: string; platform: string }
const now = new Date().toISOString()
const base = { id: 1, status: 'active', created_at: now, updated_at: now }
const plugin = {
  name: 'Studio Connector',
  version: '1.0.0',
  author: 'Sub2API',
  description: 'Local preview',
  capabilities: [{ id: 'chat', platform: 'openai', account_type: 'apikey' }],
  requires: { sub2api: '1.0.0', plugin_protocol: 1, transport_api: 1, ui_bridge: 1 },
  ui: { entrypoint: '' },
}
export function adminResponse(path: string, groups: Group[], page: (rows: unknown[]) => unknown) {
  const user = previewUser()
  const preview = usePreviewStore()
  const proxy = {
    ...base,
    name: 'Singapore',
    host: '192.0.2.1',
    port: 8080,
    protocol: 'http',
    account_count: 1,
  }
  const metrics = {
    requests: 128,
    success: 127,
    errors: 1,
    success_rate: 99.2,
    tokens: 640000,
    latency: { p50: 123, p95: 251, p99: 428 },
    ttft: { p50: 82, p95: 119, p99: 193 },
  }
  if (path.includes('channel-monitor-v2')) {
    const latency = { sample_count: 128, p50_ms: 120, p95_ms: 240, avg_ms: 150 }
    const values = {
      request_count: 128,
      success_requests: 127,
      error_requests: 1,
      token_count: 640000,
      rpm: 2,
      tpm: 10000,
      error_rate: 0.0078,
      cache_rate: 0.42,
      ttft: latency,
      duration: latency,
    }
    const health = {
      overall: 'healthy',
      error_rate: 'healthy',
      ttft: 'healthy',
      minimum_sample: 5,
      score: 97,
    }
    const coverage = {
      coverage_complete: true,
      data_through: now,
      computed_at: now,
      bucket_seconds: 300,
      requested_start: now,
      coverage_start: now,
      aggregation_lag_seconds: 0,
    }
    const trend = Array.from({ length: 18 }, (_, i) => ({
      bucket_start: new Date(Date.now() - (18 - i) * 300000).toISOString(),
      metrics: values,
      health,
    }))
    const config = {
      version: 1,
      enabled: true,
      refresh_interval_seconds: 60,
      group_ids: groups.map((g) => g.id),
      platforms: groups.map((g) => ({ platform: g.platform, enabled: true, models: [] })),
      health_thresholds: {
        minimum_sample: 5,
        warning_error_rate: 0.03,
        critical_error_rate: 0.1,
        target_ttft_ms: 200,
        warning_ttft_ms: 500,
        critical_ttft_ms: 2000,
        warning_cache_rate: 0.2,
        critical_cache_rate: 0.1,
        error_weight: 50,
        ttft_weight: 30,
        cache_weight: 20,
      },
    }
    if (path.endsWith('/config')) return config
    const items = path.endsWith('/matrix')
      ? groups.map((g) => ({
          platform: g.platform,
          group_id: g.id,
          group_name: g.name,
          metrics: values,
          health,
          buckets: trend,
        }))
      : []
    return {
      items,
      config,
      coverage,
      metrics: values,
      health,
      trend,
      groups,
      models: [],
      platforms: groups.map((g) => ({ value: g.platform, label: g.platform, request_count: 128 })),
    }
  }
  switch (path) {
    case '/admin/system/version':
      return { version: '1.0.0', build_type: 'preview' }
    case '/admin/system/check-updates':
      return { current_version: '1.0.0', latest_version: '1.0.0', has_update: false }
    case '/admin/prompt-audit/runtime':
      return {
        effective_mode: 'observe',
        worker_active: 1,
        worker_total: 2,
        queue: { active: 0 },
        queue_capacity: 100,
        database_status: 'ok',
        redis_status: 'ok',
        active_config_version: 1,
        expected_config_version: 1,
      }
    case '/admin/compliance':
      return { required: false, version: '1' }
    case '/admin/users':
      return page([
        user,
        { ...user, id: 1002, role: 'user', username: 'Studio', email: 'studio@example.test' },
      ])
    case '/admin/accounts':
      return page(
        groups.map((g) => ({
          ...base,
          id: g.id,
          name: g.name,
          type: 'apikey',
          platform: g.platform,
          credentials: {},
          extra: {},
          concurrency: 10,
          priority: 1,
          rate_multiplier: 1,
          schedulable: true,
          current_concurrency: 0,
          group_ids: [g.id],
          groups: [g],
          proxy_id: 1,
          proxy,
          account_groups: [],
        })),
      )
    case '/admin/accounts/today-stats/batch':
      return { stats: {} }
    case '/admin/users/1001/api-keys':
      return page(preview.keys)
    case '/admin/groups/usage-summary':
    case '/admin/groups/capacity-summary':
      return groups.map((g) => ({
        group_id: g.id,
        total_accounts: 1,
        available_accounts: 1,
        total_concurrency: 10,
        current_concurrency: 0,
        today_cost: 0,
        total_cost: 0,
      }))
    case '/admin/proxies':
      return page([proxy])
    case '/admin/proxies/all':
      return [proxy]
    case '/admin/channels':
      return page([
        {
          ...base,
          name: 'Studio',
          description: 'Global',
          groups,
          group_ids: [1, 2, 3],
          model_pricing: [],
          model_mapping: {},
          pricing: [],
        },
      ])
    case '/admin/redeem-codes':
      return page([{ ...base, code: 'PREVIEW-2026', type: 'balance', value: 10, status: 'unused' }])
    case '/admin/promo-codes':
      return page([{ ...base, code: 'STUDIO', bonus_amount: 5, max_uses: 100, used_count: 2 }])
    case '/admin/plugins':
      return [
        {
          ...base,
          ...plugin,
          plugin_key: 'studio',
          manifest: { ...plugin, id: 'studio', schema_version: 1 },
          installed_at: now,
          state: 'enabled',
          bindings: [],
          signature_status: 'trusted',
          binary_sha256: '00000000',
          runtime_healthy: true,
          compatibility: { compatible: true, tested: true, status: 'compatible' },
        },
      ]
    case '/admin/audit-logs':
      return page([
        {
          ...base,
          admin_id: user.id,
          admin_email: user.email,
          action: 'update',
          resource_type: 'group',
          resource_id: '1',
          method: 'PUT',
          path: '/admin/groups/1',
          status_code: 200,
          ip_address: '192.0.2.8',
        },
      ])
    case '/admin/risk-control/config':
      return {
        enabled: true,
        mode: 'monitor',
        api_keys: [],
        group_ids: [],
        thresholds: {},
        categories: [],
        rules: [],
      }
    case '/admin/risk-control/status':
      return { enabled: true, api_keys: [], workers: 2 }
    case '/admin/backups':
      return [
        { ...base, id: 'demo', status: 'completed', file_name: 'preview.sql.gz', size_bytes: 102400 },
      ]
    case '/admin/payment/dashboard':
      return {
        today_amount: { USD: 29 },
        total_amount: { USD: 29 },
        avg_amount: { USD: 29 },
        today_count: 1,
        total_count: 1,
        daily_series: [],
        payment_methods: [],
        top_users: {},
      }
    case '/admin/dashboard/users-usage':
      return { usage: {} }
    case '/admin/ops/dashboard/snapshot-v2':
      return {
        overview: metrics,
        throughput_trend: { points: [] },
        error_trend: { points: [] },
        latency_histogram: { buckets: [] },
        error_distribution: { items: [] },
      }
    case '/admin/ops/alert-rules':
    case '/admin/payment/providers':
    case '/admin/payment/channels':
    case '/admin/user-attributes':
    case '/admin/tls-fingerprint-profiles':
    case '/admin/error-passthrough-rules':
    case '/admin/channel-monitor-templates':
    case '/admin/accounts/upstream-billing-rates':
      return []
    default:
      return page([])
  }
}
