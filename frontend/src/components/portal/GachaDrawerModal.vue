<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import * as api from '@/api/portalEcosystem'
import { buildMarketHoloCard } from '@/composables/usePortalMarket'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import {
  MATERIAL_PACKS,
  classifyCardId,
  deriveCardPattern,
  type MaterialPack,
} from '@/components/rewards/cardPatterns'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'drawn', result: api.GachaDrawResult): void
  (e: 'go-sell', skuCode: string): void
}>()

const isMockMode = import.meta.env.VITE_MOCK_API === '1'

/**
 * Immersive full-screen unboxing state machine (decoupled from probability algorithm):
 * idle -> requesting -> tearing -> rising -> settled
 * plus batch (for 5-pack interactive card flip table in Mock mode)
 */
type StagePhase = 'idle' | 'requesting' | 'tearing' | 'rising' | 'settled' | 'batch'

interface BatchCardItem {
  result: api.GachaDrawResult
  flipped: boolean
}

const DEFAULT_MOCK_POOL: api.GachaPoolInfo = {
  cost_cents: 25,
  entries: [
    {
      tier: 'common',
      tier_label: '普通',
      weight: 55,
      probability_pct: 55,
      sku_code: 'GPT-6-LUNA-100K',
      title: 'GPT-6 Luna 轻量卡 100K',
      display_label: 'gpt-6-luna',
      total_units: 1_000_000,
    },
    {
      tier: 'rare',
      tier_label: '稀有',
      weight: 28,
      probability_pct: 28,
      sku_code: 'GPT-6-LUNA-200K',
      title: 'GPT-6 Luna 畅用卡 200K',
      display_label: 'gpt-6-luna',
      total_units: 2_000_000,
    },
    {
      tier: 'epic',
      tier_label: '史诗',
      weight: 12,
      probability_pct: 12,
      sku_code: 'GPT-6-LUNA-500K',
      title: 'GPT-6 Luna 进阶卡 500K',
      display_label: 'gpt-6-luna',
      total_units: 5_000_000,
    },
    {
      tier: 'legendary',
      tier_label: '传说',
      weight: 5,
      probability_pct: 5,
      sku_code: 'GPT-6-LUNA-1M',
      title: 'GPT-6 Luna 典藏卡 1M',
      display_label: 'gpt-6-luna',
      total_units: 10_000_000,
    },
  ],
  themes: MATERIAL_PACKS.map((p) => p.theme),
}

interface TierVisual {
  color: string
  glow: string
  soft: string
  particle: string
  secondaryParticle: string
  name: string
  stars: number
}

const TIER_STYLE: Record<string, TierVisual> = {
  common: {
    color: '#cbd5e1',
    glow: 'rgba(203, 213, 225, 0.36)',
    soft: 'rgba(148, 163, 184, 0.24)',
    particle: '226, 232, 240',
    secondaryParticle: '148, 163, 184',
    name: '普通',
    stars: 1,
  },
  rare: {
    color: '#60a5fa',
    glow: 'rgba(59, 130, 246, 0.45)',
    soft: 'rgba(96, 165, 250, 0.3)',
    particle: '147, 197, 253',
    secondaryParticle: '56, 189, 248',
    name: '稀有',
    stars: 2,
  },
  epic: {
    color: '#c084fc',
    glow: 'rgba(168, 85, 247, 0.52)',
    soft: 'rgba(192, 132, 252, 0.34)',
    particle: '216, 180, 254',
    secondaryParticle: '244, 114, 182',
    name: '史诗',
    stars: 3,
  },
  legendary: {
    color: '#fbbf24',
    glow: 'rgba(245, 158, 11, 0.62)',
    soft: 'rgba(245, 158, 11, 0.4)',
    particle: '253, 224, 71',
    secondaryParticle: '251, 146, 60',
    name: '传说典藏',
    stars: 4,
  },
}

const phase = ref<StagePhase>('idle')
const pool = ref<api.GachaPoolInfo>(DEFAULT_MOCK_POOL)
const mockBalance = ref(100.0)
const soundEnabled = ref(true)
const showOddsDrawer = ref(false)
const errorMsg = ref('')

const result = ref<api.GachaDrawResult | null>(null)
const batchCards = ref<BatchCardItem[]>([])
const sessionHistory = ref<api.GachaDrawResult[]>([])
const shockwaveKey = ref(0)

// Interactive 3D pack tilt & drag-to-tear state
const packTiltX = ref(0)
const packTiltY = ref(0)
const packShineX = ref(50)
const packShineY = ref(30)
const tearProgress = ref(0) // 0..1
const isDraggingTear = ref(false)
const tearTrackRef = ref<HTMLElement | null>(null)

// Ambient studio canvas
const canvasRef = ref<HTMLCanvasElement | null>(null)
let canvasRaf: number | null = null
let audioCtx: AudioContext | null = null
let timers: number[] = []
let mockCardSeq = 9200
let lastSparkTime = 0

const prefersReducedMotion = computed(() => {
  if (typeof window === 'undefined' || !window.matchMedia) return false
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
})

const isBusy = computed(
  () => phase.value === 'requesting' || phase.value === 'tearing' || phase.value === 'rising',
)

const activeTier = computed<TierVisual>(() => {
  if (phase.value === 'idle' || phase.value === 'requesting') {
    return TIER_STYLE.legendary
  }
  return TIER_STYLE[result.value?.tier || 'legendary'] || TIER_STYLE.common
})

const resultCard = computed(() => {
  if (!result.value) return null
  return toHoloCard(result.value)
})

const resultPattern = computed(() => {
  if (!result.value) return null
  return deriveCardPattern({
    cardCode: result.value.card_code,
    id: result.value.card_id,
    skuCode: result.value.sku_code,
    theme: result.value.theme,
  })
})

const resultIdMeta = computed(() => classifyCardId(result.value?.card_code || ''))

const allBatchFlipped = computed(
  () => batchCards.value.length > 0 && batchCards.value.every((c) => c.flipped),
)

function toHoloCard(item: api.GachaDrawResult) {
  return buildMarketHoloCard({
    id: item.card_id,
    skuIndex: 0,
    code: item.sku_code,
    cardCode: item.card_code,
    title: item.title,
    displayLabel: item.display_label,
    theme: item.theme,
    totalUnits: item.total_units,
    maxCoveredCost: item.max_covered_cost,
    usedCoveredCost: item.used_covered_cost,
    usedUnits: 0,
    createdAt: item.created_at,
  })
}

function getMaterialByTheme(theme: string): MaterialPack {
  return MATERIAL_PACKS.find((p) => p.theme === theme) ?? MATERIAL_PACKS[0]
}

function formatTokens(units: number): string {
  const tokens = Math.round(units / 10)
  if (tokens >= 1_000_000) {
    return `${(tokens / 1_000_000).toFixed(tokens % 1_000_000 === 0 ? 0 : 1)}M`
  }
  return `${Math.round(tokens / 1000)}K`
}

function clearTimers() {
  for (const id of timers) window.clearTimeout(id)
  timers = []
}

function schedule(fn: () => void, ms: number) {
  timers.push(window.setTimeout(fn, ms))
}

// ==================== Web Audio Tactile Foil Sound ====================

function ensureAudio(): AudioContext | null {
  if (!soundEnabled.value || typeof window === 'undefined') return null
  if (!audioCtx) {
    const Ctx =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext
    if (Ctx) audioCtx = new Ctx()
  }
  if (audioCtx && audioCtx.state === 'suspended') {
    void audioCtx.resume().catch(() => {})
  }
  return audioCtx
}

function playFoilRip() {
  const ctx = ensureAudio()
  if (!ctx) return
  const dur = 0.28
  const bufSize = Math.floor(ctx.sampleRate * dur)
  const buffer = ctx.createBuffer(1, bufSize, ctx.sampleRate)
  const data = buffer.getChannelData(0)
  for (let i = 0; i < bufSize; i++) {
    const env = Math.sin((i / bufSize) * Math.PI)
    data[i] = (Math.random() * 2 - 1) * env * 0.24
  }
  const src = ctx.createBufferSource()
  src.buffer = buffer
  const filter = ctx.createBiquadFilter()
  filter.type = 'bandpass'
  filter.frequency.setValueAtTime(2200, ctx.currentTime)
  filter.frequency.exponentialRampToValueAtTime(5600, ctx.currentTime + dur)
  filter.Q.value = 1.3
  const gain = ctx.createGain()
  gain.gain.setValueAtTime(0.3, ctx.currentTime)
  gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + dur)
  src.connect(filter)
  filter.connect(gain)
  gain.connect(ctx.destination)
  src.start()
}

function playCardRevealChime(tier: string) {
  const ctx = ensureAudio()
  if (!ctx) return
  const now = ctx.currentTime
  const notesMap: Record<string, number[]> = {
    common: [392.0, 523.25],
    rare: [440.0, 554.37, 659.25],
    epic: [523.25, 659.25, 783.99, 987.77],
    legendary: [523.25, 659.25, 783.99, 1046.5, 1318.51, 1567.98],
  }
  const notes = notesMap[tier] || notesMap.common
  notes.forEach((freq, i) => {
    const osc = ctx.createOscillator()
    const gain = ctx.createGain()
    osc.type = tier === 'legendary' || tier === 'epic' ? 'triangle' : 'sine'
    const start = now + i * 0.06
    osc.frequency.setValueAtTime(freq, start)
    gain.gain.setValueAtTime(0.001, start)
    gain.gain.linearRampToValueAtTime(tier === 'legendary' ? 0.075 : 0.06, start + 0.028)
    gain.gain.exponentialRampToValueAtTime(0.0008, start + 0.85)
    osc.connect(gain)
    gain.connect(ctx.destination)
    osc.start(start)
    osc.stop(start + 0.9)
  })
}

// ==================== Multi-Layer Studio Particle Engine ====================

interface StudioParticle {
  kind: 'mote' | 'spark' | 'shard'
  x: number
  y: number
  vx: number
  vy: number
  size: number
  alpha: number
  rgb: string
  angle: number
  spin: number
  phase: number
  decay: number
}

let particles: StudioParticle[] = []

function spawnTearSparks(clientX: number, clientY: number) {
  const canvas = canvasRef.value
  if (!canvas || prefersReducedMotion.value) return
  const now = performance.now()
  if (now - lastSparkTime < 28) return
  lastSparkTime = now
  const rgb = activeTier.value.particle
  for (let i = 0; i < 4; i++) {
    const angle = -Math.PI * 0.75 + Math.random() * Math.PI * 1.1
    const speed = 1.4 + Math.random() * 2.8
    particles.push({
      kind: 'spark',
      x: clientX,
      y: clientY,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed - 0.8,
      size: 1.4 + Math.random() * 1.8,
      alpha: 0.95,
      rgb,
      angle: 0,
      spin: 0,
      phase: 0,
      decay: 0.032,
    })
  }
}

function spawnRevealBurst(tier: string) {
  const canvas = canvasRef.value
  if (!canvas || prefersReducedMotion.value) return
  const style = TIER_STYLE[tier] || TIER_STYLE.common
  const cx = canvas.width / 2
  const cy = canvas.height * 0.45

  const sparkCount = tier === 'legendary' ? 64 : tier === 'epic' ? 42 : tier === 'rare' ? 28 : 18
  for (let i = 0; i < sparkCount; i++) {
    const angle = (Math.PI * 2 * i) / sparkCount + (Math.random() - 0.5) * 0.28
    const speed = 2.0 + Math.random() * (tier === 'legendary' ? 6.2 : tier === 'epic' ? 4.6 : 3.2)
    particles.push({
      kind: 'spark',
      x: cx + (Math.random() - 0.5) * 32,
      y: cy + (Math.random() - 0.5) * 24,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed - 1.0,
      size: 1.5 + Math.random() * 2.6,
      alpha: 0.95,
      rgb: i % 3 === 0 ? style.secondaryParticle : style.particle,
      angle: 0,
      spin: 0,
      phase: 0,
      decay: 0.013 + Math.random() * 0.008,
    })
  }

  // Metallic foil confetti shards for rare+
  const shardCount = tier === 'legendary' ? 32 : tier === 'epic' ? 18 : tier === 'rare' ? 10 : 0
  for (let i = 0; i < shardCount; i++) {
    const angle = -Math.PI + Math.random() * Math.PI * 2
    const speed = 2.4 + Math.random() * 5.0
    particles.push({
      kind: 'shard',
      x: cx + (Math.random() - 0.5) * 50,
      y: cy + (Math.random() - 0.5) * 30,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed - 2.2,
      size: 4 + Math.random() * 4.5,
      alpha: 0.92,
      rgb: i % 2 === 0 ? style.particle : style.secondaryParticle,
      angle: Math.random() * Math.PI * 2,
      spin: (Math.random() - 0.5) * 0.22,
      phase: Math.random() * Math.PI * 2,
      decay: 0.008 + Math.random() * 0.006,
    })
  }
}

function startCanvas() {
  stopCanvas()
  const canvas = canvasRef.value
  if (!canvas || prefersReducedMotion.value) return
  const ctx = canvas.getContext('2d')
  if (!ctx) return

  const resize = () => {
    canvas.width = window.innerWidth
    canvas.height = window.innerHeight
  }
  resize()

  particles = Array.from({ length: 64 }, (_, i) => ({
    kind: 'mote',
    x: Math.random() * canvas.width,
    y: Math.random() * canvas.height,
    vx: (Math.random() - 0.5) * 0.22,
    vy: -0.14 - Math.random() * 0.28,
    size: i % 5 === 0 ? 2.2 + Math.random() * 1.4 : 0.8 + Math.random() * 1.4,
    alpha: 0.12 + Math.random() * 0.32,
    rgb: activeTier.value.particle,
    angle: 0,
    spin: 0,
    phase: Math.random() * Math.PI * 2,
    decay: 0,
  }))

  let tick = 0
  const loop = () => {
    tick += 0.025
    ctx.clearRect(0, 0, canvas.width, canvas.height)
    const ambientRgb = activeTier.value.particle

    for (let i = particles.length - 1; i >= 0; i--) {
      const p = particles[i]
      if (p.kind === 'mote') {
        p.x += p.vx + Math.sin(tick + p.phase) * 0.16
        p.y += p.vy
        if (p.y < -12) p.y = canvas.height + 12
        if (p.x < -12) p.x = canvas.width + 12
        if (p.x > canvas.width + 12) p.x = -12
        const twinkle = 0.65 + 0.35 * Math.sin(tick * 1.7 + p.phase)
        ctx.beginPath()
        ctx.arc(p.x, p.y, p.size, 0, Math.PI * 2)
        ctx.fillStyle = `rgba(${ambientRgb}, ${(p.alpha * twinkle).toFixed(3)})`
        ctx.fill()
      } else if (p.kind === 'spark') {
        p.x += p.vx
        p.y += p.vy
        p.vx *= 0.96
        p.vy = p.vy * 0.96 + 0.04
        p.alpha -= p.decay
        if (p.alpha <= 0.01) {
          particles.splice(i, 1)
          continue
        }
        // Star-like glowing spark
        ctx.save()
        ctx.translate(p.x, p.y)
        ctx.fillStyle = `rgba(${p.rgb}, ${p.alpha.toFixed(3)})`
        ctx.beginPath()
        ctx.arc(0, 0, p.size, 0, Math.PI * 2)
        ctx.fill()
        if (p.size > 2) {
          ctx.strokeStyle = `rgba(255, 255, 255, ${(p.alpha * 0.7).toFixed(3)})`
          ctx.lineWidth = 0.8
          ctx.beginPath()
          ctx.moveTo(-p.size * 2.1, 0)
          ctx.lineTo(p.size * 2.1, 0)
          ctx.moveTo(0, -p.size * 2.1)
          ctx.lineTo(0, p.size * 2.1)
          ctx.stroke()
        }
        ctx.restore()
      } else {
        // Metallic foil confetti shard
        p.x += p.vx
        p.y += p.vy
        p.vx *= 0.975
        p.vy = p.vy * 0.975 + 0.075
        p.angle += p.spin
        p.alpha -= p.decay
        if (p.alpha <= 0.01) {
          particles.splice(i, 1)
          continue
        }
        const scaleY = Math.cos(tick * 3 + p.phase)
        ctx.save()
        ctx.translate(p.x, p.y)
        ctx.rotate(p.angle)
        ctx.scale(1, Math.abs(scaleY) * 0.75 + 0.25)
        ctx.fillStyle = `rgba(${p.rgb}, ${p.alpha.toFixed(3)})`
        ctx.fillRect(-p.size / 2, -p.size * 0.28, p.size, p.size * 0.56)
        ctx.restore()
      }
    }
    canvasRaf = requestAnimationFrame(loop)
  }
  canvasRaf = requestAnimationFrame(loop)
}

function stopCanvas() {
  if (canvasRaf != null) {
    cancelAnimationFrame(canvasRaf)
    canvasRaf = null
  }
}

// ==================== Isolated Draw Provider (Algorithm Decoupled) ====================

const MOCK_CN_WORDS = ['星河', '零号', '极光', '晨光', '破晓', '赤焰', '凌霄', '玉衡', '霜华', '听雨']
const MOCK_EN_WORDS = ['NOVA', 'APEX', 'LUNA', 'ZERO', 'ECHO', 'LUX', 'ZEN', 'KAI']

function generateMockCardCode(): string {
  const mode = Math.floor(Math.random() * 4)
  if (mode === 0) {
    if (Math.random() < 0.2) {
      const d = Math.floor(Math.random() * 9) + 1
      return `${d}${d}${d}${d}`
    }
    return String(10000 + Math.floor(Math.random() * 90000))
  }
  if (mode === 1) {
    const w = MOCK_EN_WORDS[Math.floor(Math.random() * MOCK_EN_WORDS.length)]
    const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZ'
    return `${w}${chars[Math.floor(Math.random() * chars.length)]}${chars[Math.floor(Math.random() * chars.length)]}`
  }
  if (mode === 2) {
    const w = MOCK_CN_WORDS[Math.floor(Math.random() * MOCK_CN_WORDS.length)]
    return Math.random() < 0.45 ? w : `${w}${String(Math.floor(Math.random() * 99) + 1).padStart(2, '0')}`
  }
  const w = MOCK_EN_WORDS[Math.floor(Math.random() * MOCK_EN_WORDS.length)]
  return `${w}-${100 + Math.floor(Math.random() * 900)}`
}

async function requestSingleDraw(): Promise<api.GachaDrawResult> {
  if (!isMockMode) {
    return api.gachaDraw()
  }
  const cost = pool.value.cost_cents
  if (mockBalance.value < cost / 100) {
    throw new Error('模拟余额不足，请点击右上角「重置」继续体验。')
  }
  const entries = pool.value.entries
  const totalWeight = entries.reduce((sum, e) => sum + e.weight, 0)
  let r = Math.random() * totalWeight
  let picked = entries[0]
  for (const e of entries) {
    r -= e.weight
    if (r <= 0) {
      picked = e
      break
    }
  }
  const pack = MATERIAL_PACKS[Math.floor(Math.random() * MATERIAL_PACKS.length)]
  mockBalance.value = Math.max(0, Number((mockBalance.value - cost / 100).toFixed(2)))
  mockCardSeq += 1
  return {
    card_id: mockCardSeq,
    card_code: generateMockCardCode(),
    sku_code: picked.sku_code,
    title: picked.title,
    display_label: picked.display_label,
    theme: pack.theme,
    total_units: picked.total_units,
    tier: picked.tier,
    tier_label: picked.tier_label,
    cost_cents: cost,
    paid_after: mockBalance.value,
    created_at: new Date().toISOString(),
  }
}

// ==================== Interactive 3D Pack + Drag-to-Tear ====================

function onPackPointerMove(e: PointerEvent) {
  if (phase.value !== 'idle' || prefersReducedMotion.value) return
  const el = e.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  const nx = (e.clientX - rect.left) / rect.width
  const ny = (e.clientY - rect.top) / rect.height
  packTiltX.value = (0.5 - ny) * 15
  packTiltY.value = (nx - 0.5) * 19
  packShineX.value = nx * 100
  packShineY.value = ny * 100
}

function onPackPointerLeave() {
  packTiltX.value = 0
  packTiltY.value = 0
}

function onTearPointerDown(e: PointerEvent) {
  if (phase.value !== 'idle') return
  isDraggingTear.value = true
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  updateTearFromClientX(e.clientX)
}

function onTearPointerMove(e: PointerEvent) {
  if (!isDraggingTear.value) return
  updateTearFromClientX(e.clientX)
}

function onTearPointerUp() {
  if (!isDraggingTear.value) return
  isDraggingTear.value = false
  if (tearProgress.value >= 0.65) {
    void triggerSingleOpen()
  } else {
    tearProgress.value = 0
  }
}

function updateTearFromClientX(clientX: number) {
  const el = tearTrackRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const p = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width))
  tearProgress.value = p
  if (p > 0.06) {
    spawnTearSparks(rect.left + rect.width * p, rect.bottom)
  }
  if (p >= 0.86) {
    isDraggingTear.value = false
    void triggerSingleOpen()
  }
}

// ==================== Opening Sequence ====================

function settleNow() {
  clearTimers()
  tearProgress.value = 1
  phase.value = 'settled'
  shockwaveKey.value += 1
  if (result.value) {
    spawnRevealBurst(result.value.tier)
    playCardRevealChime(result.value.tier)
  }
}

async function triggerSingleOpen() {
  if (isBusy.value) return
  errorMsg.value = ''
  batchCards.value = []
  phase.value = 'requesting'

  try {
    const drawn = await requestSingleDraw()
    result.value = drawn
    sessionHistory.value = [drawn, ...sessionHistory.value].slice(0, 12)
    emit('drawn', drawn)

    if (prefersReducedMotion.value) {
      settleNow()
      return
    }

    // Beat 1: Foil Rip (380ms)
    tearProgress.value = 1
    phase.value = 'tearing'
    playFoilRip()

    // Beat 2: Shockwave + Card Rises & 3D Flips out of pack (920ms)
    schedule(() => {
      phase.value = 'rising'
      shockwaveKey.value += 1
      spawnRevealBurst(drawn.tier)
      playCardRevealChime(drawn.tier)
    }, 380)

    // Beat 3: Settle into inspection stage
    schedule(() => {
      phase.value = 'settled'
    }, 1360)
  } catch (err: unknown) {
    tearProgress.value = 0
    phase.value = 'idle'
    const message =
      (err as { response?: { data?: { message?: string } }; message?: string })?.response?.data
        ?.message ||
      (err as { message?: string })?.message ||
      '开启失败，请确认余额充足后重试。'
    errorMsg.value = message
  }
}

async function triggerBatchOpen() {
  if (!isMockMode || isBusy.value) return
  errorMsg.value = ''
  phase.value = 'requesting'
  const list: BatchCardItem[] = []
  try {
    for (let i = 0; i < 5; i++) {
      const item = await requestSingleDraw()
      list.push({ result: item, flipped: false })
    }
  } catch (err: unknown) {
    if (!list.length) {
      phase.value = 'idle'
      errorMsg.value = (err as { message?: string })?.message || '模拟余额不足。'
      return
    }
  }
  playFoilRip()
  batchCards.value = list
  sessionHistory.value = [...list.map((x) => x.result).reverse(), ...sessionHistory.value].slice(0, 12)
  result.value = list[0].result
  phase.value = 'batch'
}

function flipBatchCard(idx: number) {
  const item = batchCards.value[idx]
  if (!item) return
  if (!item.flipped) {
    item.flipped = true
    result.value = item.result
    shockwaveKey.value += 1
    spawnRevealBurst(item.result.tier)
    playCardRevealChime(item.result.tier)
  } else {
    result.value = item.result
    phase.value = 'settled'
  }
}

function flipAllBatchCards() {
  let highest: api.GachaDrawResult | null = null
  const rank: Record<string, number> = { common: 1, rare: 2, epic: 3, legendary: 4 }
  for (const item of batchCards.value) {
    item.flipped = true
    if (!highest || (rank[item.result.tier] || 0) > (rank[highest.tier] || 0)) {
      highest = item.result
    }
  }
  if (highest) {
    result.value = highest
    shockwaveKey.value += 1
    spawnRevealBurst(highest.tier)
    playCardRevealChime(highest.tier)
  }
}

function resetToNewPack() {
  clearTimers()
  tearProgress.value = 0
  packTiltX.value = 0
  packTiltY.value = 0
  phase.value = 'idle'
}

function inspectFromHistory(item: api.GachaDrawResult) {
  if (isBusy.value) return
  result.value = item
  phase.value = 'settled'
}

function handleKeydown(e: KeyboardEvent) {
  if (!props.open) return
  if (e.key === 'Escape') emit('close')
}

async function loadPool() {
  if (isMockMode) {
    pool.value = DEFAULT_MOCK_POOL
    return
  }
  try {
    pool.value = await api.gachaPool()
  } catch {
    pool.value = DEFAULT_MOCK_POOL
  }
}

watch(
  () => props.open,
  async (isOpen) => {
    if (isOpen) {
      errorMsg.value = ''
      tearProgress.value = 0
      phase.value = 'idle'
      await loadPool()
      await nextTick()
      startCanvas()
      window.addEventListener('keydown', handleKeydown)
    } else {
      clearTimers()
      stopCanvas()
      window.removeEventListener('keydown', handleKeydown)
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  clearTimers()
  stopCanvas()
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="theater-fade">
      <div
        v-if="open"
        class="theater-root"
        :style="{
          '--tier-c': activeTier.color,
          '--tier-glow': activeTier.glow,
          '--tier-soft': activeTier.soft,
        }"
        role="dialog"
        aria-modal="true"
        aria-label="星河卡包开箱大厅"
      >
        <!-- Multi-layer Canvas Particles (Motes + Tear Sparks + Foil Shards) -->
        <canvas ref="canvasRef" class="studio-canvas" aria-hidden="true" />

        <!-- Volumetric Studio Spotlight Cones -->
        <div
          class="studio-spotlight"
          :class="{ 'is-intense': phase === 'rising' || phase === 'settled' }"
          aria-hidden="true"
        />
        <div class="studio-beam is-left" aria-hidden="true" />
        <div class="studio-beam is-right" aria-hidden="true" />

        <!-- Perspective Studio Floor Grid & Vignette -->
        <div class="studio-floor" aria-hidden="true" />
        <div class="studio-vignette" aria-hidden="true" />

        <!-- Architectural Viewfinder Frame -->
        <div class="studio-frame" aria-hidden="true">
          <span class="sf-corner tl" />
          <span class="sf-corner tr" />
          <span class="sf-corner bl" />
          <span class="sf-corner br" />
        </div>

        <!-- Expanding Reveal Shockwave Ring -->
        <div
          v-if="shockwaveKey > 0 && (phase === 'rising' || phase === 'settled')"
          :key="shockwaveKey"
          class="reveal-shockwave"
          :class="{ 'is-legendary': result?.tier === 'legendary' }"
          aria-hidden="true"
        />

        <!-- Minimal Top HUD -->
        <header class="theater-hud">
          <div class="hud-left">
            <button type="button" class="hud-back" @click="emit('close')">
              <Icon name="arrowLeft" size="sm" />
              <span>返回交易市场</span>
            </button>
            <span class="hud-divider" />
            <strong class="hud-title">GPT-6 Luna 卡包</strong>
            <span v-if="isMockMode" class="hud-tag">Mock</span>
          </div>

          <div class="hud-right">
            <div v-if="isMockMode" class="hud-pill">
              <span>模拟余额</span>
              <strong class="mono">${{ mockBalance.toFixed(2) }}</strong>
              <button type="button" class="hud-mini-btn" @click="mockBalance = 100">重置</button>
            </div>
            <button type="button" class="hud-btn" @click="showOddsDrawer = !showOddsDrawer">
              收录与概率
            </button>
            <button
              type="button"
              class="hud-btn"
              :class="{ 'is-off': !soundEnabled }"
              @click="soundEnabled = !soundEnabled"
            >
              {{ soundEnabled ? '音效开' : '已静音' }}
            </button>
          </div>
        </header>

        <!-- Collapsible Odds / Material Popover -->
        <Transition name="fade-down">
          <aside v-if="showOddsDrawer" class="odds-popover">
            <div class="op-head">
              <strong>本系列收录规格</strong>
              <small>{{ isMockMode ? '占位概率 · 新算法待定稿' : '公开固定概率' }}</small>
            </div>
            <div class="op-rows">
              <div v-for="e in pool.entries" :key="e.sku_code" class="op-row">
                <i class="dot" :style="{ background: TIER_STYLE[e.tier]?.color || '#94a3b8' }" />
                <span>{{ e.tier_label }} · {{ formatTokens(e.total_units) }} eToken</span>
                <strong class="mono">{{ e.probability_pct }}%</strong>
              </div>
            </div>
            <div class="op-mats">
              <span v-for="p in MATERIAL_PACKS" :key="p.id" class="op-mat">
                <i class="dot" :style="{ background: p.swatch }" />{{ p.name }}
              </span>
            </div>
          </aside>
        </Transition>

        <!-- ==================== CENTER IMMERSIVE STAGE ==================== -->
        <main class="theater-stage">
          <!-- PHASE 1 & 2: Interactive 3D Foil Booster Pack + Rip + Card Emergence -->
          <div
            v-if="phase === 'idle' || phase === 'requesting' || phase === 'tearing' || phase === 'rising'"
            class="pack-theater"
          >
            <div class="pack-pedestal">
              <!-- Concentric Studio Pedestal Disc & Orbiting Brass Rings -->
              <div class="pedestal-rings" :class="{ 'is-active': phase === 'tearing' || phase === 'rising' }" aria-hidden="true">
                <span class="pr-ring outer" />
                <span class="pr-ring inner" />
                <span class="pr-shadow" />
              </div>

              <!-- Soft Volumetric Sunburst behind rising card -->
              <div
                v-if="phase === 'tearing' || phase === 'rising'"
                class="stage-sunburst"
                :class="{ 'is-visible': phase === 'rising' }"
                aria-hidden="true"
              />

              <!-- Rising & 3D Flipping Card -->
              <div
                v-if="resultCard && (phase === 'tearing' || phase === 'rising')"
                class="flip-card-stage"
                :class="{ 'is-rising': phase === 'rising' }"
              >
                <div class="flip-card-inner" :class="{ 'is-flipped': phase === 'rising' }">
                  <div class="flip-face flip-back">
                    <div class="back-filigree">
                      <span class="bf-corner tl" />
                      <span class="bf-corner tr" />
                      <span class="bf-corner bl" />
                      <span class="bf-corner br" />
                      <svg class="bf-emblem" viewBox="0 0 80 80" aria-hidden="true">
                        <circle cx="40" cy="40" r="34" fill="none" stroke="currentColor" stroke-width="0.9" stroke-dasharray="3 4" opacity="0.55" />
                        <polygon points="40,10 47,33 70,40 47,47 40,70 33,47 10,40 33,33" fill="none" stroke="currentColor" stroke-width="1.2" />
                        <circle cx="40" cy="40" r="10" fill="none" stroke="currentColor" stroke-width="1" />
                      </svg>
                      <div class="back-emblem">
                        <span>SUB2API ARCHIVE</span>
                        <strong>COLLECTOR</strong>
                      </div>
                    </div>
                  </div>
                  <div class="flip-face flip-front">
                    <RewardCardHolographic :card="resultCard" />
                  </div>
                </div>
              </div>

              <!-- 3D Metallic Foil Booster Pack -->
              <div
                class="foil-pack-shell"
                :class="{
                  'is-idle': phase === 'idle' && !isDraggingTear,
                  'is-tearing': phase === 'tearing',
                  'is-dropping': phase === 'rising',
                }"
                :style="{
                  transform: `perspective(1200px) rotateX(${packTiltX}deg) rotateY(${packTiltY}deg)`,
                  '--sx': `${packShineX}%`,
                  '--sy': `${packShineY}%`,
                  '--tear-p': tearProgress,
                }"
                @pointermove="onPackPointerMove"
                @pointerleave="onPackPointerLeave"
              >
                <!-- Subtle Aura Glow behind Pack -->
                <div class="pack-back-aura" aria-hidden="true" />

                <!-- Top Tear-Off Foil Cap -->
                <div
                  ref="tearTrackRef"
                  class="pack-top-cap"
                  @pointerdown="onTearPointerDown"
                  @pointermove="onTearPointerMove"
                  @pointerup="onTearPointerUp"
                  @pointercancel="onTearPointerUp"
                >
                  <div class="crimp-pattern" />
                  <div class="tear-notch left" aria-hidden="true" />
                  <div class="tear-notch right" aria-hidden="true" />
                  <div class="tear-guide">
                    <div class="tear-fill" :style="{ width: `calc(${tearProgress * 100}%)` }" />
                    <span
                      class="tear-handle"
                      :style="{ left: `calc(3px + (100% - 34px) * ${tearProgress})` }"
                    >
                      »
                    </span>
                    <span class="tear-label">
                      <span>{{ tearProgress > 0.08 ? '继续右滑...' : '按住右滑撕开' }}</span>
                      <span v-if="tearProgress <= 0.08" class="tear-chevrons" aria-hidden="true">
                        <i>›</i><i>›</i><i>›</i>
                      </span>
                    </span>
                  </div>
                </div>

                <!-- Volumetric Light Seam (illuminates during drag & rip) -->
                <div
                  class="pack-light-seam"
                  :style="{
                    opacity: phase === 'tearing' ? 1 : tearProgress > 0.05 ? Math.min(0.95, tearProgress * 1.15) : 0,
                  }"
                />

                <!-- Main Matte Metallic Foil Body -->
                <div class="pack-body" @click="phase === 'idle' && triggerSingleOpen()">
                  <!-- Metallic Center Spine Highlight & Animated Foil Sweep -->
                  <div class="pack-spine" aria-hidden="true" />
                  <div class="pack-foil-sweep" aria-hidden="true" />
                  <div class="pack-foil-specular" aria-hidden="true" />

                  <div class="pack-inner-border">
                    <span class="pib-rivet tl">✦</span>
                    <span class="pib-rivet tr">✦</span>
                    <span class="pib-rivet bl">✦</span>
                    <span class="pib-rivet br">✦</span>

                    <div class="pb-top">
                      <span class="pb-edition">ED.01</span>
                      <span class="pb-seal-badge">SEALED</span>
                      <span class="pb-serial mono">100K–1M</span>
                    </div>

                    <div class="pb-center">
                      <!-- Engraved Geometric Star Compass Crest -->
                      <div class="pb-crest">
                        <svg class="crest-svg" viewBox="0 0 120 120" aria-hidden="true">
                          <circle cx="60" cy="60" r="54" fill="none" stroke="rgba(245,158,11,0.35)" stroke-width="1" />
                          <circle cx="60" cy="60" r="46" fill="none" stroke="rgba(245,158,11,0.55)" stroke-width="1" stroke-dasharray="4 5" />
                          <polygon
                            points="60,12 69,48 108,60 69,72 60,108 51,72 12,60 51,48"
                            fill="rgba(245,158,11,0.09)"
                            stroke="rgba(253,224,71,0.75)"
                            stroke-width="1.2"
                          />
                          <polygon
                            points="60,26 65,53 94,60 65,67 60,94 55,67 26,60 55,53"
                            fill="none"
                            stroke="rgba(255,255,255,0.28)"
                            stroke-width="0.9"
                          />
                        </svg>
                        <span class="crest-core">LUNA</span>
                      </div>

                      <div class="pb-title-wrap">
                        <h2>GPT-6 LUNA</h2>
                        <div class="pb-rule"><i /><span>COLLECTOR TOKEN PACK</span><i /></div>
                      </div>
                    </div>

                    <div class="pb-bottom">
                      <div class="pb-specs">
                        <span>满额封存实卡</span>
                        <i>·</i>
                        <span>8 大材质包</span>
                        <i>·</i>
                        <span>CS 模板编号</span>
                      </div>
                      <div class="pb-barcode" aria-hidden="true">
                        <span class="bc-bars" />
                        <code class="mono">S2A-01-LUNA-FOIL</code>
                      </div>
                    </div>
                  </div>
                  <div class="crimp-pattern is-bottom" />
                </div>
              </div>
            </div>

            <!-- Action Dock under Pack -->
            <div class="pack-dock">
              <p v-if="errorMsg" class="dock-err">{{ errorMsg }}</p>
              <template v-if="isBusy">
                <button type="button" class="dock-ghost" @click="settleNow">跳过动画</button>
              </template>
              <template v-else>
                <div class="dock-btns">
                  <button type="button" class="dock-primary" @click="triggerSingleOpen">
                    <Icon name="sparkles" size="sm" />
                    <span>开一包 · ${{ ((pool.cost_cents ?? 25) / 100).toFixed(2) }}</span>
                  </button>
                  <button
                    v-if="isMockMode"
                    type="button"
                    class="dock-secondary"
                    @click="triggerBatchOpen"
                  >
                    五连开 · ${{ (((pool.cost_cents ?? 25) * 5) / 100).toFixed(2) }}
                  </button>
                </div>
              </template>
            </div>
          </div>

          <!-- PHASE 3: Full-Screen Settled Card Inspection -->
          <div v-else-if="phase === 'settled' && result && resultCard" class="inspect-stage">
            <div class="inspect-card-col">
              <!-- Rotating Engraved Hairline Ring + Volumetric Halo -->
              <div class="inspect-orbit-ring" aria-hidden="true">
                <svg viewBox="0 0 440 440">
                  <circle cx="220" cy="220" r="206" fill="none" stroke="currentColor" stroke-width="0.9" stroke-dasharray="6 10" opacity="0.32" />
                  <circle cx="220" cy="220" r="188" fill="none" stroke="currentColor" stroke-width="0.6" opacity="0.18" />
                </svg>
              </div>
              <div
                class="inspect-card-halo"
                :style="{ background: `radial-gradient(circle, ${activeTier.soft}, transparent 68%)` }"
                aria-hidden="true"
              />
              <div class="inspect-card-wrap">
                <RewardCardHolographic :card="resultCard" />
              </div>
              <div class="inspect-floor-glow" aria-hidden="true" />
            </div>

            <div class="inspect-meta-col">
              <div class="im-badges">
                <span
                  class="im-tier"
                  :style="{ color: activeTier.color, borderColor: activeTier.color }"
                >
                  <span class="im-stars" aria-hidden="true">{{ '★'.repeat(activeTier.stars) }}</span>
                  {{ activeTier.name }}
                </span>
                <span class="im-tag">{{ resultIdMeta.kindLabel }}</span>
                <span v-for="b in resultIdMeta.badges" :key="b" class="im-tag is-rare">{{ b }}</span>
              </div>

              <h2 class="im-title">{{ result.title }}</h2>

              <div class="im-grid">
                <div class="im-cell">
                  <span>卡号 ID</span>
                  <strong class="mono">#{{ result.card_code }}</strong>
                </div>
                <div v-if="resultPattern" class="im-cell">
                  <span>涂装材质</span>
                  <strong>
                    <i class="dot" :style="{ background: resultPattern.material.swatch }" />
                    {{ resultPattern.material.name }} · {{ resultPattern.seedLabel }}
                  </strong>
                </div>
                <div class="im-cell">
                  <span>卡片面额</span>
                  <strong class="mono">{{ formatTokens(result.total_units) }} eToken</strong>
                </div>
                <div class="im-cell">
                  <span>本次消费 / 余额</span>
                  <strong class="mono">-${{ (result.cost_cents / 100).toFixed(2) }} / ${{ result.paid_after.toFixed(2) }}</strong>
                </div>
              </div>

              <div class="im-actions">
                <button type="button" class="dock-primary" @click="resetToNewPack">
                  再开一包
                </button>
                <button
                  v-if="isMockMode"
                  type="button"
                  class="dock-secondary"
                  @click="triggerBatchOpen"
                >
                  五连开包
                </button>
                <button
                  type="button"
                  class="dock-gold"
                  @click="emit('go-sell', result.sku_code)"
                >
                  去市场挂单
                </button>
              </div>
            </div>
          </div>

          <!-- PHASE 4: Interactive 5-Pack Fan-Out Flip Table (Mock) -->
          <div v-else-if="phase === 'batch'" class="batch-theater">
            <div class="bt-head">
              <h2>五连开包</h2>
              <div class="bt-actions">
                <button v-if="!allBatchFlipped" type="button" class="dock-primary" @click="flipAllBatchCards">
                  全部翻开
                </button>
                <button type="button" class="dock-secondary" @click="triggerBatchOpen">
                  再来五连
                </button>
                <button type="button" class="dock-ghost" @click="resetToNewPack">
                  返回单包
                </button>
              </div>
            </div>

            <div class="bt-fan">
              <div
                v-for="(item, idx) in batchCards"
                :key="item.result.card_id"
                class="bt-slot"
                :class="{ 'is-flipped': item.flipped }"
                :style="{ '--slot-c': TIER_STYLE[item.result.tier]?.color || '#94a3b8' }"
                @click="flipBatchCard(idx)"
              >
                <div class="bt-flip" :class="{ 'is-flipped': item.flipped }">
                  <div class="bt-face bt-back">
                    <span class="bt-back-frame" aria-hidden="true" />
                    <span class="bt-num mono">0{{ idx + 1 }}</span>
                    <span class="bt-crest-mini">✦</span>
                    <strong>点击翻开</strong>
                  </div>
                  <div class="bt-face bt-front">
                    <div class="bt-card-mini">
                      <RewardCardHolographic :card="toHoloCard(item.result)" />
                    </div>
                    <div class="bt-info">
                      <div class="bt-info-top">
                        <span class="bt-tier" :style="{ color: TIER_STYLE[item.result.tier]?.color }">
                          {{ '★'.repeat(TIER_STYLE[item.result.tier]?.stars || 1) }} {{ item.result.tier_label }}
                        </span>
                        <code class="mono">#{{ item.result.card_code }}</code>
                      </div>
                      <small>{{ getMaterialByTheme(item.result.theme).name }} · {{ formatTokens(item.result.total_units) }}</small>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </main>

        <!-- Bottom Quiet Session Strip -->
        <footer v-if="sessionHistory.length" class="theater-foot">
          <span class="tf-label">本次收获（{{ sessionHistory.length }}）</span>
          <div class="tf-list">
            <button
              v-for="h in sessionHistory"
              :key="h.card_id"
              type="button"
              class="tf-chip"
              :class="{ 'is-active': result?.card_id === h.card_id && phase === 'settled' }"
              @click="inspectFromHistory(h)"
            >
              <i class="dot" :style="{ background: TIER_STYLE[h.tier]?.color || '#94a3b8' }" />
              <span>{{ formatTokens(h.total_units) }}</span>
              <code class="mono">#{{ h.card_code }}</code>
            </button>
          </div>
        </footer>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-variant-numeric: tabular-nums;
}

.dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
}

.theater-fade-enter-active,
.theater-fade-leave-active {
  transition: opacity 0.28s ease;
}
.theater-fade-enter-from,
.theater-fade-leave-to {
  opacity: 0;
}

.theater-root {
  position: fixed;
  inset: 0;
  z-index: 1300;
  background: radial-gradient(ellipse at 50% 15%, #191e2b 0%, #0b0e15 56%, #05060a 100%);
  color: #f3f4f6;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  user-select: none;
}

.studio-canvas {
  position: fixed;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
  z-index: 2;
}

/* ==================== Atmospheric Studio Lighting & Stage ==================== */

.studio-spotlight {
  position: fixed;
  top: -20vh;
  left: 50%;
  transform: translateX(-50%);
  width: 78vw;
  height: 82vh;
  background: radial-gradient(ellipse at 50% 22%, var(--tier-soft), transparent 68%);
  opacity: 0.48;
  pointer-events: none;
  z-index: 1;
  transition: opacity 0.55s ease, background 0.55s ease;
}

.studio-spotlight.is-intense {
  opacity: 0.92;
}

.studio-beam {
  position: fixed;
  top: -12vh;
  width: 34vw;
  height: 92vh;
  pointer-events: none;
  z-index: 1;
  background: linear-gradient(180deg, var(--tier-soft) 0%, transparent 78%);
  filter: blur(28px);
  opacity: 0.28;
  transition: background 0.6s ease;
}

.studio-beam.is-left {
  left: 14%;
  transform: rotate(-16deg);
  transform-origin: top center;
}

.studio-beam.is-right {
  right: 14%;
  transform: rotate(16deg);
  transform-origin: top center;
}

.studio-floor {
  position: fixed;
  left: -15vw;
  right: -15vw;
  bottom: -24vh;
  height: 52vh;
  pointer-events: none;
  z-index: 1;
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.045) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.045) 1px, transparent 1px);
  background-size: 56px 56px;
  transform: perspective(640px) rotateX(68deg);
  mask-image: radial-gradient(ellipse at 50% 30%, rgba(0, 0, 0, 0.85), transparent 72%);
}

.studio-vignette {
  position: fixed;
  inset: 0;
  pointer-events: none;
  z-index: 3;
  background: radial-gradient(ellipse at 50% 48%, transparent 52%, rgba(3, 4, 8, 0.72) 100%);
}

/* Architectural Viewfinder Frame */
.studio-frame {
  position: fixed;
  inset: 76px 26px 26px;
  pointer-events: none;
  z-index: 4;
}

.sf-corner {
  position: absolute;
  width: 22px;
  height: 22px;
  border-color: rgba(245, 158, 11, 0.34);
  border-style: solid;
}

.sf-corner.tl {
  top: 0;
  left: 0;
  border-width: 1.5px 0 0 1.5px;
}

.sf-corner.tr {
  top: 0;
  right: 0;
  border-width: 1.5px 1.5px 0 0;
}

.sf-corner.bl {
  bottom: 0;
  left: 0;
  border-width: 0 0 1.5px 1.5px;
}

.sf-corner.br {
  bottom: 0;
  right: 0;
  border-width: 0 1.5px 1.5px 0;
}

.sf-side {
  position: absolute;
  top: 50%;
  font-size: 10px;
  letter-spacing: 0.24em;
  color: rgba(255, 255, 255, 0.22);
  white-space: nowrap;
}

.sf-side.left {
  left: -82px;
  transform: translateY(-50%) rotate(-90deg);
}

.sf-side.right {
  right: -76px;
  transform: translateY(-50%) rotate(90deg);
}

/* Expanding Shockwave Ring */
.reveal-shockwave {
  position: fixed;
  top: 46%;
  left: 50%;
  width: 140px;
  height: 140px;
  border-radius: 50%;
  border: 2px solid var(--tier-c);
  box-shadow: 0 0 36px var(--tier-glow), inset 0 0 24px var(--tier-glow);
  transform: translate(-50%, -50%) scale(0.35);
  opacity: 0;
  pointer-events: none;
  z-index: 4;
  animation: shockwave-expand 0.85s cubic-bezier(0.16, 1, 0.3, 1) forwards;
}

.reveal-shockwave.is-legendary {
  border-width: 3px;
  animation-duration: 1.05s;
}

@keyframes shockwave-expand {
  0% {
    transform: translate(-50%, -50%) scale(0.35);
    opacity: 0.95;
  }
  100% {
    transform: translate(-50%, -50%) scale(5.4);
    opacity: 0;
  }
}

/* ==================== Top HUD ==================== */

.theater-hud {
  position: relative;
  z-index: 12;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 16px 28px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.07);
  background: rgba(8, 10, 15, 0.62);
  backdrop-filter: blur(14px);
}

.hud-left,
.hud-right {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.hud-back {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 12px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(255, 255, 255, 0.05);
  color: #e5e7eb;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}

.hud-back:hover {
  background: rgba(255, 255, 255, 0.11);
}

.hud-divider {
  width: 1px;
  height: 16px;
  background: rgba(255, 255, 255, 0.16);
}

.hud-title {
  font-size: 15px;
  font-weight: 700;
  letter-spacing: 0.02em;
}

.hud-tag {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 999px;
  background: rgba(245, 158, 11, 0.16);
  color: #fcd34d;
  border: 1px solid rgba(245, 158, 11, 0.34);
}

.hud-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 12px;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.05);
  border: 1px solid rgba(255, 255, 255, 0.1);
  font-size: 12.5px;
  color: #9ca3af;
}

.hud-pill strong {
  color: #f9fafb;
}

.hud-mini-btn {
  border: 0;
  background: rgba(255, 255, 255, 0.12);
  color: #e5e7eb;
  border-radius: 5px;
  padding: 2px 7px;
  font-size: 11px;
  cursor: pointer;
}

.hud-btn {
  height: 34px;
  padding: 0 12px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.13);
  background: rgba(255, 255, 255, 0.05);
  color: #e5e7eb;
  font-size: 12.5px;
  cursor: pointer;
}

.hud-btn:hover {
  background: rgba(255, 255, 255, 0.1);
}

.hud-btn.is-off {
  color: #6b7280;
}

/* Odds Popover */
.odds-popover {
  position: fixed;
  top: 74px;
  right: 28px;
  z-index: 25;
  width: 320px;
  border-radius: 14px;
  border: 1px solid rgba(245, 158, 11, 0.28);
  background: rgba(14, 17, 25, 0.96);
  backdrop-filter: blur(16px);
  padding: 14px 16px;
  box-shadow: 0 24px 54px rgba(0, 0, 0, 0.65);
}

.op-head {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  margin-bottom: 10px;
}

.op-head strong {
  font-size: 13px;
}

.op-head small {
  font-size: 11px;
  color: #9ca3af;
}

.op-rows {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 10px;
}

.op-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
}

.op-row > span {
  flex: 1 1 auto;
  color: #d1d5db;
}

.op-mats {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding-top: 10px;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
}

.op-mat {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: #9ca3af;
}

/* ==================== Center Stage ==================== */

.theater-stage {
  position: relative;
  z-index: 6;
  flex: 1 1 auto;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px 28px;
  overflow-y: auto;
}

.pack-theater {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 30px;
}

.pack-pedestal {
  position: relative;
  width: 380px;
  height: 430px;
  display: flex;
  align-items: center;
  justify-content: center;
}

/* Concentric Pedestal Rings under Pack */
.pedestal-rings {
  position: absolute;
  bottom: -14px;
  left: 50%;
  width: 340px;
  height: 110px;
  transform: translateX(-50%);
  pointer-events: none;
}

.pr-ring {
  position: absolute;
  inset: 0;
  border-radius: 50%;
  border: 1px solid rgba(245, 158, 11, 0.28);
  transform: rotateX(74deg);
}

.pr-ring.outer {
  border-style: dashed;
  animation: slow-spin-3d 28s linear infinite;
}

.pr-ring.inner {
  inset: 16px 38px;
  border-color: rgba(255, 255, 255, 0.16);
}

.pedestal-rings.is-active .pr-ring {
  border-color: var(--tier-c);
  box-shadow: 0 0 22px var(--tier-glow);
}

.pr-shadow {
  position: absolute;
  left: 20%;
  right: 20%;
  top: 26%;
  bottom: 24%;
  border-radius: 50%;
  background: radial-gradient(ellipse, rgba(0, 0, 0, 0.78), transparent 72%);
}

@keyframes slow-spin-3d {
  from {
    transform: rotateX(74deg) rotateZ(0deg);
  }
  to {
    transform: rotateX(74deg) rotateZ(360deg);
  }
}

/* Volumetric Sunburst during Reveal */
.stage-sunburst {
  position: absolute;
  width: 440px;
  height: 440px;
  border-radius: 50%;
  background: repeating-conic-gradient(
    from 0deg,
    var(--tier-soft) 0deg 10deg,
    transparent 10deg 30deg
  );
  mask-image: radial-gradient(circle, rgba(0, 0, 0, 0.82) 10%, transparent 66%);
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.45s ease;
  animation: sunburst-spin 24s linear infinite;
}

.stage-sunburst.is-visible {
  opacity: 0.72;
}

@keyframes sunburst-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

/* ==================== 3D Metallic Foil Booster Pack ==================== */

.foil-pack-shell {
  position: relative;
  width: 286px;
  height: 408px;
  display: flex;
  flex-direction: column;
  transition: transform 0.22s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.45s ease;
  filter: drop-shadow(0 32px 54px rgba(0, 0, 0, 0.78));
}

.foil-pack-shell.is-idle {
  animation: pack-float 4.8s ease-in-out infinite;
}

@keyframes pack-float {
  0%,
  100% {
    margin-top: 0;
  }
  50% {
    margin-top: -9px;
  }
}

.foil-pack-shell.is-dropping {
  transform: translateY(126px) scale(0.86) !important;
  opacity: 0;
  pointer-events: none;
}

.pack-back-aura {
  position: absolute;
  inset: -18px;
  border-radius: 24px;
  background: radial-gradient(circle at 50% 42%, rgba(245, 158, 11, 0.22), transparent 68%);
  filter: blur(18px);
  pointer-events: none;
  z-index: -1;
}

.pack-top-cap {
  position: relative;
  height: 58px;
  border-radius: 10px 10px 2px 2px;
  background: linear-gradient(180deg, #2d3342 0%, #191d27 100%);
  border: 1px solid rgba(255, 255, 255, 0.2);
  border-bottom: 1.5px dashed rgba(253, 224, 71, 0.5);
  overflow: hidden;
  cursor: grab;
  touch-action: none;
  transition: transform 0.38s cubic-bezier(0.4, 0, 0.2, 1), opacity 0.3s ease;
}

.foil-pack-shell.is-tearing .pack-top-cap {
  transform: translateX(92px) translateY(-38px) rotate(12deg);
  opacity: 0;
}

.tear-notch {
  position: absolute;
  bottom: -4px;
  width: 8px;
  height: 8px;
  background: #090b10;
  transform: rotate(45deg);
  z-index: 3;
}

.tear-notch.left {
  left: -4px;
}

.tear-notch.right {
  right: -4px;
}

.crimp-pattern {
  height: 13px;
  background: repeating-linear-gradient(
    90deg,
    rgba(255, 255, 255, 0.18) 0 2px,
    rgba(0, 0, 0, 0.42) 2px 5px
  );
  opacity: 0.75;
}

.crimp-pattern.is-bottom {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 15px;
}

.tear-guide {
  position: relative;
  margin: 5px 10px 6px;
  height: 34px;
  border-radius: 999px;
  background: rgba(6, 8, 13, 0.56);
  border: 1px solid rgba(251, 191, 36, 0.34);
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
}

.tear-fill {
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  background: linear-gradient(90deg, rgba(245, 158, 11, 0.22), rgba(251, 191, 36, 0.58));
  pointer-events: none;
}

.tear-handle {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  width: 28px;
  height: 28px;
  border-radius: 50%;
  background: linear-gradient(135deg, #fde68a, #f59e0b);
  color: #111827;
  font-size: 16px;
  font-weight: 900;
  line-height: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 0 12px rgba(245, 158, 11, 0.6);
  pointer-events: none;
  z-index: 3;
}

.tear-label {
  position: relative;
  z-index: 2;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding-left: 22px;
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: 0.05em;
  color: #f3f4f6;
  pointer-events: none;
}

.tear-chevrons {
  display: inline-flex;
  gap: 1px;
  font-style: normal;
  font-weight: 800;
  color: #fcd34d;
}

.tear-chevrons i {
  font-style: normal;
  animation: tear-chevron 1.3s ease-in-out infinite;
}

.tear-chevrons i:nth-child(2) {
  animation-delay: 0.18s;
}

.tear-chevrons i:nth-child(3) {
  animation-delay: 0.36s;
}

@keyframes tear-chevron {
  0%,
  100% {
    opacity: 0.28;
    transform: translateX(0);
  }
  50% {
    opacity: 1;
    transform: translateX(2px);
  }
}

.pack-light-seam {
  height: 3px;
  background: #ffffff;
  box-shadow: 0 0 26px 7px var(--tier-c);
  transition: opacity 0.15s ease;
}

.pack-body {
  position: relative;
  flex: 1 1 auto;
  border-radius: 2px 2px 12px 12px;
  background:
    repeating-linear-gradient(
      125deg,
      rgba(255, 255, 255, 0.03) 0 1px,
      transparent 1px 7px
    ),
    linear-gradient(155deg, #272d3c 0%, #151924 46%, #0c0f16 100%);
  border: 1px solid rgba(255, 255, 255, 0.18);
  border-top: 0;
  padding: 15px 15px 25px;
  overflow: hidden;
  cursor: pointer;
}

/* Center Heat-Seal Metallic Spine */
.pack-spine {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 50%;
  width: 34%;
  transform: translateX(-50%);
  background: linear-gradient(
    90deg,
    transparent,
    rgba(255, 255, 255, 0.045) 45%,
    rgba(255, 255, 255, 0.09) 50%,
    rgba(255, 255, 255, 0.045) 55%,
    transparent
  );
  pointer-events: none;
}

/* Periodic Foil Glint Sweep */
.pack-foil-sweep {
  position: absolute;
  inset: -40%;
  background: linear-gradient(
    115deg,
    transparent 38%,
    rgba(253, 224, 71, 0.1) 48%,
    rgba(255, 255, 255, 0.18) 50%,
    rgba(253, 224, 71, 0.08) 52%,
    transparent 62%
  );
  pointer-events: none;
  animation: foil-sweep 6.4s ease-in-out infinite;
}

@keyframes foil-sweep {
  0%,
  55% {
    transform: translateX(-75%);
  }
  100% {
    transform: translateX(75%);
  }
}

.pack-foil-specular {
  position: absolute;
  inset: 0;
  background: radial-gradient(
    circle at var(--sx, 50%) var(--sy, 30%),
    rgba(255, 255, 255, 0.18),
    transparent 56%
  );
  pointer-events: none;
}

.pack-inner-border {
  position: relative;
  z-index: 2;
  height: 100%;
  border-radius: 8px;
  border: 1px solid rgba(245, 158, 11, 0.36);
  box-shadow: inset 0 0 24px rgba(245, 158, 11, 0.06);
  padding: 14px 14px 12px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
}

.pib-rivet {
  position: absolute;
  font-size: 9px;
  color: rgba(253, 224, 71, 0.6);
  line-height: 1;
}

.pib-rivet.tl {
  top: 5px;
  left: 6px;
}

.pib-rivet.tr {
  top: 5px;
  right: 6px;
}

.pib-rivet.bl {
  bottom: 5px;
  left: 6px;
}

.pib-rivet.br {
  bottom: 5px;
  right: 6px;
}

.pb-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 6px;
  font-size: 9.5px;
  letter-spacing: 0.1em;
  color: #9ca3af;
  padding: 0 8px;
  white-space: nowrap;
}

.pb-seal-badge {
  padding: 2px 6px;
  border-radius: 4px;
  background: rgba(245, 158, 11, 0.14);
  color: #fde68a;
  border: 1px solid rgba(245, 158, 11, 0.32);
  font-size: 9px;
  font-weight: 700;
}

.pb-center {
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.pb-crest {
  position: relative;
  width: 108px;
  height: 108px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.crest-svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  filter: drop-shadow(0 0 12px rgba(245, 158, 11, 0.35));
}

.crest-core {
  position: relative;
  z-index: 2;
  font-size: 13px;
  font-weight: 800;
  letter-spacing: 0.22em;
  color: #fef08a;
  text-shadow: 0 0 12px rgba(245, 158, 11, 0.6);
}

.pb-title-wrap {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 5px;
}

.pb-center h2 {
  margin: 0;
  font-size: 23px;
  font-weight: 800;
  letter-spacing: 0.1em;
  background: linear-gradient(180deg, #ffffff 0%, #fde68a 100%);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

.pb-rule {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.pb-rule i {
  width: 18px;
  height: 1px;
  background: rgba(245, 158, 11, 0.45);
}

.pb-rule span {
  font-size: 9.5px;
  letter-spacing: 0.2em;
  color: #9ca3af;
}

.pb-bottom {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

.pb-specs {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 10.5px;
  color: #d1d5db;
}

.pb-specs i {
  font-style: normal;
  color: rgba(245, 158, 11, 0.65);
}

.pb-barcode {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 3px;
  opacity: 0.55;
}

.bc-bars {
  width: 112px;
  height: 10px;
  background: repeating-linear-gradient(
    90deg,
    #e5e7eb 0 1.5px,
    transparent 1.5px 3.5px,
    #e5e7eb 3.5px 4.5px,
    transparent 4.5px 7.5px
  );
}

.pb-barcode code {
  font-size: 8.5px;
  letter-spacing: 0.16em;
  color: #9ca3af;
}

/* ==================== Rising 3D Flip Card ==================== */

.flip-card-stage {
  position: absolute;
  width: 348px;
  height: 220px;
  z-index: 6;
  perspective: 1400px;
  transform: translateY(72px) scale(0.74);
  opacity: 0;
  transition: transform 0.8s cubic-bezier(0.16, 1, 0.3, 1), opacity 0.35s ease;
}

.flip-card-stage.is-rising {
  transform: translateY(-12px) scale(1.07);
  opacity: 1;
}

.flip-card-inner {
  position: relative;
  width: 100%;
  height: 100%;
  transform-style: preserve-3d;
  transition: transform 0.88s cubic-bezier(0.22, 1, 0.36, 1);
}

.flip-card-inner.is-flipped {
  transform: rotateY(180deg);
}

.flip-face {
  position: absolute;
  inset: 0;
  backface-visibility: hidden;
  border-radius: 16px;
}

.flip-back {
  background: radial-gradient(circle at 50% 40%, #262c3b, #10131c 75%);
  border: 1.5px solid rgba(245, 158, 11, 0.52);
  padding: 12px;
  display: flex;
  box-shadow: 0 24px 48px rgba(0, 0, 0, 0.72);
}

.back-filigree {
  position: relative;
  flex: 1;
  border-radius: 10px;
  border: 1px solid rgba(245, 158, 11, 0.3);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: #fcd34d;
}

.bf-corner {
  position: absolute;
  width: 12px;
  height: 12px;
  border-color: rgba(253, 224, 71, 0.65);
  border-style: solid;
}

.bf-corner.tl {
  top: 6px;
  left: 6px;
  border-width: 1.5px 0 0 1.5px;
}
.bf-corner.tr {
  top: 6px;
  right: 6px;
  border-width: 1.5px 1.5px 0 0;
}
.bf-corner.bl {
  bottom: 6px;
  left: 6px;
  border-width: 0 0 1.5px 1.5px;
}
.bf-corner.br {
  bottom: 6px;
  right: 6px;
  border-width: 0 1.5px 1.5px 0;
}

.bf-emblem {
  width: 68px;
  height: 68px;
}

.back-emblem {
  text-align: center;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.back-emblem span {
  font-size: 9.5px;
  letter-spacing: 0.24em;
  color: #9ca3af;
}

.back-emblem strong {
  font-size: 16px;
  letter-spacing: 0.2em;
  color: #fde68a;
}

.flip-front {
  transform: rotateY(180deg);
  filter: drop-shadow(0 28px 56px rgba(0, 0, 0, 0.78));
}

/* ==================== Action Dock ==================== */

.pack-dock {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.dock-btns {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
  justify-content: center;
}

.dock-primary,
.dock-secondary,
.dock-gold,
.dock-ghost {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  height: 44px;
  padding: 0 24px;
  border-radius: 10px;
  font-size: 14px;
  font-weight: 700;
  cursor: pointer;
  transition: transform 0.14s ease, background 0.15s ease, box-shadow 0.15s ease;
}

.dock-primary {
  border: 0;
  background: linear-gradient(180deg, #ffffff 0%, #e5e7eb 100%);
  color: #111827;
  box-shadow: 0 8px 24px rgba(255, 255, 255, 0.16);
}

.dock-primary:hover {
  background: #ffffff;
  transform: translateY(-1px);
  box-shadow: 0 10px 28px rgba(255, 255, 255, 0.24);
}

.dock-secondary {
  border: 1px solid rgba(255, 255, 255, 0.22);
  background: rgba(255, 255, 255, 0.06);
  color: #f3f4f6;
}

.dock-secondary:hover {
  background: rgba(255, 255, 255, 0.13);
}

.dock-gold {
  border: 0;
  background: linear-gradient(180deg, #fbbf24 0%, #d97706 100%);
  color: #111827;
  box-shadow: 0 8px 24px rgba(245, 158, 11, 0.28);
}

.dock-gold:hover {
  filter: brightness(1.06);
  transform: translateY(-1px);
}

.dock-ghost {
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: transparent;
  color: #d1d5db;
}

.dock-tip {
  font-size: 12px;
  color: #9ca3af;
}

.dock-err {
  margin: 0;
  font-size: 12.5px;
  color: #f87171;
}

/* ==================== Settled Inspection Stage ==================== */

.inspect-stage {
  width: min(1000px, 100%);
  display: grid;
  grid-template-columns: minmax(320px, 430px) 1fr;
  gap: 48px;
  align-items: center;
}

.inspect-card-col {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16px;
}

.inspect-orbit-ring {
  position: absolute;
  top: 50%;
  left: 50%;
  width: 440px;
  height: 440px;
  transform: translate(-50%, -54%);
  color: var(--tier-c);
  pointer-events: none;
  animation: sunburst-spin 36s linear infinite;
}

.inspect-card-halo {
  position: absolute;
  inset: -44px;
  pointer-events: none;
  filter: blur(26px);
}

.inspect-card-wrap {
  position: relative;
  z-index: 2;
  width: min(396px, 100%);
  filter: drop-shadow(0 30px 58px rgba(0, 0, 0, 0.78));
}

.inspect-floor-glow {
  position: relative;
  z-index: 1;
  width: 280px;
  height: 18px;
  margin-top: -6px;
  border-radius: 50%;
  background: radial-gradient(ellipse, var(--tier-glow), transparent 72%);
  filter: blur(8px);
}

.inspect-hint {
  position: relative;
  z-index: 2;
  font-size: 12px;
  color: #9ca3af;
}

.inspect-meta-col {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.im-badges {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.im-tier {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 800;
  padding: 4px 12px;
  border-radius: 7px;
  border: 1px solid;
  background: rgba(255, 255, 255, 0.05);
  box-shadow: 0 0 18px var(--tier-soft);
}

.im-stars {
  letter-spacing: 0.08em;
}

.im-tag {
  font-size: 11.5px;
  padding: 4px 10px;
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.07);
  color: #d1d5db;
}

.im-tag.is-rare {
  background: rgba(245, 158, 11, 0.18);
  color: #fde68a;
  border: 1px solid rgba(245, 158, 11, 0.35);
}

.im-title {
  margin: 0;
  font-size: 29px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: #f9fafb;
}

.im-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.im-cell {
  padding: 13px 15px;
  border-radius: 11px;
  background: rgba(255, 255, 255, 0.045);
  border: 1px solid rgba(255, 255, 255, 0.09);
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.im-cell span {
  font-size: 11.5px;
  color: #9ca3af;
}

.im-cell strong {
  font-size: 14px;
  color: #f9fafb;
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.im-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 6px;
}

/* ==================== 5-Pack Interactive Flip Table ==================== */

.batch-theater {
  width: min(1180px, 100%);
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.bt-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  gap: 12px;
  flex-wrap: wrap;
}

.bt-eyebrow {
  display: block;
  font-size: 10.5px;
  letter-spacing: 0.2em;
  color: #fcd34d;
  margin-bottom: 4px;
}

.bt-head h2 {
  margin: 0;
  font-size: 22px;
  font-weight: 800;
}

.bt-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}

.bt-fan {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 16px;
}

.bt-slot {
  perspective: 1100px;
  height: 248px;
  cursor: pointer;
}

.bt-flip {
  position: relative;
  width: 100%;
  height: 100%;
  transform-style: preserve-3d;
  transition: transform 0.62s cubic-bezier(0.22, 1, 0.36, 1);
}

.bt-flip.is-flipped {
  transform: rotateY(180deg);
}

.bt-face {
  position: absolute;
  inset: 0;
  backface-visibility: hidden;
  border-radius: 14px;
  border: 1px solid rgba(255, 255, 255, 0.14);
}

.bt-back {
  background: radial-gradient(circle at 50% 35%, #252b3b, #10141e 80%);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  transition: border-color 0.18s ease, transform 0.18s ease, box-shadow 0.18s ease;
}

.bt-back-frame {
  position: absolute;
  inset: 9px;
  border-radius: 9px;
  border: 1px solid rgba(245, 158, 11, 0.26);
  pointer-events: none;
}

.bt-back:hover {
  border-color: rgba(245, 158, 11, 0.65);
  box-shadow: 0 12px 30px rgba(245, 158, 11, 0.18);
  transform: translateY(-4px);
}

.bt-num {
  font-size: 22px;
  font-weight: 800;
  color: rgba(253, 224, 71, 0.8);
}

.bt-crest-mini {
  font-size: 16px;
  color: rgba(245, 158, 11, 0.55);
}

.bt-back strong {
  font-size: 12px;
  letter-spacing: 0.08em;
  color: #d1d5db;
}

.bt-front {
  transform: rotateY(180deg);
  background: linear-gradient(180deg, #161b26 0%, #0f131b 100%);
  border-color: color-mix(in srgb, var(--slot-c) 62%, rgba(255, 255, 255, 0.14));
  box-shadow: 0 14px 32px -12px color-mix(in srgb, var(--slot-c) 45%, transparent);
  padding: 10px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
}

.bt-card-mini {
  width: 100%;
}

.bt-info {
  display: flex;
  flex-direction: column;
  gap: 3px;
  font-size: 11.5px;
}

.bt-info-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 4px;
}

.bt-tier {
  font-weight: 800;
}

.bt-info code {
  color: #e5e7eb;
}

.bt-info small {
  color: #9ca3af;
}

/* ==================== Bottom Session Strip ==================== */

.theater-foot {
  position: relative;
  z-index: 12;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 28px;
  border-top: 1px solid rgba(255, 255, 255, 0.07);
  background: rgba(8, 10, 15, 0.72);
  backdrop-filter: blur(12px);
  overflow-x: auto;
}

.tf-label {
  flex: none;
  font-size: 12px;
  color: #9ca3af;
}

.tf-list {
  display: flex;
  gap: 8px;
}

.tf-chip {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 29px;
  padding: 0 10px;
  border-radius: 7px;
  border: 1px solid rgba(255, 255, 255, 0.11);
  background: rgba(255, 255, 255, 0.045);
  color: #e5e7eb;
  font-size: 11.5px;
  cursor: pointer;
}

.tf-chip:hover,
.tf-chip.is-active {
  border-color: rgba(245, 158, 11, 0.58);
  background: rgba(245, 158, 11, 0.12);
}

@media (max-width: 960px) {
  .studio-frame {
    display: none;
  }
  .inspect-stage {
    grid-template-columns: 1fr;
    gap: 24px;
  }
  .bt-fan {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (prefers-reduced-motion: reduce) {
  .foil-pack-shell.is-idle,
  .pack-foil-sweep,
  .pr-ring.outer,
  .stage-sunburst,
  .inspect-orbit-ring,
  .reveal-shockwave {
    animation: none !important;
  }
}
</style>
