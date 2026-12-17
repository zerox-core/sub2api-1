import type { RewardCardTheme } from '@/api/rewardCards'

export interface MaterialPack {
  id: string
  theme: RewardCardTheme
  name: string
  swatch: string
  base: string
  glow: string
  metal: string
  edge: string
  patternCss: string
}

export const MATERIAL_PACKS: MaterialPack[] = [
  {
    id: 'holo-prism',
    theme: 'holo-prism',
    name: '全息棱镜',
    swatch: 'linear-gradient(135deg, #c084fc, #f472b6, #5eead4)',
    base: '#181336',
    glow: '#7143ac',
    metal: '#ffbee9',
    edge: '#86ffef',
    patternCss:
      'radial-gradient(circle at 22% 28%, rgba(244,114,182,0.55) 0%, transparent 40%),' +
      'radial-gradient(circle at 78% 72%, rgba(94,234,212,0.52) 0%, transparent 44%),' +
      'conic-gradient(from 45deg at 50% 50%, rgba(192,132,252,0.35), rgba(56,189,248,0.22), rgba(244,114,182,0.35), rgba(192,132,252,0.35))',
  },
  {
    id: 'obsidian-gold',
    theme: 'obsidian-gold',
    name: '黑金拉丝',
    swatch: 'linear-gradient(135deg, #1e1b18, #d97706, #fef08a)',
    base: '#111116',
    glow: '#784819',
    metal: '#ffda87',
    edge: '#fff6ce',
    patternCss:
      'radial-gradient(ellipse at 25% 30%, rgba(251,191,36,0.45) 0%, transparent 48%),' +
      'radial-gradient(ellipse at 80% 75%, rgba(180,83,9,0.5) 0%, transparent 50%),' +
      'repeating-linear-gradient(115deg, rgba(255,218,135,0.08) 0 4px, transparent 4px 12px)',
  },
  {
    id: 'cyber-circuit',
    theme: 'cyber-cyan',
    name: '赛博电路',
    swatch: 'linear-gradient(135deg, #0ea5e9, #06b6d4, #6366f1)',
    base: '#031b2c',
    glow: '#006974',
    metal: '#73fffa',
    edge: '#80b4ff',
    patternCss:
      'radial-gradient(circle at 30% 65%, rgba(6,182,212,0.58) 0%, transparent 45%),' +
      'radial-gradient(circle at 75% 22%, rgba(99,102,241,0.48) 0%, transparent 42%),' +
      'repeating-linear-gradient(0deg, rgba(115,255,250,0.08) 0 1px, transparent 1px 16px),' +
      'repeating-linear-gradient(90deg, rgba(128,180,255,0.07) 0 1px, transparent 1px 16px)',
  },
  {
    id: 'aurora-nebula',
    theme: 'aurora-nebula',
    name: '极光星云',
    swatch: 'linear-gradient(135deg, #14b8a6, #6366f1, #c084fc)',
    base: '#0c0a24',
    glow: '#0d9488',
    metal: '#5eead4',
    edge: '#c084fc',
    patternCss:
      'radial-gradient(ellipse at 20% 70%, rgba(16,185,129,0.58) 0%, transparent 48%),' +
      'radial-gradient(ellipse at 75% 28%, rgba(139,92,246,0.56) 0%, transparent 48%),' +
      'radial-gradient(circle at 50% 50%, rgba(56,189,248,0.28) 0%, transparent 55%)',
  },
  {
    id: 'crimson-magma',
    theme: 'crimson-velvet',
    name: '绯红熔岩',
    swatch: 'linear-gradient(135deg, #e11d48, #f97316, #fde047)',
    base: '#1f080f',
    glow: '#9a1c3b',
    metal: '#ff9eb5',
    edge: '#ffd27d',
    patternCss:
      'radial-gradient(ellipse at 28% 35%, rgba(244,63,94,0.6) 0%, transparent 46%),' +
      'radial-gradient(ellipse at 76% 68%, rgba(249,115,22,0.55) 0%, transparent 46%),' +
      'linear-gradient(135deg, rgba(253,224,71,0.16) 0%, transparent 45%, rgba(154,28,59,0.3) 100%)',
  },
  {
    id: 'emerald-jade',
    theme: 'emerald-jade',
    name: '翡翠琉璃',
    swatch: 'linear-gradient(135deg, #059669, #34d399, #bef264)',
    base: '#051c16',
    glow: '#0f6e52',
    metal: '#6ef7c8',
    edge: '#d9ff8f',
    patternCss:
      'radial-gradient(ellipse at 72% 28%, rgba(52,211,153,0.55) 0%, transparent 46%),' +
      'radial-gradient(ellipse at 24% 76%, rgba(190,242,100,0.35) 0%, transparent 44%),' +
      'repeating-linear-gradient(128deg, rgba(110,247,200,0.08) 0 6px, transparent 6px 18px)',
  },
  {
    id: 'rose-titanium',
    theme: 'rose-titanium',
    name: '玫瑰钛金',
    swatch: 'linear-gradient(135deg, #be185d, #f9a8d4, #fed7aa)',
    base: '#1d1218',
    glow: '#9c4b68',
    metal: '#f6c1cf',
    edge: '#ffe8d6',
    patternCss:
      'radial-gradient(ellipse at 22% 28%, rgba(249,168,212,0.52) 0%, transparent 46%),' +
      'radial-gradient(ellipse at 78% 72%, rgba(254,215,170,0.44) 0%, transparent 48%),' +
      'repeating-linear-gradient(108deg, rgba(255,232,214,0.07) 0 3px, transparent 3px 10px)',
  },
  {
    id: 'royal-sapphire',
    theme: 'royal-sapphire',
    name: '皇家蓝宝',
    swatch: 'linear-gradient(135deg, #1d4ed8, #3b82f6, #bae6fd)',
    base: '#07122c',
    glow: '#1e4ed8',
    metal: '#93c5fd',
    edge: '#e0f2fe',
    patternCss:
      'radial-gradient(circle at 75% 30%, rgba(59,130,246,0.58) 0%, transparent 46%),' +
      'radial-gradient(circle at 25% 78%, rgba(186,230,253,0.34) 0%, transparent 44%),' +
      'linear-gradient(155deg, rgba(147,197,253,0.18) 0%, transparent 50%, rgba(30,64,175,0.28) 100%)',
  },
]

const PACK_BY_THEME = new Map<string, MaterialPack>(
  MATERIAL_PACKS.map((p) => [p.theme, p]),
)

export function hashCardKey(input: string): number {
  let hash = 2166136261
  for (let i = 0; i < input.length; i++) {
    hash ^= input.charCodeAt(i)
    hash = Math.imul(hash, 16777619)
  }
  return hash >>> 0
}

export interface DerivedCardPattern {
  material: MaterialPack
  seed: number
  seedLabel: string
  bgPosX: number
  bgPosY: number
  scale: number
  angle: number
  cssVars: Record<string, string>
}

export function deriveCardPattern(input: {
  cardCode?: string
  id?: number
  skuCode?: string
  theme?: string
}): DerivedCardPattern {
  const key = `${input.cardCode || ''}|${input.id || 0}|${input.skuCode || ''}`
  const h1 = hashCardKey(key)
  const h2 = hashCardKey(`pat:${key}`)
  const seed = h1 % 1000
  const seedLabel = `模板 #${String(seed).padStart(3, '0')}`

  // If the card explicitly has a non-default theme, keep it;
  // otherwise deterministically diversify across all material packs so shelves aren't all obsidian-gold.
  let material: MaterialPack
  if (input.theme && input.theme !== 'obsidian-gold' && PACK_BY_THEME.has(input.theme)) {
    material = PACK_BY_THEME.get(input.theme)!
  } else {
    material = MATERIAL_PACKS[h2 % MATERIAL_PACKS.length] ?? MATERIAL_PACKS[0]
  }

  const bgPosX = h1 % 101
  const bgPosY = (h1 >>> 8) % 101
  const scale = 145 + ((h2 >>> 6) % 75) // 145%..219%
  const angle = (h2 >>> 14) % 360

  return {
    material,
    seed,
    seedLabel,
    bgPosX,
    bgPosY,
    scale,
    angle,
    cssVars: {
      '--base': material.base,
      '--glow': material.glow,
      '--metal': material.metal,
      '--edge': material.edge,
      '--pat-layer': material.patternCss,
      '--pat-x': `${bgPosX}%`,
      '--pat-y': `${bgPosY}%`,
      '--pat-scale': `${scale}% ${scale}%`,
      '--pat-angle': `${angle}deg`,
    },
  }
}

export type CardIdKind = 'numeric' | 'alpha' | 'chinese' | 'mixed'

export interface CardIdClassification {
  kind: CardIdKind
  kindLabel: string
  badges: string[]
}

const RE_NUMERIC = /^\d+$/
const RE_ALPHA = /^[A-Za-z]+$/
const RE_CHINESE = /^[\u4e00-\u9fff]+$/

function isSequentialDigits(s: string): boolean {
  if (s.length < 3 || !RE_NUMERIC.test(s)) return false
  let asc = true
  let desc = true
  for (let i = 1; i < s.length; i++) {
    const diff = s.charCodeAt(i) - s.charCodeAt(i - 1)
    if (diff !== 1) asc = false
    if (diff !== -1) desc = false
  }
  return asc || desc
}

function isRepeatedDigits(s: string): boolean {
  if (s.length < 3 || !RE_NUMERIC.test(s)) return false
  return new Set(s.split('')).size === 1
}

export function classifyCardId(raw: string | undefined | null): CardIdClassification {
  const s = (raw || '').trim()
  if (!s) {
    return { kind: 'mixed', kindLabel: '混合', badges: [] }
  }
  let kind: CardIdKind = 'mixed'
  let kindLabel = '混合'
  if (RE_NUMERIC.test(s)) {
    kind = 'numeric'
    kindLabel = '纯数字'
  } else if (RE_ALPHA.test(s)) {
    kind = 'alpha'
    kindLabel = '纯英文'
  } else if (RE_CHINESE.test(s)) {
    kind = 'chinese'
    kindLabel = '中文'
  }

  const badges: string[] = []
  if ([...s].length <= 4) badges.push('短号')
  if (isRepeatedDigits(s)) badges.push('豹子号')
  else if (isSequentialDigits(s)) badges.push('连号')

  return { kind, kindLabel, badges }
}
