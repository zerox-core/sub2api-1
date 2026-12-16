<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { money, stamp, type LimitOrder, type PriceAlert, type Trade } from '@/mock/store'

interface Bar {
  time: number
  o: number
  h: number
  l: number
  c: number
  v: number
}

const props = withDefaults(
  defineProps<{
    tape?: Trade[]
    bars?: Bar[]
    compact?: boolean
    cnColor?: boolean
    alerts?: PriceAlert[]
    orders?: LimitOrder[]
  }>(),
  {
    compact: false,
    tape: () => [],
    cnColor: false,
    alerts: () => [],
    orders: () => [],
  },
)

const emit = defineEmits<{
  (e: 'update:period', period: Lowercase<PeriodKey>): void
  (e: 'quick-order', payload: { side: 'buy' | 'sell'; price: number }): void
  (
    e: 'add-alert',
    payload: { price: number; direction: 'above' | 'below'; inApp: boolean; email: boolean },
  ): void
  (e: 'remove-alert', id: number): void
}>()

const periods = {
  '15m': 15,
  '1H': 60,
  '4H': 240,
  '1D': 1440,
} as const

type PeriodKey = keyof typeof periods
type SubIndicator = 'VOL' | 'MACD' | 'RSI'
type DragMode = 'none' | 'pan' | 'xscale' | 'yscale' | 'subyscale'
type HitZone = 'main' | 'main-yaxis' | 'sub-yaxis' | 'xaxis'

const period = ref<PeriodKey>('1H')
watch(period, (key) => emit('update:period', key.toLowerCase() as Lowercase<PeriodKey>))
const showMA = ref(true)
const showBOLL = ref(false)
const subMode = ref<SubIndicator>('VOL')

// Interactive viewport state (X zoom/pan + Main Y scale/pan + Sub-pane Y scale)
const defaultVisible = computed(() => (props.compact ? 44 : 68))
const defaultRightPad = computed(() => Math.max(5, Math.round(defaultVisible.value * 0.14)))
const visibleBars = ref(defaultVisible.value)
// Bars from the right edge of real data:
// 0 = latest bar flush with right edge; negative = blank future space to the right of latest bar
const viewOffset = ref(-defaultRightPad.value)
const yAuto = ref(true)
const yScale = ref(1) // >1 zooms out vertically (wider range), <1 zooms in vertically
const yPanOffset = ref(0) // price cents shift when yAuto is false
const subYAuto = ref(true)
const subYScale = ref(1) // >1 zooms out sub-pane (shorter bars), <1 zooms in sub-pane (taller bars)

const MIN_VISIBLE_BARS = 8
const MIN_Y_SCALE = 0.1
const MAX_Y_SCALE = 15
const MIN_SUB_Y_SCALE = 0.12
const MAX_SUB_Y_SCALE = 15

const isCustomView = computed(
  () =>
    Math.abs(visibleBars.value - defaultVisible.value) > 1 ||
    Math.abs(viewOffset.value - -defaultRightPad.value) > 0.5 ||
    !yAuto.value ||
    !subYAuto.value,
)

function clampVisible(val: number): number {
  const total = allBars.value.length
  const maxVis = Math.max(total + 40, 260)
  return Math.max(MIN_VISIBLE_BARS, Math.min(maxVis, val))
}

function clampOffset(offset: number, vis = visibleBars.value): number {
  const total = allBars.value.length
  // Allow dragging left to reveal up to ~78% future blank space on the right
  const minOffset = -Math.max(Math.round(vis * 0.78), 16)
  // Keep at least a few historical bars visible on the right when panning far left into history
  const maxOffset = Math.max(0, total - Math.max(4, Math.round(vis * 0.2)))
  return Math.max(minOffset, Math.min(maxOffset, offset))
}

watch(
  () => [period.value, props.compact],
  () => {
    resetView()
  },
)

function resetView() {
  visibleBars.value = defaultVisible.value
  viewOffset.value = -defaultRightPad.value
  yAuto.value = true
  yScale.value = 1
  yPanOffset.value = 0
  subYAuto.value = true
  subYScale.value = 1
  scheduleDraw()
}

function resetMainYAxis() {
  yAuto.value = true
  yScale.value = 1
  yPanOffset.value = 0
  scheduleDraw()
}

function resetSubYAxis() {
  subYAuto.value = true
  subYScale.value = 1
  scheduleDraw()
}

function resetAllYAxes() {
  yAuto.value = true
  yScale.value = 1
  yPanOffset.value = 0
  subYAuto.value = true
  subYScale.value = 1
  scheduleDraw()
}

function zoomBy(factor: number, anchorRatio = 0.5) {
  const total = allBars.value.length
  const oldVis = visibleBars.value
  const nextVis = clampVisible(oldVis * factor)
  const oldEnd = total - viewOffset.value
  const oldStart = oldEnd - oldVis
  const anchorSlot = oldStart + anchorRatio * oldVis
  const nextStart = anchorSlot - anchorRatio * nextVis
  const nextEnd = nextStart + nextVis
  visibleBars.value = nextVis
  viewOffset.value = clampOffset(total - nextEnd, nextVis)
  scheduleDraw()
}

const canvasRef = ref<HTMLCanvasElement | null>(null)
const containerRef = ref<HTMLElement | null>(null)
const hoverFullIndex = ref(-1)
const cursorStyle = ref<'crosshair' | 'grab' | 'grabbing' | 'ns-resize' | 'ew-resize'>('crosshair')

let pointer: { x: number; y: number } | null = null
let dragMode: DragMode = 'none'
let dragStart = { x: 0, y: 0, offset: 0, vis: 68, yScale: 1, yPan: 0, subYScale: 1 }
let lastLayout = {
  plotW: 400,
  mainTop: 10,
  mainH: 260,
  subTop: 284,
  subH: 90,
  pMin: 0,
  pMax: 100,
  subDisplayMaxV: 100,
  subMaxAbs: 1,
  subRsiMin: 0,
  subRsiMax: 100,
  rightAxisW: 66,
  bottomAxisH: 22,
  startFloat: 0,
  step: 6,
}
let rafId = 0

// Right-click context menu state
const ctxMenu = ref<{
  open: boolean
  x: number
  y: number
  price: number
  direction: 'above' | 'below'
  nearAlertId: number | null
  inApp: boolean
  email: boolean
}>({
  open: false,
  x: 0,
  y: 0,
  price: 0,
  direction: 'above',
  nearAlertId: null,
  inApp: true,
  email: true,
})

function closeCtxMenu() {
  ctxMenu.value.open = false
}

// Aggregate raw 15m tape into OHLCV candles
const allBars = computed<Bar[]>(() => {
  if (props.bars !== undefined) return props.bars
  const span = periods[period.value] * 60_000
  const rows: Bar[] = []
  for (const { price, qty, time } of props.tape) {
    const bucket = Math.floor(time / span) * span
    const last = rows[rows.length - 1]
    if (!last || last.time !== bucket) {
      const o = last?.c ?? price
      const seed = Math.abs(Math.sin(bucket * 0.00017) * 1000) % 1
      const wickUp = Math.round(price * (0.002 + seed * 0.004))
      const wickDn = Math.round(price * (0.002 + ((seed * 7) % 1) * 0.004))
      rows.push({
        time: bucket,
        o,
        h: Math.max(o, price) + wickUp,
        l: Math.max(1, Math.min(o, price) - wickDn),
        c: price,
        v: qty,
      })
    } else {
      last.h = Math.max(last.h, price)
      last.l = Math.min(last.l, price)
      last.c = price
      last.v += qty
    }
  }
  return rows
})

function calcSMA(values: number[], n: number): (number | null)[] {
  const out: (number | null)[] = []
  let acc = 0
  for (let i = 0; i < values.length; i++) {
    acc += values[i]
    if (i >= n) acc -= values[i - n]
    out.push(i >= n - 1 ? acc / n : null)
  }
  return out
}

function calcEMA(values: number[], n: number): number[] {
  const k = 2 / (n + 1)
  const out: number[] = []
  let prev = values[0] ?? 0
  for (let i = 0; i < values.length; i++) {
    prev = i === 0 ? values[i] : values[i] * k + prev * (1 - k)
    out.push(prev)
  }
  return out
}

function calcRSI(values: number[], n: number): (number | null)[] {
  const out: (number | null)[] = []
  let avgGain = 0
  let avgLoss = 0
  for (let i = 0; i < values.length; i++) {
    if (i === 0) {
      out.push(null)
      continue
    }
    const diff = values[i] - values[i - 1]
    const gain = diff > 0 ? diff : 0
    const loss = diff < 0 ? -diff : 0
    if (i <= n) {
      avgGain += gain / n
      avgLoss += loss / n
      out.push(i === n ? (avgLoss === 0 ? 100 : 100 - 100 / (1 + avgGain / avgLoss)) : null)
    } else {
      avgGain = (avgGain * (n - 1) + gain) / n
      avgLoss = (avgLoss * (n - 1) + loss) / n
      out.push(avgLoss === 0 ? 100 : 100 - 100 / (1 + avgGain / avgLoss))
    }
  }
  return out
}

// Compute indicators once on full history; render directly via continuous viewport mapping
const fullIndicators = computed(() => {
  const full = allBars.value
  const closes = full.map((b) => b.c)
  const ma5 = calcSMA(closes, 5)
  const ma10 = calcSMA(closes, 10)
  const ma20 = calcSMA(closes, 20)

  const bollUp: (number | null)[] = []
  const bollDn: (number | null)[] = []
  for (let i = 0; i < closes.length; i++) {
    const mid = ma20[i]
    if (mid === null) {
      bollUp.push(null)
      bollDn.push(null)
    } else {
      let variance = 0
      for (let j = i - 19; j <= i; j++) variance += (closes[j] - mid) ** 2
      const sd = Math.sqrt(variance / 20)
      bollUp.push(mid + sd * 2)
      bollDn.push(mid - sd * 2)
    }
  }

  const ema12 = calcEMA(closes, 12)
  const ema26 = calcEMA(closes, 26)
  const dif = closes.map((_, i) => ema12[i] - ema26[i])
  const dea = calcEMA(dif, 9)
  const hist = dif.map((d, i) => (d - dea[i]) * 2)
  const rsi6 = calcRSI(closes, 6)
  const rsi12 = calcRSI(closes, 12)
  const volMa5 = calcSMA(
    full.map((b) => b.v),
    5,
  )

  return { full, ma5, ma10, ma20, bollUp, bollDn, dif, dea, hist, rsi6, rsi12, volMa5 }
})

const latestPrice = computed(() => {
  const full = allBars.value
  return full[full.length - 1]?.c ?? 0
})

const activeFullIdx = computed(() => {
  const len = fullIndicators.value.full.length
  if (!len) return -1
  return hoverFullIndex.value >= 0 && hoverFullIndex.value < len ? hoverFullIndex.value : len - 1
})

const activeBar = computed(() => fullIndicators.value.full[activeFullIdx.value] ?? null)
const activePct = computed(() => {
  const bar = activeBar.value
  if (!bar || !bar.o) return 0
  return ((bar.c - bar.o) / bar.o) * 100
})

const upColor = computed(() => (props.cnColor ? '#ef4444' : '#10b981'))
const downColor = computed(() => (props.cnColor ? '#10b981' : '#ef4444'))

function scheduleDraw() {
  if (!rafId) rafId = requestAnimationFrame(draw)
}

function formatVol(v: number): string {
  if (v >= 1_000_000) return (v / 1_000_000).toFixed(1) + 'M'
  if (v >= 10_000) return (v / 1_000).toFixed(1) + 'K'
  return String(Math.round(v))
}

function draw() {
  rafId = 0
  const el = canvasRef.value
  const ctx = el?.getContext('2d')
  if (!el || !ctx || !el.clientWidth || !el.clientHeight) return

  const dpr = window.devicePixelRatio || 1
  const w = el.clientWidth
  const h = el.clientHeight
  if (el.width !== Math.round(w * dpr) || el.height !== Math.round(h * dpr)) {
    el.width = Math.round(w * dpr)
    el.height = Math.round(h * dpr)
  }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, w, h)

  const f = fullIndicators.value
  const full = f.full
  const total = full.length
  if (!total) return

  const cs = getComputedStyle(document.documentElement)
  const isLight = document.documentElement.dataset.theme === 'light'
  const gridColor = isLight ? 'rgba(17, 19, 24, 0.07)' : 'rgba(255, 255, 255, 0.06)'
  const axisLineColor = isLight ? 'rgba(17, 19, 24, 0.12)' : 'rgba(255, 255, 255, 0.1)'
  const axisText = cs.getPropertyValue('--muted').trim() || '#8e929f'
  const crossColor = isLight ? 'rgba(17, 19, 24, 0.35)' : 'rgba(255, 255, 255, 0.32)'
  const badgeBg = isLight ? '#18181b' : '#262936'
  const badgeText = '#f5f5f7'

  const rightAxisW = 66
  const bottomAxisH = 22
  const plotW = Math.max(80, w - rightAxisW)
  const mainTop = 10
  const subRatio = props.compact ? 0.24 : 0.25
  const gapH = 14
  const usableH = h - mainTop - bottomAxisH - gapH
  const mainH = Math.round(usableH * (1 - subRatio))
  const subTop = mainTop + mainH + gapH
  const subH = usableH - mainH

  // Continuous viewport mapping supporting future blank space on the right
  const visCount = Math.max(MIN_VISIBLE_BARS, visibleBars.value)
  const endFloat = total - viewOffset.value
  const startFloat = endFloat - visCount
  const step = plotW / visCount
  const candleW = Math.max(1.5, Math.min(24, step * 0.66))
  const xOfSlot = (slot: number) => (slot - startFloat + 0.5) * step

  const visStart = Math.max(0, Math.floor(startFloat))
  const visEnd = Math.min(total, Math.ceil(endFloat))
  const drawStart = Math.max(0, visStart - 1)
  const drawEnd = Math.min(total, visEnd + 1)

  // Dynamic auto-fit ceiling/floor following the highest & lowest visible candle (+ visible indicators)
  let rawMin = Infinity
  let rawMax = -Infinity
  for (let i = visStart; i < visEnd; i++) {
    const b = full[i]
    if (b.l < rawMin) rawMin = b.l
    if (b.h > rawMax) rawMax = b.h
    if (showMA.value) {
      if (f.ma5[i] !== null) {
        rawMin = Math.min(rawMin, f.ma5[i]!)
        rawMax = Math.max(rawMax, f.ma5[i]!)
      }
      if (f.ma10[i] !== null) {
        rawMin = Math.min(rawMin, f.ma10[i]!)
        rawMax = Math.max(rawMax, f.ma10[i]!)
      }
      if (f.ma20[i] !== null) {
        rawMin = Math.min(rawMin, f.ma20[i]!)
        rawMax = Math.max(rawMax, f.ma20[i]!)
      }
    }
    if (showBOLL.value) {
      if (f.bollDn[i] !== null) rawMin = Math.min(rawMin, f.bollDn[i]!)
      if (f.bollUp[i] !== null) rawMax = Math.max(rawMax, f.bollUp[i]!)
    }
  }
  if (!Number.isFinite(rawMin) || !Number.isFinite(rawMax)) {
    const fallbackBar = full[total - 1]
    rawMin = fallbackBar.l
    rawMax = fallbackBar.h
  }

  const rawSpan = Math.max(4, rawMax - rawMin)
  // Dynamic headroom above tallest visible bar & below lowest visible bar
  const autoMax = rawMax + rawSpan * 0.14
  const autoMin = Math.max(1, rawMin - rawSpan * 0.1)
  const autoMid = (autoMin + autoMax) / 2
  const autoHalf = Math.max(2, (autoMax - autoMin) / 2)

  const pMin = yAuto.value ? autoMin : Math.max(1, autoMid + yPanOffset.value - autoHalf * yScale.value)
  const pMax = yAuto.value ? autoMax : autoMid + yPanOffset.value + autoHalf * yScale.value

  const yPrice = (v: number) => mainTop + ((pMax - v) / (pMax - pMin || 1)) * mainH

  const drawLine = (x1: number, y1: number, x2: number, y2: number, color: string, width = 1) => {
    ctx.strokeStyle = color
    ctx.lineWidth = width
    ctx.beginPath()
    ctx.moveTo(x1, y1)
    ctx.lineTo(x2, y2)
    ctx.stroke()
  }

  // Axis separator lines (visual cue that right & bottom strips are interactive axes)
  drawLine(plotW + 0.5, 0, plotW + 0.5, h - bottomAxisH, axisLineColor)
  drawLine(0, h - bottomAxisH + 0.5, w, h - bottomAxisH + 0.5, axisLineColor)

  // Horizontal price grid + right Y-axis labels
  ctx.font = '11px ui-monospace, SFMono-Regular, Menlo, monospace'
  const gridRows = props.compact ? 3 : 4
  for (let i = 0; i <= gridRows; i++) {
    const val = pMax - ((pMax - pMin) * i) / gridRows
    const yy = Math.round(yPrice(val)) + 0.5
    drawLine(0, yy, plotW, yy, gridColor)
    ctx.fillStyle = axisText
    ctx.fillText(money(val), plotW + 6, yy + 3.5)
  }

  // Separator between main K-line and sub-pane (extends across right axis to delineate independent sub-Y drag zone)
  const splitY = Math.round(subTop - gapH / 2) + 0.5
  drawLine(0, splitY, w, splitY, axisLineColor)

  // Clip main K-line plot so manual Y-axis zoom never overflows into sub-pane
  ctx.save()
  ctx.beginPath()
  ctx.rect(0, mainTop - 2, plotW, mainH + 4)
  ctx.clip()

  // BOLL channel
  if (showBOLL.value) {
    ctx.beginPath()
    let started = false
    for (let i = drawStart; i < drawEnd; i++) {
      if (f.bollUp[i] !== null) {
        if (!started) {
          ctx.moveTo(xOfSlot(i), yPrice(f.bollUp[i]!))
          started = true
        } else {
          ctx.lineTo(xOfSlot(i), yPrice(f.bollUp[i]!))
        }
      }
    }
    for (let i = drawEnd - 1; i >= drawStart; i--) {
      if (f.bollDn[i] !== null) ctx.lineTo(xOfSlot(i), yPrice(f.bollDn[i]!))
    }
    ctx.closePath()
    ctx.fillStyle = isLight ? 'rgba(56, 189, 248, 0.08)' : 'rgba(56, 189, 248, 0.06)'
    ctx.fill()

    const drawPoly = (arr: (number | null)[], color: string, dashed = false) => {
      ctx.save()
      ctx.strokeStyle = color
      ctx.lineWidth = 1.15
      if (dashed) ctx.setLineDash([3, 3])
      ctx.beginPath()
      let on = false
      for (let i = drawStart; i < drawEnd; i++) {
        if (arr[i] === null) continue
        if (!on) {
          ctx.moveTo(xOfSlot(i), yPrice(arr[i]!))
          on = true
        } else {
          ctx.lineTo(xOfSlot(i), yPrice(arr[i]!))
        }
      }
      ctx.stroke()
      ctx.restore()
    }
    drawPoly(f.bollUp, '#38bdf8', true)
    drawPoly(f.ma20, '#f5c76b', false)
    drawPoly(f.bollDn, '#a78bfa', true)
  }

  // OHLC Candlesticks
  const up = upColor.value
  const dn = downColor.value
  for (let i = drawStart; i < drawEnd; i++) {
    const b = full[i]
    const col = b.c >= b.o ? up : dn
    const cx = xOfSlot(i)
    drawLine(cx, yPrice(b.h), cx, yPrice(b.l), col, 1.1)
    const top = Math.min(yPrice(b.o), yPrice(b.c))
    const bodyH = Math.max(1.5, Math.abs(yPrice(b.c) - yPrice(b.o)))
    ctx.fillStyle = col
    ctx.fillRect(cx - candleW / 2, top, candleW, bodyH)
  }

  // MA overlays
  if (showMA.value) {
    const drawMA = (arr: (number | null)[], color: string) => {
      ctx.strokeStyle = color
      ctx.lineWidth = 1.35
      ctx.beginPath()
      let on = false
      for (let i = drawStart; i < drawEnd; i++) {
        if (arr[i] === null) continue
        if (!on) {
          ctx.moveTo(xOfSlot(i), yPrice(arr[i]!))
          on = true
        } else {
          ctx.lineTo(xOfSlot(i), yPrice(arr[i]!))
        }
      }
      ctx.stroke()
    }
    drawMA(f.ma5, '#f5c76b')
    drawMA(f.ma10, '#38bdf8')
    drawMA(f.ma20, '#f472b6')
  }

  // User Limit Order Lines on Chart
  for (const ord of props.orders) {
    const oy = yPrice(ord.price)
    if (oy < mainTop || oy > mainTop + mainH) continue
    const col = ord.side === 'buy' ? up : dn
    ctx.save()
    ctx.setLineDash([5, 3])
    drawLine(0, oy, plotW, oy, col + 'bb', 1.1)
    ctx.restore()
    const tag = `${ord.side === 'buy' ? '限价买单' : '限价卖单'} ${money(ord.price)} ×${ord.qty}`
    const tw = ctx.measureText(tag).width + 12
    ctx.fillStyle = col + '26'
    ctx.fillRect(8, oy - 9, tw, 17)
    ctx.strokeStyle = col + '80'
    ctx.strokeRect(8, oy - 9, tw, 17)
    ctx.fillStyle = col
    ctx.fillText(tag, 14, oy + 3)
  }

  // Price Alert Lines on Chart
  for (const al of props.alerts) {
    const ay = yPrice(al.price)
    if (ay < mainTop || ay > mainTop + mainH) continue
    const col = '#f5c76b'
    ctx.save()
    ctx.setLineDash([4, 4])
    drawLine(0, ay, plotW, ay, col, 1.25)
    ctx.restore()
    const ch = [al.inApp && '站内', al.email && '邮箱'].filter(Boolean).join('+') || '站内'
    const tag = `🔔 预警 ${money(al.price)} · ${ch}`
    const tw = ctx.measureText(tag).width + 12
    ctx.fillStyle = isLight ? 'rgba(184, 122, 20, 0.14)' : 'rgba(245, 199, 107, 0.16)'
    ctx.fillRect(8, ay - 9, tw, 17)
    ctx.strokeStyle = 'rgba(245, 199, 107, 0.55)'
    ctx.strokeRect(8, ay - 9, tw, 17)
    ctx.fillStyle = isLight ? '#92600d' : '#f5c76b'
    ctx.fillText(tag, 14, ay + 3)
  }

  // Latest live price dashed line across full plot width (including future blank space)
  const lastBar = full[total - 1]
  const lastY = yPrice(lastBar.c)
  const lastCol = lastBar.c >= lastBar.o ? up : dn
  if (lastY >= mainTop && lastY <= mainTop + mainH) {
    ctx.save()
    ctx.setLineDash([3, 3])
    drawLine(0, lastY, plotW, lastY, lastCol + '99', 1)
    ctx.restore()
  }

  ctx.restore() // end main plot clip

  // Alert badges on right axis
  for (const al of props.alerts) {
    const ay = yPrice(al.price)
    if (ay < mainTop || ay > mainTop + mainH) continue
    ctx.fillStyle = '#d9a441'
    ctx.fillRect(plotW + 2, ay - 8.5, rightAxisW - 4, 17)
    ctx.fillStyle = '#141210'
    ctx.fillText(money(al.price), plotW + 6, ay + 3.5)
  }

  // Live price badge on right axis
  if (lastY >= mainTop && lastY <= mainTop + mainH) {
    ctx.fillStyle = lastCol
    ctx.fillRect(plotW + 2, lastY - 8.5, rightAxisW - 4, 17)
    ctx.fillStyle = '#ffffff'
    ctx.fillText(money(lastBar.c), plotW + 6, lastY + 3.5)
  }

  // ===== Sub-Indicator Pane: VOL / MACD / RSI (with independent vertical zoom & clipping) =====
  let subDisplayMaxV = 1
  let subMaxAbs = 1
  let subRsiMin = 0
  let subRsiMax = 100

  ctx.save()
  ctx.beginPath()
  ctx.rect(0, subTop, plotW, subH)
  ctx.clip()

  if (subMode.value === 'VOL') {
    let maxVisV = 1
    for (let i = visStart; i < visEnd; i++) {
      if (full[i].v > maxVisV) maxVisV = full[i].v
      if (f.volMa5[i] !== null && f.volMa5[i]! > maxVisV) maxVisV = f.volMa5[i]!
    }
    // Dynamic ceiling follows tallest visible volume bar (+14% headroom), scaled by subYScale when zoomed
    const autoMaxV = maxVisV * 1.14
    subDisplayMaxV = Math.max(1, subYAuto.value ? autoMaxV : autoMaxV * subYScale.value)

    // Subtle mid grid line in VOL pane
    const volMidY = Math.round(subTop + subH * 0.5) + 0.5
    drawLine(0, volMidY, plotW, volMidY, gridColor)

    for (let i = drawStart; i < drawEnd; i++) {
      const b = full[i]
      const col = b.c >= b.o ? up : dn
      const barH = (b.v / subDisplayMaxV) * (subH - 4)
      ctx.fillStyle = col + '75'
      ctx.fillRect(xOfSlot(i) - candleW / 2, subTop + subH - barH, candleW, barH)
    }
    ctx.strokeStyle = '#f5c76b'
    ctx.lineWidth = 1.1
    ctx.beginPath()
    let on = false
    for (let i = drawStart; i < drawEnd; i++) {
      if (f.volMa5[i] === null) continue
      const py = subTop + subH - (f.volMa5[i]! / subDisplayMaxV) * (subH - 4)
      if (!on) {
        ctx.moveTo(xOfSlot(i), py)
        on = true
      } else {
        ctx.lineTo(xOfSlot(i), py)
      }
    }
    ctx.stroke()
  } else if (subMode.value === 'MACD') {
    let rawMaxAbs = 0.01
    for (let i = visStart; i < visEnd; i++) {
      rawMaxAbs = Math.max(rawMaxAbs, Math.abs(f.dif[i]), Math.abs(f.dea[i]), Math.abs(f.hist[i]))
    }
    const autoAbs = rawMaxAbs * 1.15
    subMaxAbs = Math.max(0.01, subYAuto.value ? autoAbs : autoAbs * subYScale.value)
    const midY = subTop + subH / 2
    drawLine(0, midY, plotW, midY, gridColor)
    for (let i = drawStart; i < drawEnd; i++) {
      const val = f.hist[i]
      const bh = (val / subMaxAbs) * (subH * 0.44)
      ctx.fillStyle = (val >= 0 ? up : dn) + '88'
      if (bh >= 0) ctx.fillRect(xOfSlot(i) - candleW / 2, midY - bh, candleW, bh)
      else ctx.fillRect(xOfSlot(i) - candleW / 2, midY, candleW, -bh)
    }
    const drawM = (arr: number[], color: string) => {
      ctx.strokeStyle = color
      ctx.lineWidth = 1.2
      ctx.beginPath()
      for (let i = drawStart; i < drawEnd; i++) {
        const py = midY - (arr[i] / subMaxAbs) * (subH * 0.44)
        if (i === drawStart) ctx.moveTo(xOfSlot(i), py)
        else ctx.lineTo(xOfSlot(i), py)
      }
      ctx.stroke()
    }
    drawM(f.dif, '#f5c76b')
    drawM(f.dea, '#38bdf8')
  } else {
    const halfRsi = subYAuto.value ? 50 : 50 * subYScale.value
    subRsiMin = 50 - halfRsi
    subRsiMax = 50 + halfRsi
    const yRsi = (v: number) => subTop + ((subRsiMax - v) / (subRsiMax - subRsiMin || 1)) * subH
    ctx.save()
    ctx.setLineDash([3, 3])
    drawLine(0, yRsi(70), plotW, yRsi(70), gridColor)
    drawLine(0, yRsi(30), plotW, yRsi(30), gridColor)
    ctx.restore()
    const drawR = (arr: (number | null)[], color: string) => {
      ctx.strokeStyle = color
      ctx.lineWidth = 1.25
      ctx.beginPath()
      let on = false
      for (let i = drawStart; i < drawEnd; i++) {
        const v = arr[i]
        if (v === null) continue
        if (!on) {
          ctx.moveTo(xOfSlot(i), yRsi(v))
          on = true
        } else {
          ctx.lineTo(xOfSlot(i), yRsi(v))
        }
      }
      ctx.stroke()
    }
    drawR(f.rsi6, '#f5c76b')
    drawR(f.rsi12, '#38bdf8')
  }

  ctx.restore() // end sub-pane clip

  // Sub-pane right Y-axis labels
  ctx.fillStyle = axisText
  if (subMode.value === 'VOL') {
    ctx.fillText(formatVol(subDisplayMaxV), plotW + 6, subTop + 10)
    if (subH >= 64) {
      ctx.fillText(formatVol(subDisplayMaxV * 0.5), plotW + 6, subTop + subH * 0.5 + 3.5)
    }
    ctx.fillText('VOL', plotW + 6, subTop + subH - 2)
  } else if (subMode.value === 'MACD') {
    const midY = subTop + subH / 2
    ctx.fillText(subMaxAbs.toFixed(1), plotW + 6, subTop + 10)
    ctx.fillText('0', plotW + 6, midY + 3.5)
    ctx.fillText('MACD', plotW + 6, subTop + subH - 2)
  } else {
    const yRsi = (v: number) => subTop + ((subRsiMax - v) / (subRsiMax - subRsiMin || 1)) * subH
    const y70 = yRsi(70)
    const y30 = yRsi(30)
    if (y70 >= subTop + 6 && y70 <= subTop + subH - 4) ctx.fillText('70', plotW + 6, y70 + 3.5)
    if (y30 >= subTop + 6 && y30 <= subTop + subH - 4) ctx.fillText('30', plotW + 6, y30 + 3.5)
    ctx.fillText('RSI', plotW + 6, subTop + subH - 2)
  }

  lastLayout = {
    plotW,
    mainTop,
    mainH,
    subTop,
    subH,
    pMin,
    pMax,
    subDisplayMaxV,
    subMaxAbs,
    subRsiMin,
    subRsiMax,
    rightAxisW,
    bottomAxisH,
    startFloat,
    step,
  }

  // Bottom X-axis time labels (including future blank slots)
  const spanMs = periods[period.value] * 60_000
  const labelEvery = Math.max(2, Math.round(visCount / (w < 480 ? 4 : 6)))
  const firstTick = Math.ceil(startFloat / labelEvery) * labelEvery
  ctx.fillStyle = axisText
  for (let slot = firstTick; slot <= Math.floor(endFloat); slot += labelEvery) {
    const cx = xOfSlot(slot)
    if (cx < 14 || cx > plotW - 14) continue
    let t: number
    if (slot >= 0 && slot < total) {
      t = full[slot].time
    } else if (slot >= total) {
      t = lastBar.time + (slot - (total - 1)) * spanMs
    } else {
      t = full[0].time + slot * spanMs
    }
    const ts = stamp(t)
    const text = period.value === '1D' ? ts.slice(0, 5) : ts.slice(6, 11)
    ctx.fillText(text, Math.max(2, cx - 16), h - 6)
  }

  // Crosshair on hover (when not axis-dragging; works seamlessly over future blank space too)
  if (
    pointer &&
    dragMode === 'none' &&
    pointer.x >= 0 &&
    pointer.x <= plotW &&
    pointer.y <= h - bottomAxisH
  ) {
    const slotIdx = Math.floor(startFloat + pointer.x / step)
    hoverFullIndex.value = slotIdx >= 0 && slotIdx < total ? slotIdx : -1
    const cx = xOfSlot(slotIdx)
    const cy = Math.min(subTop + subH, Math.max(mainTop, pointer.y))

    ctx.save()
    ctx.setLineDash([4, 4])
    if (cx >= 0 && cx <= plotW) {
      drawLine(cx, mainTop, cx, subTop + subH, crossColor, 1)
    }
    drawLine(0, cy, plotW, cy, crossColor, 1)
    ctx.restore()

    if (cy >= mainTop && cy <= mainTop + mainH) {
      const hoverPrice = pMax - ((cy - mainTop) / mainH) * (pMax - pMin)
      ctx.fillStyle = badgeBg
      ctx.fillRect(plotW + 2, cy - 8.5, rightAxisW - 4, 17)
      ctx.fillStyle = badgeText
      ctx.fillText(money(hoverPrice), plotW + 6, cy + 3.5)
    } else if (cy >= subTop && cy <= subTop + subH) {
      let subLabel = ''
      if (subMode.value === 'VOL') {
        const hoverV = Math.max(0, ((subTop + subH - cy) / Math.max(1, subH - 4)) * subDisplayMaxV)
        subLabel = formatVol(hoverV)
      } else if (subMode.value === 'MACD') {
        const midY = subTop + subH / 2
        const hoverM = ((midY - cy) / (subH * 0.44)) * subMaxAbs
        subLabel = hoverM.toFixed(1)
      } else {
        const hoverR = subRsiMax - ((cy - subTop) / subH) * (subRsiMax - subRsiMin)
        subLabel = hoverR.toFixed(1)
      }
      ctx.fillStyle = badgeBg
      ctx.fillRect(plotW + 2, cy - 8.5, rightAxisW - 4, 17)
      ctx.fillStyle = badgeText
      ctx.fillText(subLabel, plotW + 6, cy + 3.5)
    }

    let hoverTs: number
    if (slotIdx >= 0 && slotIdx < total) {
      hoverTs = full[slotIdx].time
    } else if (slotIdx >= total) {
      hoverTs = lastBar.time + (slotIdx - (total - 1)) * spanMs
    } else {
      hoverTs = full[0].time + slotIdx * spanMs
    }
    const hoverTime = stamp(hoverTs).slice(0, 11)
    const tw = 74
    const tx = Math.min(plotW - tw, Math.max(0, cx - tw / 2))
    ctx.fillStyle = badgeBg
    ctx.fillRect(tx, h - 19, tw, 17)
    ctx.fillStyle = badgeText
    ctx.fillText(hoverTime, tx + 5, h - 7)
  } else if (dragMode === 'none') {
    hoverFullIndex.value = -1
  }
}

function hitZone(x: number, y: number): HitZone {
  const el = canvasRef.value
  const h = el?.clientHeight ?? 400
  if (y > h - lastLayout.bottomAxisH) return 'xaxis'
  if (x > lastLayout.plotW) {
    const splitY = lastLayout.subTop - 7
    return y >= splitY ? 'sub-yaxis' : 'main-yaxis'
  }
  return 'main'
}

function priceAtY(y: number): number {
  const { mainTop, mainH, pMin, pMax } = lastLayout
  const clampedY = Math.min(mainTop + mainH, Math.max(mainTop, y))
  return Math.max(1, Math.round(pMax - ((clampedY - mainTop) / mainH) * (pMax - pMin)))
}

function cursorForZone(zone: HitZone): 'crosshair' | 'ns-resize' | 'ew-resize' {
  if (zone === 'main-yaxis' || zone === 'sub-yaxis') return 'ns-resize'
  if (zone === 'xaxis') return 'ew-resize'
  return 'crosshair'
}

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0) return
  closeCtxMenu()
  const zone = hitZone(e.offsetX, e.offsetY)
  if (zone === 'main-yaxis') {
    dragMode = 'yscale'
    cursorStyle.value = 'ns-resize'
    yAuto.value = false
  } else if (zone === 'sub-yaxis') {
    dragMode = 'subyscale'
    cursorStyle.value = 'ns-resize'
    subYAuto.value = false
  } else if (zone === 'xaxis') {
    dragMode = 'xscale'
    cursorStyle.value = 'ew-resize'
  } else {
    dragMode = 'pan'
    cursorStyle.value = 'grabbing'
  }
  dragStart = {
    x: e.offsetX,
    y: e.offsetY,
    offset: viewOffset.value,
    vis: visibleBars.value,
    yScale: yScale.value,
    yPan: yPanOffset.value,
    subYScale: subYScale.value,
  }
  ;(e.currentTarget as HTMLElement)?.setPointerCapture?.(e.pointerId)
}

function onPointerMove(e: PointerEvent) {
  pointer = { x: e.offsetX, y: e.offsetY }

  if (dragMode === 'pan') {
    const dx = e.offsetX - dragStart.x
    const barsPerPx = visibleBars.value / Math.max(80, lastLayout.plotW)
    viewOffset.value = clampOffset(dragStart.offset + dx * barsPerPx)

    if (!yAuto.value) {
      const dy = e.offsetY - dragStart.y
      const pricePerPx = (lastLayout.pMax - lastLayout.pMin) / Math.max(40, lastLayout.mainH)
      yPanOffset.value = dragStart.yPan + dy * pricePerPx
    }
    scheduleDraw()
    return
  }

  if (dragMode === 'yscale') {
    const dy = e.offsetY - dragStart.y
    const factor = Math.exp(dy * 0.0085)
    yScale.value = Math.max(MIN_Y_SCALE, Math.min(MAX_Y_SCALE, dragStart.yScale * factor))
    scheduleDraw()
    return
  }

  if (dragMode === 'subyscale') {
    const dy = e.offsetY - dragStart.y
    const factor = Math.exp(dy * 0.01)
    subYScale.value = Math.max(
      MIN_SUB_Y_SCALE,
      Math.min(MAX_SUB_Y_SCALE, dragStart.subYScale * factor),
    )
    scheduleDraw()
    return
  }

  if (dragMode === 'xscale') {
    const dx = e.offsetX - dragStart.x
    const factor = Math.exp(-dx * 0.0065)
    const nextVis = clampVisible(dragStart.vis * factor)
    visibleBars.value = nextVis
    viewOffset.value = clampOffset(viewOffset.value, nextVis)
    scheduleDraw()
    return
  }

  cursorStyle.value = cursorForZone(hitZone(e.offsetX, e.offsetY))
  scheduleDraw()
}

function onPointerUp(e: PointerEvent) {
  if (dragMode !== 'none') {
    dragMode = 'none'
    ;(e.currentTarget as HTMLElement)?.releasePointerCapture?.(e.pointerId)
    cursorStyle.value = cursorForZone(hitZone(e.offsetX, e.offsetY))
    scheduleDraw()
  }
}

function onPointerLeave() {
  if (dragMode !== 'none') return
  pointer = null
  hoverFullIndex.value = -1
  cursorStyle.value = 'crosshair'
  scheduleDraw()
}

function onWheel(e: WheelEvent) {
  closeCtxMenu()
  const zone = hitZone(e.offsetX, e.offsetY)
  if (zone === 'main-yaxis') {
    yAuto.value = false
    const factor = e.deltaY > 0 ? 1.14 : 0.88
    yScale.value = Math.max(MIN_Y_SCALE, Math.min(MAX_Y_SCALE, yScale.value * factor))
    scheduleDraw()
    return
  }
  if (zone === 'sub-yaxis') {
    subYAuto.value = false
    const factor = e.deltaY > 0 ? 1.15 : 0.87
    subYScale.value = Math.max(
      MIN_SUB_Y_SCALE,
      Math.min(MAX_SUB_Y_SCALE, subYScale.value * factor),
    )
    scheduleDraw()
    return
  }
  const anchor = Math.max(0, Math.min(1, e.offsetX / Math.max(80, lastLayout.plotW)))
  const factor = e.deltaY > 0 ? 1.16 : 0.86
  zoomBy(factor, anchor)
}

function onDblClick(e: MouseEvent) {
  const zone = hitZone(e.offsetX, e.offsetY)
  if (zone === 'main-yaxis') {
    resetMainYAxis()
  } else if (zone === 'sub-yaxis') {
    resetSubYAxis()
  } else {
    resetView()
  }
}

function onContextMenu(e: MouseEvent) {
  const box = containerRef.value?.getBoundingClientRect()
  if (!box) return
  const zone = hitZone(e.offsetX, e.offsetY)
  if (zone !== 'main') return

  const price = priceAtY(e.offsetY)
  const direction: 'above' | 'below' = price >= latestPrice.value ? 'above' : 'below'

  // Check if right-clicked near an existing price alert line
  const { mainTop, mainH, pMin, pMax } = lastLayout
  const yOf = (v: number) => mainTop + ((pMax - v) / (pMax - pMin || 1)) * mainH
  const near = props.alerts.find((a) => Math.abs(yOf(a.price) - e.offsetY) <= 12)

  const menuW = 228
  const menuH = 220
  const x = Math.min(Math.max(8, e.offsetX + 6), Math.max(8, box.width - menuW - 8))
  const y = Math.min(Math.max(8, e.offsetY + 6), Math.max(8, box.height - menuH - 8))

  ctxMenu.value = {
    open: true,
    x,
    y,
    price,
    direction,
    nearAlertId: near?.id ?? null,
    inApp: true,
    email: true,
  }
}

function triggerQuickOrder(side: 'buy' | 'sell') {
  emit('quick-order', { side, price: ctxMenu.value.price })
  closeCtxMenu()
}

function confirmAlertFromMenu() {
  emit('add-alert', {
    price: ctxMenu.value.price,
    direction: ctxMenu.value.direction,
    inApp: ctxMenu.value.inApp,
    email: ctxMenu.value.email,
  })
  closeCtxMenu()
}

function removeNearAlert() {
  if (ctxMenu.value.nearAlertId !== null) {
    emit('remove-alert', ctxMenu.value.nearAlertId)
  }
  closeCtxMenu()
}

function onDocClick(e: MouseEvent) {
  if (!ctxMenu.value.open) return
  const target = e.target as HTMLElement | null
  if (!target?.closest('.kline-ctx-menu')) {
    closeCtxMenu()
  }
}

let resizeObserver: ResizeObserver | null = null
let themeObserver: MutationObserver | null = null

watch(
  [
    fullIndicators,
    showMA,
    showBOLL,
    subMode,
    () => props.cnColor,
    () => props.compact,
    () => props.alerts,
    () => props.orders,
  ],
  scheduleDraw,
  { deep: true },
)

onMounted(() => {
  if (canvasRef.value) {
    resizeObserver = new ResizeObserver(scheduleDraw)
    resizeObserver.observe(canvasRef.value)
  }
  themeObserver = new MutationObserver(scheduleDraw)
  themeObserver.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['data-theme'],
  })
  document.addEventListener('click', onDocClick)
  scheduleDraw()
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  themeObserver?.disconnect()
  document.removeEventListener('click', onDocClick)
  if (rafId) cancelAnimationFrame(rafId)
})
</script>

<template>
  <div class="candle-wrap" :class="{ compact }">
    <!-- Toolbar: Timeframe + Overlay Indicators + Sub-pane + Zoom/Reset Controls -->
    <div class="candle-toolbar">
      <div class="tb-group" role="group" aria-label="K线周期">
        <button
          v-for="(_, key) in periods"
          :key="key"
          type="button"
          class="tb-pill"
          :class="{ active: period === key }"
          @click="period = key"
        >
          {{ key }}
        </button>
      </div>

      <div class="tb-sep" aria-hidden="true" />

      <div class="tb-group" role="group" aria-label="主图指标">
        <button
          type="button"
          class="tb-pill"
          :class="{ active: showMA }"
          @click="showMA = !showMA"
        >
          MA
        </button>
        <button
          type="button"
          class="tb-pill"
          :class="{ active: showBOLL }"
          @click="showBOLL = !showBOLL"
        >
          BOLL
        </button>
      </div>

      <div class="tb-sep" aria-hidden="true" />

      <div class="tb-group" role="group" aria-label="副图指标">
        <button
          v-for="mode in (['VOL', 'MACD', 'RSI'] as const)"
          :key="mode"
          type="button"
          class="tb-pill"
          :class="{ active: subMode === mode }"
          @click="subMode = mode"
        >
          {{ mode }}
        </button>
      </div>

      <div class="tb-right">
        <div class="tb-group" role="group" aria-label="视图缩放">
          <button type="button" class="tb-pill" title="缩小 K 线" @click="zoomBy(1.25)">−</button>
          <button type="button" class="tb-pill" title="放大 K 线" @click="zoomBy(0.8)">+</button>
          <button
            type="button"
            class="tb-pill"
            :class="{ active: !yAuto || !subYAuto }"
            title="恢复主副图纵轴自动适配最高/最低柱"
            @click="resetAllYAxes"
          >
            {{ yAuto && subYAuto ? '纵轴自动' : '恢复纵轴' }}
          </button>
          <button
            v-if="isCustomView"
            type="button"
            class="tb-pill active"
            title="重置横纵轴视图"
            @click="resetView"
          >
            重置
          </button>
        </div>
      </div>
    </div>

    <!-- Live OHLCV + MA Readout Strip -->
    <div v-if="activeBar" class="hud-strip">
      <span class="hud-time">{{ stamp(activeBar.time).slice(0, 14) }}</span>
      <span>开 <b>{{ money(activeBar.o) }}</b></span>
      <span>高 <b>{{ money(activeBar.h) }}</b></span>
      <span>低 <b>{{ money(activeBar.l) }}</b></span>
      <span>
        收
        <b :style="{ color: activeBar.c >= activeBar.o ? upColor : downColor }">
          {{ money(activeBar.c) }}
          ({{ activePct >= 0 ? '+' : '' }}{{ activePct.toFixed(2) }}%)
        </b>
      </span>
      <span>量 <b>{{ activeBar.v }}</b></span>

      <template v-if="showMA && activeFullIdx >= 0">
        <span v-if="fullIndicators.ma5[activeFullIdx] !== null" class="ma-tag ma5">
          MA5 {{ money(fullIndicators.ma5[activeFullIdx]!) }}
        </span>
        <span v-if="fullIndicators.ma10[activeFullIdx] !== null" class="ma-tag ma10">
          MA10 {{ money(fullIndicators.ma10[activeFullIdx]!) }}
        </span>
        <span v-if="!compact && fullIndicators.ma20[activeFullIdx] !== null" class="ma-tag ma20">
          MA20 {{ money(fullIndicators.ma20[activeFullIdx]!) }}
        </span>
      </template>

      <template
        v-if="subMode === 'RSI' && activeFullIdx >= 0 && fullIndicators.rsi6[activeFullIdx] !== null"
      >
        <span class="ma-tag ma5">RSI6 {{ fullIndicators.rsi6[activeFullIdx]!.toFixed(1) }}</span>
        <span v-if="fullIndicators.rsi12[activeFullIdx] !== null" class="ma-tag ma10">
          RSI12 {{ fullIndicators.rsi12[activeFullIdx]!.toFixed(1) }}
        </span>
      </template>
    </div>

    <!-- Interactive Candlestick Canvas + Right-Click Context Menu -->
    <div ref="containerRef" class="canvas-box">
      <canvas
        ref="canvasRef"
        class="candle-canvas"
        :class="compact ? 'h-60' : 'h-[430px]'"
        :style="{ cursor: cursorStyle }"
        aria-label="K线蜡烛图，支持拖拽平移、滚轮缩放、拖拽主副图纵轴与横轴、右侧空白延伸、右键下单与价格预警"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerUp"
        @pointerleave="onPointerLeave"
        @wheel.prevent="onWheel"
        @dblclick="onDblClick"
        @contextmenu.prevent="onContextMenu"
      />

      <!-- Subtle Interaction Hint -->
      <div v-if="!compact" class="canvas-hint">
        拖拽平移（可向左延展空白区）· 滚轮/主副图纵轴独立缩放 · 双击重置 · 右键下单或设预警
      </div>

      <!-- Right-Click Terminal Context Menu -->
      <div
        v-if="ctxMenu.open"
        class="kline-ctx-menu"
        :style="{ left: ctxMenu.x + 'px', top: ctxMenu.y + 'px' }"
        @click.stop
      >
        <div class="ctx-head">
          <span>目标价位</span>
          <strong class="font-mono">{{ money(ctxMenu.price) }}</strong>
        </div>

        <button type="button" class="ctx-item buy" @click="triggerQuickOrder('buy')">
          <span>限价买入 @ {{ money(ctxMenu.price) }}</span>
          <small>买单</small>
        </button>

        <button type="button" class="ctx-item sell" @click="triggerQuickOrder('sell')">
          <span>限价卖出 @ {{ money(ctxMenu.price) }}</span>
          <small>卖单</small>
        </button>

        <div class="ctx-divider" />

        <div class="ctx-alert-box">
          <div class="ctx-alert-title">
            <span>🔔 价格预警标记</span>
            <small>{{ ctxMenu.direction === 'above' ? '涨破触发' : '跌破触发' }}</small>
          </div>
          <div class="ctx-channels">
            <label class="ctx-chk">
              <input v-model="ctxMenu.inApp" type="checkbox" />
              <span>平台内通知</span>
            </label>
            <label class="ctx-chk">
              <input v-model="ctxMenu.email" type="checkbox" />
              <span>邮箱通知</span>
            </label>
          </div>
          <button
            type="button"
            class="ctx-alert-btn"
            :disabled="!ctxMenu.inApp && !ctxMenu.email"
            @click="confirmAlertFromMenu"
          >
            在 {{ money(ctxMenu.price) }} 添加预警线
          </button>
        </div>

        <button
          v-if="ctxMenu.nearAlertId !== null"
          type="button"
          class="ctx-item danger"
          @click="removeNearAlert"
        >
          <span>移除附近价格预警</span>
        </button>

        <div class="ctx-divider" />

        <button type="button" class="ctx-item" @click="resetView(); closeCtxMenu()">
          <span>重置横纵轴视图</span>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.candle-wrap {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.candle-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.tb-right {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 6px;
}

.tb-group {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px;
  border-radius: 9px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.tb-sep {
  width: 1px;
  height: 16px;
  background: var(--line);
  margin: 0 2px;
}

.tb-pill {
  padding: 3px 9px;
  border-radius: 7px;
  font-size: 11.5px;
  font-weight: 500;
  color: var(--muted);
  background: transparent;
  transition: color 0.16s ease, background 0.16s ease;
}

.tb-pill:hover {
  color: var(--text);
}

.tb-pill.active {
  color: var(--accent);
  background: var(--tint);
  font-weight: 600;
}

.hud-strip {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.hud-strip b {
  color: var(--text);
  font-weight: 600;
}

.hud-time {
  color: var(--text);
  opacity: 0.78;
}

.ma-tag {
  font-weight: 500;
}

.ma-tag.ma5 {
  color: #f5c76b;
}

.ma-tag.ma10 {
  color: #38bdf8;
}

.ma-tag.ma20 {
  color: #f472b6;
}

.canvas-box {
  position: relative;
  border-radius: 12px;
  background: color-mix(in srgb, var(--surface-2) 60%, transparent);
  border: 1px solid var(--line);
  overflow: hidden;
  user-select: none;
}

.candle-canvas {
  display: block;
  width: 100%;
  touch-action: none;
}

.canvas-hint {
  position: absolute;
  left: 10px;
  bottom: 26px;
  font-size: 10.5px;
  color: var(--muted);
  opacity: 0.68;
  pointer-events: none;
}

/* Right-Click Context Menu */
.kline-ctx-menu {
  position: absolute;
  z-index: 30;
  width: 228px;
  padding: 6px;
  border-radius: 12px;
  background: var(--surface-solid, #141722);
  border: 1px solid var(--line-strong);
  box-shadow: 0 16px 40px rgba(0, 0, 0, 0.45);
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.ctx-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 8px 6px;
  font-size: 11px;
  color: var(--muted);
  border-bottom: 1px solid var(--line);
  margin-bottom: 2px;
}

.ctx-head strong {
  font-size: 12.5px;
  color: var(--accent);
}

.ctx-item {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 7px 8px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 500;
  color: var(--text);
  background: transparent;
  text-align: left;
  transition: background 0.14s ease;
}

.ctx-item:hover {
  background: var(--surface-2);
}

.ctx-item.buy small {
  color: #10b981;
  font-weight: 600;
}

.ctx-item.sell small {
  color: #ef4444;
  font-weight: 600;
}

.ctx-item.danger {
  color: #ef4444;
}

.ctx-divider {
  height: 1px;
  background: var(--line);
  margin: 3px 0;
}

.ctx-alert-box {
  padding: 6px 8px;
  border-radius: 8px;
  background: var(--surface-2);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.ctx-alert-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--text);
}

.ctx-alert-title small {
  font-size: 10.5px;
  font-weight: 500;
  color: var(--accent);
}

.ctx-channels {
  display: flex;
  align-items: center;
  gap: 10px;
}

.ctx-chk {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--muted);
  cursor: pointer;
}

.ctx-chk input {
  width: 13px;
  height: 13px;
  accent-color: var(--accent);
}

.ctx-alert-btn {
  width: 100%;
  padding: 5px 8px;
  border-radius: 7px;
  font-size: 11.5px;
  font-weight: 600;
  color: #141210;
  background: linear-gradient(135deg, #f7d27d, #d9a441);
  transition: filter 0.15s ease;
}

.ctx-alert-btn:hover:not(:disabled) {
  filter: brightness(1.06);
}

.ctx-alert-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
</style>
