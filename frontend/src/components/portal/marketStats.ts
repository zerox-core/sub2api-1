import { day, marketTape, type Trade } from '@/mock/store'

export function marketStats(sku: number, now: number, trades: Trade[]) {
  const tape = marketTape(sku, now, trades, 96).filter((tick) => tick.time >= now - day)
  const change = 100 * (tape[tape.length - 1].price / tape[0].price - 1)
  return { tape, change }
}
