import { describe, expect, it } from 'vitest'
import {
  calculateRewardGrantSuggestion,
  formatDualBound,
  formatLedgerCostAmount,
  parseDecimal,
  remainingCost,
  validateMaxCoveredCostInput,
} from '@/utils/rewardCard'

describe('reward card grant calculator', () => {
  it.each([
    ['50', 5_000_000, '2.50'],
    ['50.50', 5_050_000, '2.53'],
    ['100', 20_000_000, '10.00'],
    ['499', 99_800_000, '49.90'],
    ['500', 150_000_000, '75.00'],
    ['1000', 300_000_000, '150.00'],
  ])('calculates %s RMB with integer-cent math', (rmb, tokens, cost) => {
    expect(calculateRewardGrantSuggestion(rmb)).toMatchObject({ tokens, maxCoveredCost: cost })
  })

  it('rejects malformed or non-positive amounts', () => {
    expect(calculateRewardGrantSuggestion('')).toBeNull()
    expect(calculateRewardGrantSuggestion('0')).toBeNull()
    expect(calculateRewardGrantSuggestion('1.234')).toBeNull()
  })
})

describe('dual-bound helpers', () => {
  it('accepts decimal strings and numbers and computes remaining cap', () => {
    expect(parseDecimal('10.25')).toBe(10.25)
    expect(formatDualBound('2.50', 10)).toEqual({ used: 2.5, max: 10, remaining: 7.5, unlimited: false })
    expect(remainingCost(10, '2.50', 1)).toBe(6.5)
  })

  it('keeps null caps unlimited', () => {
    expect(formatDualBound(2, null)).toEqual({ used: 2, max: null, remaining: null, unlimited: true })
    expect(remainingCost(null, 2)).toBeNull()
  })

  it('formats micro-dollar ledger amounts without truncating to $0.00', () => {
    expect(formatLedgerCostAmount('0.00012345')).toBe('$0.00012345')
    expect(formatLedgerCostAmount('0.5')).toBe('$0.50')
    expect(formatLedgerCostAmount(0)).toBe('$0.00')
    expect(formatLedgerCostAmount('1.25000000')).toBe('$1.25')
  })

  it('validates optional max_covered_cost input against NUMERIC(20,8) bounds', () => {
    expect(validateMaxCoveredCostInput('')).toEqual({ valid: true, normalized: null })
    expect(validateMaxCoveredCostInput('  12.34567890 ')).toEqual({ valid: true, normalized: '12.34567890' })
    expect(validateMaxCoveredCostInput('abc').valid).toBe(false)
    expect(validateMaxCoveredCostInput('-5').valid).toBe(false)
    expect(validateMaxCoveredCostInput('0').valid).toBe(false)
    expect(validateMaxCoveredCostInput('1.123456789').valid).toBe(false)
    expect(validateMaxCoveredCostInput('1000000000000').valid).toBe(false)
  })
})
