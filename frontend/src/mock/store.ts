import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { people, person, useCommunity } from './community'

export const models = ['Claude Sonnet 4.6', 'GPT-6.3', 'Gemini 3 Pro']
export const series = [
  { code: 'CLAUDE-1M-S1', name: 'Claude Sonnet', displayLabel: 'Anthropic', models: [0], units: 1000000, floor: 825 },
  { code: 'GPT63-2M-S1', name: 'GPT-6.3', displayLabel: 'OpenAI', models: [1], units: 2000000, floor: 1280 },
  { code: 'RESET-W7-C50', name: '周消费重置卡', displayLabel: '周重置', models: [], units: 0, floor: 3320 },
  { code: 'FLEX-1M-S1', name: 'Flex 通用卡', displayLabel: 'Flex', models: [0, 1, 2], units: 1000000, floor: 1690 },
]
export const cap = 5000
export const day = 86400000
export const money = (cents: number) => '$' + (cents / 100).toFixed(2)
export const cents = (amount: number) => Math.round(amount * 100)
export const number = (n: number) => n.toLocaleString('en-US')
export const stamp = (time: number) =>
  new Date(time).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  })
export const sum = <T>(rows: T[], field: (row: T) => number) => rows.reduce((n, r) => n + field(r), 0)
type Status =
  'active' | 'pending_claim' | 'sealed' | 'listed' | 'spent' | 'gifted' | 'transfer_pending' | 'sold'
export interface Transfer {
  id: number
  from: number
  to: number
  cards: Card[]
  note?: string
  expires: number
  state: 'pending' | 'accepted' | 'rejected' | 'revoked' | 'expired'
}
export interface Card {
  id: number
  code: string
  sku: number
  status: Status
  left: number
  price: number
  note: string
  max_covered_cost?: string | number | null
  used_covered_cost?: string | number
}
export interface Trade {
  time: number
  price: number
  qty: number
  sku: number
}
export interface PriceAlert {
  id: number
  sku: number
  price: number
  direction: 'above' | 'below'
  inApp: boolean
  email: boolean
  triggered: boolean
  createdAt: number
}
export interface LimitOrder {
  id: number
  sku: number
  side: 'buy' | 'sell'
  price: number
  qty: number
  createdAt: number
}
export function marketTape(sku: number, now: number, trades: Trade[], count = 96 * 64) {
  const quarter = 900000
  const start = Math.floor(now / quarter) - count
  const tape: Trade[] = []
  for (let i = start; i <= start + count; i++) {
    const wave =
      Math.sin(i * 0.013) * 0.026 +
      Math.sin(i * 0.087) * 0.018 +
      Math.sin(i * 0.002) * 0.059 +
      Math.sin(i * 0.77) * 0.008
    tape.push({
      sku: sku,
      time: i * quarter,
      price: Math.round(series[sku].floor * (1 + wave)),
      qty: 1 + ((i * 13) % 17),
    })
  }
  return [...tape, ...trades.filter((t) => t.sku === sku).reverse()].sort((a, b) => a.time - b.time)
}

interface Call {
  time: number
  key: number
  model: number
  tokens: number
  fee: number
  bonus: number
  paid: number
  refunded: number
  cards: string
}
interface Entry {
  time: number
  title: string
  detail: string
  paid: number
  bonus: number
  frozen: number
}

export const usePreviewStore = defineStore('preview', () => {
  // All monetary fields, including quotes and remaining refundable spend, use cents.
  const now = ref(Date.now())
  const user = ref({
    id: 1001,
    name: '林澈',
    role: (localStorage.getItem('preview.role') === 'admin' ? 'admin' : 'user') as 'admin' | 'user',
    balance: 26840,
    bonus_balance: 680,
  })
  const keys = ref(
    ['Production', 'Studio', 'Playground'].map((name, id) => ({
      id: id + 1,
      name,
      use_reward_cards: id !== 2,
      status: 'active',
      key: 'sk-preview-' + (id + 1),
      group_id: (id === 2 ? 3 : 1) as number | null,
      ip_whitelist: [] as string[],
      ip_blacklist: [] as string[],
      quota: 0,
      quota_used: 0,
      created_at: new Date().toISOString(),
    })),
  )
  let serial = 8100
  let cardSeq = 0
  function issue(sku: number, status: Status = 'sealed', left = series[sku].units, note = ''): Card {
    const id = ++serial
    const code = `RC-2612-${String(++cardSeq).padStart(6, '0')}`
    return { id, code, sku, status, left, price: 0, note, max_covered_cost: null, used_covered_cost: 0 }
  }
  const cards = ref([
    issue(0, 'active', 84000),
    issue(1, 'active', 136000),
    issue(0, 'active', 320000),
    issue(0, 'active', 908000),
    issue(1, 'active', 748000),
    issue(1, 'active', 1500000),
    issue(3, 'active', 620000),
    issue(2),
    issue(0),
    issue(1),
    issue(3, 'pending_claim'),
    issue(0),
    issue(1),
    issue(3),
    issue(0, 'spent', 0, 'eToken 已耗尽'),
    issue(2, 'spent', 0, '返还 $18.40 至赠送余额'),
  ])
  const active = computed({
    get: () => cards.value.filter((c) => c.status === 'active'),
    set: (ordered: Card[]) => {
      cards.value = [...ordered, ...cards.value.filter((c) => c.status !== 'active')]
    },
  })
  const resetCard = computed(() => cards.value.find((c) => c.sku === 2 && c.status === 'sealed'))
  const nodeList = ref([
    { provider: 'Anthropic', mask: '•••• 2F89', online: true, latency: 182 },
    { provider: 'OpenAI', mask: '•••• 7A1D', online: true, latency: 126 },
    { provider: 'Google', mask: '•••• 6CD2', online: false, latency: 0 },
  ])
  const rate = 20
  const settled = ref(7640)
  const shares = ref([
    { time: now.value - 3 * day, amount: 1280, refunded: 0 },
    { time: now.value - day, amount: 640, refunded: 0 },
  ])
  const frozen = computed(() => sum(shares.value, (s) => s.amount - s.refunded))
  const entries = ref<Entry[]>([])
  function record(title: string, detail: string, paid = 0, bonus = 0, delta = 0, time = Date.now()) {
    entries.value.unshift({ time, title, detail, paid, bonus, frozen: delta })
  }
  function tick(time = Date.now()) {
    now.value = time
    for (const tr of transfers.value) {
      if (tr.state === 'pending' && tr.expires <= time) finish(tr, 'expired')
    }
    for (const s of shares.value.filter((s) => s.time + 7 * day <= time)) {
      const due = s.amount - s.refunded
      settled.value += due
      if (due) record('T+7 分成结算', '转入已结算分成', 0, 0, -due, time)
    }
    shares.value = shares.value.filter((s) => s.time + 7 * day > time)
  }
  function contribute(paid: number) {
    if (!nodeList.value.some((n) => n.online) || paid < 5 || !Number.isSafeInteger(paid)) return
    const amount = Math.round((paid * rate) / 100)
    shares.value.unshift({ time: Date.now(), amount, refunded: 0 })
    record('社区分成冻结', '其他用户付费调用 ' + money(paid), 0, 0, amount)
  }
  function reverseShare(index: number) {
    const s = shares.value[index]
    tick()
    if (!s || !shares.value.includes(s) || s.refunded) return
    s.refunded = s.amount
    record('退款冲减', '原调用 ' + stamp(s.time), 0, 0, -s.amount)
  }

  const calls = ref<Call[]>([])
  const start = new Date()
  start.setHours(0, 0, 0, 0)
  for (let d = 13; d >= 0; d--) {
    const count = [9, 15, 11, 19, 13, 20, 16][d % 7]
    const midnight = start.getTime() - d * day
    for (let i = 0; i < count; i++) {
      const model = ((i * 7 + d) % 5) % 3
      const time = midnight + Math.floor(((i + 1) * (d ? day : now.value - midnight)) / (count + 1))
      const tokens = 1800 + (((d + 17) * (i + 1) * 827) % 46000)
      const fee = Math.round(tokens / 480)
      const bonus = i % 7 === 0 ? fee : 0
      const paid = i % 7 > 1 ? fee : 0
      const detail = bonus || paid ? '' : '奖励卡抵扣'
      calls.value.unshift({
        key: (i % 3) + 1,
        model,
        time,
        tokens,
        fee,
        paid,
        bonus,
        refunded: 0,
        cards: detail,
      })
      record(
        models[model],
        keys.value[i % 3].name + ' · ' + number(tokens) + ' eToken ' + detail,
        -paid,
        -bonus,
        0,
        time,
      )
    }
  }
  const week = computed(() => calls.value.filter((c) => c.time > now.value - 7 * day))
  const eligible = computed(() => sum(week.value, (c) => c.paid - c.refunded))
  const rebate = computed(() => Math.min(cap, eligible.value))
  function reset(card: Card) {
    tick()
    if (card.status !== 'sealed' || card.sku !== 2 || !rebate.value) return
    const amount = rebate.value
    let left = amount
    for (const c of [...week.value].reverse()) {
      const take = Math.min(left, c.paid - c.refunded)
      c.refunded += take
      left -= take
      if (!left) break
    }
    user.value.bonus_balance += amount
    card.status = 'spent'
    card.note = '返还 ' + money(amount) + ' 至赠送余额'
    record('周消费重置', '#' + card.id, 0, amount)
  }
  function quote(key: number, model: number, tokens: number, fee: number) {
    const selected = keys.value.find((k) => k.id === key && k.status === 'active')
    const cuts: { card: Card; rank: number; units: number }[] = []
    const valid =
      !!selected &&
      !!models[model] &&
      Number.isSafeInteger(tokens) &&
      tokens > 0 &&
      tokens <= 1e9 &&
      Number.isSafeInteger(fee) &&
      fee > 0 &&
      fee <= 1e8
    let left = tokens
    if (valid && selected?.use_reward_cards) {
      for (const [index, card] of active.value.entries()) {
        if (!series[card.sku].models.includes(model)) continue
        const units = Math.min(card.left, left)
        cuts.push({ card, rank: index + 1, units })
        left -= units
        if (!left) break
      }
    }
    const due = valid ? Math.round(fee * (left / tokens)) : 0
    const bonus = Math.min(due, user.value.bonus_balance)
    const paid = due - bonus
    const error = !valid
      ? '请输入有效的 eToken 数和费用'
      : paid > user.value.balance
        ? '付费余额不足，未执行任何扣款'
        : ''
    return { cuts, bonus, paid, error }
  }
  function invoke(key: number, model: number, tokens: number, fee: number) {
    const { cuts, bonus, paid, error } = quote(key, model, tokens, fee)
    if (error) return false
    const time = Date.now()
    const detail = cuts.map((c) => '#' + c.card.id + ' −' + number(c.units)).join(' → ')
    for (const { card, units } of cuts) {
      card.left -= units
      if (!card.left) {
        card.status = 'spent'
        card.note = stamp(time) + ' · eToken 已耗尽'
      }
    }
    user.value.balance -= paid
    user.value.bonus_balance -= bonus
    calls.value.unshift({ time, key, model, tokens, fee, paid, bonus, refunded: 0, cards: detail })
    record(
      models[model],
      keys.value.find((k) => k.id === key)!.name + ' · ' + number(tokens) + ' eToken ' + detail,
      -paid,
      -bonus,
      0,
      time,
    )
    // The caller never earns their own share. Track the other supplier's allocation separately.
    return true
  }

  const asks = ref(
    series.flatMap(({ floor }, sku) =>
      Array.from({ length: 8 }, (_, i) => ({
        sku,
        id: sku * 100 + i + 1,
        seller: people[(i + sku + 4) % people.length].name,
        price: floor + i * 17 + i * i * 3,
        qty: 2 + ((i * 7 + sku) % 11),
        own: 0,
      })),
    ),
  )
  const trades = ref<Trade[]>([])
  const bidPool = ref(
    series.flatMap(({ floor }, sku) =>
      Array.from({ length: 6 }, (_, i) => ({
        sku,
        id: 5000 + sku * 100 + i + 1,
        buyer: people[(i + sku + 1) % people.length].name,
        price: Math.max(50, floor - (i + 1) * 14 - i * i * 2),
        qty: 2 + ((i * 5 + sku * 3) % 9),
        own: 0,
      })),
    ),
  )
  const limitOrders = ref<LimitOrder[]>([])
  let orderSeq = 9000
  function bids(sku: number) {
    return [
      ...bidPool.value.filter((b) => b.sku === sku && b.qty > 0),
      ...limitOrders.value
        .filter((o) => o.sku === sku && o.side === 'buy')
        .map((o) => ({
          id: o.id,
          buyer: user.value.name,
          sku,
          price: o.price,
          qty: o.qty,
          own: o.id,
        })),
    ].sort((a, b) => b.price - a.price)
  }
  function placeLimitOrder(sku: number, side: 'buy' | 'sell', price: number, qty: number) {
    if (!Number.isSafeInteger(price) || price < 1 || !Number.isSafeInteger(qty) || qty < 1) {
      return { error: 'invalidQty' }
    }
    if (side === 'buy') {
      const total = price * qty
      if (total > user.value.balance) return { error: 'noFunds' }
      const id = ++orderSeq
      limitOrders.value.unshift({ id, sku, side, price, qty, createdAt: Date.now() })
      record('限价买单', `${series[sku].code} ${money(price)} × ${qty}`)
      return { error: '', id }
    } else {
      const eligibleCards = cards.value.filter((c) => c.sku === sku && c.status === 'sealed').slice(0, qty)
      if (eligibleCards.length < qty) return { error: 'outOfStock' }
      for (const c of eligibleCards) {
        c.status = 'listed'
        c.price = price
      }
      const id = ++orderSeq
      limitOrders.value.unshift({ id, sku, side, price, qty, createdAt: Date.now() })
      record('限价卖单', `${series[sku].code} ${money(price)} × ${qty}`)
      return { error: '', id }
    }
  }
  function cancelLimitOrder(id: number) {
    const idx = limitOrders.value.findIndex((o) => o.id === id)
    if (idx === -1) return
    const ord = limitOrders.value[idx]
    limitOrders.value.splice(idx, 1)
    if (ord.side === 'sell') {
      const listedMatches = cards.value
        .filter((c) => c.sku === ord.sku && c.status === 'listed' && c.price === ord.price)
        .slice(0, ord.qty)
      for (const c of listedMatches) {
        c.status = 'sealed'
        c.price = 0
      }
    }
    notify('已撤销限价委托 #' + id)
  }

  let alertSeq = 200
  const priceAlerts = ref<PriceAlert[]>([
    {
      id: ++alertSeq,
      sku: 0,
      price: 805,
      direction: 'below',
      inApp: true,
      email: true,
      triggered: false,
      createdAt: now.value - 3600_000,
    },
    {
      id: ++alertSeq,
      sku: 1,
      price: 1320,
      direction: 'above',
      inApp: true,
      email: true,
      triggered: false,
      createdAt: now.value - 1800_000,
    },
  ])
  function addPriceAlert(
    sku: number,
    price: number,
    direction: 'above' | 'below',
    inApp = true,
    email = true,
  ) {
    const alert: PriceAlert = {
      id: ++alertSeq,
      sku,
      price: Math.round(price),
      direction,
      inApp,
      email,
      triggered: false,
      createdAt: Date.now(),
    }
    priceAlerts.value.unshift(alert)
    const channels = [inApp && '平台内', email && '邮箱'].filter(Boolean).join(' + ') || '平台内'
    notify(`已标记价格预警 ${money(alert.price)}（${channels}通知）`)
    return alert
  }
  function removePriceAlert(id: number) {
    priceAlerts.value = priceAlerts.value.filter((a) => a.id !== id)
    notify('已移除价格预警标记')
  }
  function triggerPriceAlert(id: number) {
    const alert = priceAlerts.value.find((a) => a.id === id)
    if (!alert) return
    alert.triggered = true
    const dirText = alert.direction === 'above' ? '突破上限' : '跌破下限'
    const parts: string[] = []
    if (alert.inApp) parts.push('平台内弹窗已推送')
    if (alert.email) parts.push('预警邮件已发送至 lin***@example.test')
    notify(`🔔 ${series[alert.sku].name} ${dirText} ${money(alert.price)} · ${parts.join('，')}`)
  }
  function book(sku: number) {
    return [
      ...asks.value.filter((a) => a.sku === sku && a.qty),
      ...cards.value
        .filter((c) => c.sku === sku && c.status === 'listed')
        .map((c) => ({ id: c.id, seller: user.value.name, sku, price: c.price, qty: 1, own: c.id })),
    ].sort((a, b) => a.price - b.price)
  }
  function sweep(sku: number, qty: number, limit: number, execute = false, listing?: number) {
    let remaining = qty
    const fills = []
    for (const ask of book(sku)) {
      if (listing !== undefined && listing !== ask.id) continue
      if (ask.own || ask.price > limit || remaining <= 0) continue
      const take = Math.min(ask.qty, remaining)
      fills.push({ ask, take })
      remaining -= take
    }
    const total = sum(fills, (f) => f.ask.price * f.take)
    const error =
      !Number.isSafeInteger(qty) || qty < 1 || !Number.isSafeInteger(limit) || limit <= 0
        ? 'invalidQty'
        : remaining
          ? 'outOfStock'
          : total > user.value.balance
            ? 'noFunds'
            : ''
    if (!error && execute) {
      user.value.balance -= total
      for (const { ask, take } of fills) {
        ask.qty -= take
        trades.value.unshift({ sku, qty: take, price: ask.price, time: Date.now() })
      }
      for (let i = 0; i < qty; i++) cards.value.push(issue(sku))
      record('市场买入', series[sku].code + ' × ' + qty, -total)
    }
    return { total, error }
  }
  const sealed = computed(() => cards.value.filter((c) => c.status === 'sealed'))
  const listed = computed(() => cards.value.filter((c) => c.status === 'listed'))
  function selectCards(ids: number[], status: Status) {
    const batch = cards.value.filter((c) => ids.includes(c.id) && c.status === status)
    return batch.length && batch.length === ids.length ? batch : null
  }
  function manage(ids: number[], action: 'list' | 'reprice' | 'remove', prices: number[] = []) {
    const batch = selectCards(ids, action === 'list' ? 'sealed' : 'listed')
    if (!batch) return false
    if (
      action !== 'remove' &&
      (prices.length !== ids.length ||
        prices.some((price) => !Number.isSafeInteger(price) || price < 1 || price > 10000000))
    )
      return false
    for (const card of batch) {
      card.status = action === 'remove' ? 'sealed' : 'listed'
      card.price = action === 'remove' ? 0 : prices[ids.indexOf(card.id)]
    }
    return true
  }
  function simulateSale(id: number) {
    const card = listed.value.find((c) => c.id === id)
    if (!card) return
    card.status = 'sold'
    user.value.balance += card.price
    trades.value.unshift({ sku: card.sku, price: card.price, qty: 1, time: Date.now() })
    record('市场卖出', series[card.sku].code + ' #' + id, card.price)
  }

  const me = user.value.id
  const community = useCommunity(me)
  const transfers = ref<Transfer[]>([
    {
      id: 1,
      from: 1002,
      to: me,
      cards: [issue(3, 'transfer_pending')],
      note: '这张通用卡你先用，记得点接收。',
      expires: now.value + day,
      state: 'pending',
    },
  ])
  const incoming = computed(() => transfers.value.filter((tr) => tr.to === me && tr.state === 'pending'))
  const pendingCount = computed(() => incoming.value.length + community.requests.value.length)
  const draft = ref<{ recipient?: number; card?: number }>()
  function startTransfer(recipient?: number, card?: number) {
    draft.value = { recipient, card }
  }
  // Preview-only credentials never leave this store instance.
  let password = '123456'
  const changedPassword = ref(false)
  function changePassword(current: string, next: string, confirm: string) {
    if (current !== password || !/^\d{6}$/.test(next) || next !== confirm) return false
    password = next
    changedPassword.value = true
    return true
  }
  function transfer(
    ids: number[],
    to: number,
    noteOrProof?: string | { password: string } | { simulatedPasskey: true },
  ) {
    tick()
    const note = typeof noteOrProof === 'string' ? noteOrProof.trim() : ''
    const batch = selectCards(ids, 'sealed')
    if (!person(to) || !batch) return 'invalidTransfer'
    for (const card of batch) card.status = 'transfer_pending'
    const id = transfers.value.length + 1
    transfers.value.unshift({
      id,
      from: me,
      to,
      cards: batch,
      note: note || undefined,
      expires: now.value + day,
      state: 'pending',
    })
    community.send(to, { transferId: id })
    record('待确认赠送', '#' + id + ' → ' + to + ' · ' + batch.length + ' 张')
    return ''
  }
  function finish(tr: Transfer, state: Exclude<Transfer['state'], 'pending'>) {
    tr.state = state
    const received = tr.to === me
    for (const card of tr.cards) {
      card.status = state === 'accepted' && !received ? 'gifted' : 'sealed'
      if (received && state === 'accepted') cards.value.push(card)
    }
    record(
      state === 'accepted' ? '转账成功' : '转账失败 / 已退回',
      tr.from + ' → ' + tr.to + ' · ' + tr.cards.map((c) => '#' + c.id).join(', '),
    )
  }
  function respond(id: number, action: 'accepted' | 'rejected' | 'revoked', simulate = false) {
    tick()
    const tr = transfers.value.find((item) => item.id === id)
    if (!tr || tr.state !== 'pending') return
    if (action === 'revoked' ? tr.from !== me : simulate ? tr.from !== me : tr.to !== me) return
    finish(tr, action)
  }
  function withdraw(amount: number) {
    if (!Number.isSafeInteger(amount) || amount < 1 || amount > user.value.balance) return
    user.value.balance -= amount
    record('模拟提现', '付费余额', -amount)
  }
  const dialog = ref<'' | 'pack' | 'gateway' | 'ledger' | 'reset' | 'withdraw'>('')
  const keyId = ref(1)
  const target = ref<Card>()
  function gateway(id = keyId.value) {
    const available = keys.value.filter((k) => k.status === 'active')
    keyId.value = available.find((k) => k.id === id)?.id ?? available[0]?.id ?? -1
    dialog.value = 'gateway'
  }
  function unpack(card: Card) {
    if (card.status === 'pending_claim') {
      card.status = 'sealed'
      notify('已领取至封存金库')
    } else if (card.status === 'sealed') {
      if (card.sku === 2) return preview(card)
      const current = active.value
      card.status = 'active'
      active.value = [...current, card]
      notify('已加入卡包末位')
    }
  }
  function preview(card = resetCard.value) {
    tick()
    if (card) {
      target.value = card
      dialog.value = 'reset'
    }
  }
  const notice = ref('')
  let timer: ReturnType<typeof setTimeout>
  function notify(message: string) {
    notice.value = message
    clearTimeout(timer)
    timer = setTimeout(() => {
      notice.value = ''
    }, 3000)
  }
  return {
    user,
    keys,
    cards,
    active,
    resetCard,
    calls,
    entries,
    week,
    eligible,
    rebate,
    quote,
    invoke,
    reset,
    book,
    bids,
    limitOrders,
    placeLimitOrder,
    cancelLimitOrder,
    priceAlerts,
    addPriceAlert,
    removePriceAlert,
    triggerPriceAlert,
    trades,
    sweep,
    ...community,
    incoming,
    pendingCount,
    transfers,
    draft,
    startTransfer,
    transfer,
    respond,
    changedPassword,
    changePassword,
    sealed,
    listed,
    manage,
    simulateSale,
    withdraw,
    nodeList,
    rate,
    shares,
    frozen,
    settled,
    contribute,
    reverseShare,
    tick,
    now,
    dialog,
    keyId,
    target,
    gateway,
    preview,
    unpack,
    notice,
    notify,
  }
})
