export type DecimalJson = string | number
export type NullableDecimalJson = DecimalJson | null | undefined

export interface RewardGrantSuggestion {
  rechargeCents: number
  tokens: number
  maxCoveredCost: string
  tokensPerRmb: number
  maxCoveredPercent: number
}

export interface DualBoundDisplay {
  used: number
  max: number | null
  remaining: number | null
  unlimited: boolean
}

/** Parse shopspring/decimal JSON without relying on a single wire encoding. */
export function parseDecimal(value: NullableDecimalJson): number | null {
  if (value === null || value === undefined || value === '') return null
  const parsed = typeof value === 'number' ? value : Number(value.trim())
  return Number.isFinite(parsed) ? parsed : null
}

export function formatCostAmount(value: NullableDecimalJson, currency = "$"): string {
  const parsed = parseDecimal(value)
  return parsed === null ? `${currency}0.00` : `${currency}${parsed.toFixed(2)}`
}

/** Format micro-dollar ledger amounts with 2..8 significant fractional digits so small deductions are visible. */
export function formatLedgerCostAmount(value: NullableDecimalJson, currency = "$"): string {
  const parsed = parseDecimal(value)
  if (parsed === null || parsed === 0) return `${currency}0.00`
  const fixed8 = parsed.toFixed(8)
  const [intPart, fracPart = '00'] = fixed8.split('.')
  const trimmed = fracPart.replace(/0+$/, '')
  const decimals = trimmed.length <= 2 ? fracPart.slice(0, 2) : trimmed
  return `${currency}${intPart}.${decimals}`
}

/** Validate optional admin max_covered_cost input (empty => null; otherwise >0, <1e12, <=8 decimals). */
export function validateMaxCoveredCostInput(value: unknown): { valid: boolean; normalized: string | null } {
  const raw = String(value ?? '').trim()
  if (raw === '') return { valid: true, normalized: null }
  if (!/^\d+(?:\.\d{1,8})?$/.test(raw)) return { valid: false, normalized: null }
  const parsed = Number(raw)
  if (!Number.isFinite(parsed) || parsed <= 0 || parsed >= 1_000_000_000_000) {
    return { valid: false, normalized: null }
  }
  return { valid: true, normalized: raw }
}

export function formatDualBound(
  used: NullableDecimalJson,
  max: NullableDecimalJson,
  reserved: NullableDecimalJson = 0,
): DualBoundDisplay {
  const usedValue = Math.max(0, parseDecimal(used) ?? 0)
  const maxValue = parseDecimal(max)
  if (maxValue === null) {
    return { used: usedValue, max: null, remaining: null, unlimited: true }
  }
  const remaining = Math.max(0, maxValue - usedValue - Math.max(0, parseDecimal(reserved) ?? 0))
  return { used: usedValue, max: Math.max(0, maxValue), remaining, unlimited: false }
}

export function remainingCost(
  max: NullableDecimalJson,
  used: NullableDecimalJson,
  reserved: NullableDecimalJson = 0,
): number | null {
  return formatDualBound(used, max, reserved).remaining
}

function parseRmbCents(value: unknown): number | null {
  const raw = String(value ?? '').trim()
  if (!/^\d+(?:\.\d{1,2})?$/.test(raw)) return null
  const [whole, fraction = ''] = raw.split('.')
  const cents = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
  return Number.isSafeInteger(cents) && cents > 0 ? cents : null
}

/** Calculate the grant tier using integer cents throughout the calculation. */
export function calculateRewardGrantSuggestion(value: unknown): RewardGrantSuggestion | null {
  const rechargeCents = parseRmbCents(value)
  if (rechargeCents === null) return null
  const rechargeRmb = rechargeCents / 100
  const tokensPerRmb = rechargeRmb < 100 ? 100_000 : rechargeRmb < 500 ? 200_000 : 300_000
  const maxCoveredPercent = rechargeRmb < 100 ? 5 : rechargeRmb < 500 ? 10 : 15
  const tokens = (rechargeCents * tokensPerRmb) / 100
  const maxCoveredCents = Math.round((rechargeCents * maxCoveredPercent) / 100)
  if (!Number.isSafeInteger(tokens) || !Number.isSafeInteger(maxCoveredCents) || maxCoveredCents <= 0) return null
  return {
    rechargeCents,
    tokens,
    maxCoveredCost: (maxCoveredCents / 100).toFixed(2),
    tokensPerRmb,
    maxCoveredPercent,
  }
}
