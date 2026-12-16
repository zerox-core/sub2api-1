// @vitest-environment jsdom
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { usePreviewStore, day } from '../store'
import { findPerson } from '../community'

beforeEach(() => setActivePinia(createPinia()))

describe('preview transfers', () => {
  it('matches verified contacts and validates the entire batch before locking', () => {
    const p = usePreviewStore()
    expect(findPerson(' XiaHe@example.test ')?.id).toBe(1002)
    expect(findPerson('1002')?.id).toBe(1002)
    expect(findPerson('100')).toBeUndefined()
    const card = p.sealed[1]
    const proof = { password: '123456' }
    expect(p.transfer([card.id], 1001, proof)).toBeTruthy()
    expect(p.transfer([card.id, card.id], 1002, proof)).toBeTruthy()
    expect(p.changePassword('123456', '123123', '123456')).toBe(false)
    expect(p.changePassword('123456', '123123', '123123')).toBe(true)
    expect(p.transfer([card.id], 1002, proof)).toBe('wrongPassword')
    expect(card.status).toBe('sealed')
    expect(p.transfer([card.id], 1002, { password: '123123' })).toBe('')
    expect(card.status).toBe('transfer_pending')
    p.unpack(card)
    expect(p.manage([card.id], 'list', [800])).toBe(false)
    expect(p.transfer([card.id], 1002, { simulatedPasskey: true })).toBeTruthy()
    p.respond(2, 'accepted')
    expect(card.status).toBe('transfer_pending')
    p.respond(2, 'accepted', true)
    p.respond(2, 'revoked')
    expect(card.status).toBe('gifted')
  })
  it.each(['revoked', 'rejected', 'expired'] as const)('returns all locked cards when %s', (state) => {
    const p = usePreviewStore()
    const batch = p.sealed.slice(0, 2)
    p.transfer(
      batch.map((c) => c.id),
      1002,
      { simulatedPasskey: true },
    )
    if (state === 'expired') p.tick(p.now + day)
    else p.respond(2, state, state === 'rejected')
    expect(batch.every((c) => c.status === 'sealed')).toBe(true)
    expect(p.transfers[0].state).toBe(state)
  })
  it('accepts incoming cards once and shares the result across the inbox and chat', () => {
    const p = usePreviewStore()
    const count = p.sealed.length
    p.respond(1, 'revoked')
    expect(p.pendingCount).toBe(2)
    p.respond(1, 'accepted')
    p.respond(1, 'accepted')
    expect(p.pendingCount).toBe(1)
    expect(p.sealed.length).toBe(count + 1)
    expect(p.transfers[0].id).toBe(p.messages[1].transferId)
    p.resolveRequest(1005, true)
    expect(p.pendingCount).toBe(0)
  })
})

describe('preview market', () => {
  it('executes a selected offer and sweeps cheapest external stock with paid funds only', () => {
    const p = usePreviewStore()
    const id = p.sealed.find((c) => c.sku === 0)!.id
    p.manage([id], 'list', [1])
    const { balance, bonus_balance } = p.user
    const offer = p.book(0)[3]
    expect(p.sweep(0, 1, offer.price, true, offer.id).total).toBe(offer.price)
    expect(p.sweep(0, 3, 10000, true).total).toBe(825 * 2 + 845)
    expect(p.user.balance).toBe(balance - offer.price - 825 * 2 - 845)
    expect(p.user.bonus_balance).toBe(bonus_balance)
    expect(p.listed[0].id).toBe(id)
    expect(p.entries[0].paid).toBe(-2495)
  })
  it('leaves stock, ledger and funds untouched on failure', () => {
    const p = usePreviewStore()
    p.user.balance = 500
    const before = JSON.stringify([p.cards, p.user, p.entries, p.book(0)])
    expect(p.sweep(0, 1, 10000, true).error).toBe('noFunds')
    expect(p.sweep(0, 1000, 10000, true).error).toBe('outOfStock')
    expect(p.manage([p.sealed[0].id, p.active[0].id], 'list', [4, 3])).toBe(false)
    expect(JSON.stringify([p.cards, p.user, p.entries, p.book(0)])).toBe(before)
  })
  it('reprices and settles a seller exactly once', () => {
    const p = usePreviewStore()
    const ids = p.sealed.slice(0, 2).map((c) => c.id)
    const before = p.user.balance
    p.manage(ids, 'list', [123, 456])
    p.manage([...ids].reverse(), 'reprice', [555, 888])
    p.simulateSale(ids[0])
    p.simulateSale(ids[0])
    expect(p.user.balance).toBe(before + 888)
    expect(p.manage([ids[1]], 'remove')).toBe(true)
    expect(p.listed).toHaveLength(0)
  })
})
