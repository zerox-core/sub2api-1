<template>
  <div ref="surface" class="reward-card aspect-[1.586/1] w-full">
    <article
      class="foil relative h-full w-full overflow-hidden text-white"
      :class="[pattern.material.theme, { archived, compact }]"
      :style="[pattern.cssVars, tilt]"
      :aria-label="card.title"
    >
      <div class="face absolute inset-[1.5px] overflow-hidden">
        <div aria-hidden="true" class="pattern-cut pointer-events-none absolute inset-0" />
        <svg class="engraving absolute" viewBox="-100 -100 200 200" fill="none" stroke="currentColor" aria-hidden="true">
          <ellipse
            v-for="i in 44" :key="i" rx="96" ry="44" stroke-width=".48"
            :transform="`rotate(${i * 180 / 44})`"
          />
          <circle r="37" stroke-dasharray="0.8 2.1" stroke-width="5" />
          <path d="M0 -30 Q3 -3 25 0 Q3 3 0 30 Q-3 3 -25 0 Q-3 -3 0 -30Z" fill="currentColor" />
        </svg>
        <div aria-hidden="true" class="sheen pointer-events-none absolute inset-0" />
        <div v-if="compact" class="compact-face relative flex h-full w-full items-start justify-start">
          <span class="compact-icon grid place-items-center bg-white/92 text-black shadow-md">
            <ModelIcon :model="displayBadge" size="18cqw" />
          </span>
          <span class="compact-seed font-mono">#{{ String(pattern.seed).padStart(3, '0') }}</span>
        </div>
        <div v-else class="details relative flex h-full flex-col justify-between">
          <div class="flex items-center gap-[3cqw]">
            <span class="grid h-[10cqw] w-[10cqw] shrink-0 place-items-center rounded-[3cqw] bg-white/95 text-black">
              <ModelIcon :model="displayBadge" size="6.8cqw" />
            </span>
            <h3 class="min-w-0 flex-1 truncate text-[length:4.7cqw] font-semibold" :title="card.title">
              {{ card.title }}
            </h3>
            <span class="pill inline-flex shrink-0 items-center gap-1 rounded-full border">
              <Icon v-if="status === 'active'" name="bolt" size="xs" />
              {{ status === 'active' ? t('rewardCards.first') : t(cardStatusLabelKey(status)) }}
            </span>
          </div>
          <div class="flex gap-[1.5cqw]" :title="models.join(' · ')">
            <span class="max-w-full truncate rounded-md border border-white/15 bg-black/25 px-[2cqw] py-[0.6cqw] font-mono">
              {{ displayBadge }}
            </span>
          </div>
          <div class="tabular-nums">
            <div class="mb-[1cqw] flex items-center gap-1.5 text-white/80">
              <span>{{ status === 'pending_claim' ? t('rewardCards.credit') : t('rewardCards.remaining') }} · {{ t('rewardCards.etoken.unit') }}</span>
              <ETokenGuide light />
              <span v-if="low" class="text-amber-300">{{ t('rewardCards.low') }}</span>
            </div>
            <div class="flex items-baseline gap-[2cqw] whitespace-nowrap leading-none">
              <strong class="tracking-tight" :style="{ fontSize: numberSize }">
                {{ balance.remaining.toLocaleString() }}
              </strong>
              <span class="text-white/75">/ {{ balance.total.toLocaleString() }}</span>
            </div>
            <div
              role="progressbar" :aria-label="t('rewardCards.remaining')" :aria-valuenow="balance.remaining"
              :aria-valuemax="balance.total" aria-valuemin="0"
              class="mt-[3cqw] h-[1.4cqw] overflow-hidden rounded-full bg-white/20"
            >
              <div class="fill h-full rounded-full" :class="{ low }" :style="{ width: balance.percent + '%' }" />
            </div>
            <div v-if="showCostCap" class="mt-[1.5cqw] flex flex-wrap items-center gap-1 text-[length:2.55cqw] text-white/75">
              <span>{{ t('rewardCards.costCap.used', { amount: formatCostAmount(costCap.used) }) }}</span>
              <template v-if="costCap.unlimited">
                <span>/ {{ t('rewardCards.costCap.unlimited') }}</span>
              </template>
              <template v-else>
                <span>/ {{ formatCostAmount(costCap.max) }}</span>
                <span>({{ t('rewardCards.costCap.remaining', { amount: formatCostAmount(costCap.remaining) }) }})</span>
              </template>
            </div>
          </div>
          <footer class="flex items-center justify-between gap-2 text-white/85">
            <span class="flex items-center gap-1" :title="formatDateTime(card.expires_at)">
              <Icon name="clock" size="xs" /> {{ expiry }}
            </span>
            <span class="truncate font-mono tracking-[0.12em] opacity-85" :title="cardSerial">
              {{ cardSerial }}
            </span>
          </footer>
        </div>
        <span v-if="archived" aria-hidden="true" class="stamp absolute">
          {{ t(cardStatusLabelKey(status)) }}
        </span>
      </div>
    </article>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import { useMouseInElement, usePreferredReducedMotion } from '@vueuse/core'
import type { ModelTokenCard } from '@/api/rewardCards'
import { cardBalance, cardCostCap, cardStatus, cardStatusLabelKey, useCardClock } from '@/stores/rewardCards'
import ModelIcon from '@/components/common/ModelIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import ETokenGuide from './ETokenGuide.vue'
import { formatDateTime } from '@/utils/format'
import { deriveCardPattern } from './cardPatterns'
import { formatCostAmount } from '@/utils/rewardCard'

const { t } = useI18n()
const props = defineProps<{ card: ModelTokenCard; compact?: boolean; showCostCap?: boolean }>()
const now = useCardClock()
const pattern = computed(() =>
  deriveCardPattern({
    cardCode: props.card.card_code,
    id: props.card.id,
    skuCode: props.card.sku_code,
    theme: props.card.theme,
  }),
)
const models = computed(() => props.card.model_patterns?.length ? props.card.model_patterns : [t('rewardCards.allModels')])
const displayBadge = computed(() => props.card.display_label?.trim() || models.value[0])
const cardSerial = computed(() => {
  if (props.card.card_code?.trim()) return props.card.card_code.trim()
  const d = props.card.created_at ? new Date(props.card.created_at) : new Date()
  const ym = String(d.getUTCFullYear()).slice(-2) + String(d.getUTCMonth() + 1).padStart(2, '0')
  return props.card.id ? `RC-${ym}-${String(props.card.id).padStart(6, '0')}` : `RC-${ym}-XXXXXX`
})
const balance = computed(() => cardBalance(props.card))
const costCap = computed(() => cardCostCap(props.card))
const numberSize = computed(() => {
  const digits = balance.value.total.toLocaleString().length
  return digits > 15 ? '4.1cqw' : digits > 10 ? '6cqw' : '8.6cqw'
})
const status = computed(() => cardStatus(props.card, now.value))
const archived = computed(() => status.value !== 'active' && status.value !== 'pending_claim' && status.value !== 'sealed' && status.value !== 'listed')
const low = computed(() => status.value === 'active' && balance.value.percent < 15)
const expiry = computed(() => {
  if (!props.card.expires_at) return t('rewardCards.noExpiry')
  const seconds = Math.ceil((Date.parse(props.card.expires_at) - now.value) / 1000)
  if (seconds <= 0 || status.value === 'expired') return t('rewardCards.status.expired')
  if (archived.value) return new Date(props.card.expires_at).toLocaleDateString()
  if (seconds >= 86400) return t('rewardCards.daysLeft', { days: Math.floor(seconds / 86400), hours: Math.floor(seconds / 3600) % 24 })
  const time = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
  return t('rewardCards.timeLeft', { time: time.map(n => String(n).padStart(2, '0')).join(':') })
})

const surface = ref<HTMLElement>()
const reducedMotion = usePreferredReducedMotion()
const { elementX, elementY, elementWidth, elementHeight, isOutside } = useMouseInElement(surface, {
  resetOnTouchEnds: true
})
const tilt = computed(() => {
  if (archived.value || reducedMotion.value === 'reduce' || isOutside.value ||
      !elementWidth.value || !elementHeight.value) return {}
  if (typeof window !== 'undefined' && window.matchMedia?.('(pointer: coarse)').matches) return {}
  const x = elementX.value / elementWidth.value
  const y = elementY.value / elementHeight.value
  return {
    '--rx': `${(0.5 - y) * 3.5}deg`,
    '--ry': `${(x - 0.5) * 4}deg`,
    '--x': `${x * 100}%`,
    '--y': `${y * 100}%`
  }
})
</script>

<style scoped>
.reward-card {
  container-type: inline-size;
}
.foil {
  --base: #111116;
  --glow: #71491f;
  --metal: #ffda87;
  --edge: #fff6ce;
  border-radius: 5.5cqw;
  background: linear-gradient(
    135deg,
    color-mix(in srgb, var(--metal) 52%, transparent) 0%,
    rgba(255, 255, 255, 0.14) 38%,
    rgba(255, 255, 255, 0.05) 68%,
    color-mix(in srgb, var(--edge) 38%, transparent) 100%
  );
  box-shadow: 0 2.4cqw 4.2cqw -2.4cqw #02061799;
  transform: perspective(1100px) rotateX(var(--rx, 0deg)) rotateY(var(--ry, 0deg));
  transition: transform 220ms cubic-bezier(0.22, 1, 0.36, 1);
}
.holo-prism {
  --base: #181336;
  --glow: #7143ac;
  --metal: #ffbee9;
  --edge: #86ffef;
}
.cyber-cyan {
  --base: #031b2c;
  --glow: #006974;
  --metal: #73fffa;
  --edge: #80b4ff;
}
.emerald-jade {
  --base: #051c16;
  --glow: #0f6e52;
  --metal: #6ef7c8;
  --edge: #d9ff8f;
}
.crimson-velvet {
  --base: #1f080f;
  --glow: #9a1c3b;
  --metal: #ff9eb5;
  --edge: #ffd27d;
}
.royal-sapphire {
  --base: #07122c;
  --glow: #1e4ed8;
  --metal: #93c5fd;
  --edge: #e0f2fe;
}
.rose-titanium {
  --base: #1d1218;
  --glow: #9c4b68;
  --metal: #f6c1cf;
  --edge: #ffe8d6;
}
.titanium-silver {
  --base: #14161c;
  --glow: #4b5563;
  --metal: #e2e8f0;
  --edge: #ffffff;
}
.amber-sunset {
  --base: #1f1006;
  --glow: #c2410c;
  --metal: #fdba74;
  --edge: #fef08a;
}
.aurora-nebula {
  --base: #0c0a24;
  --glow: #0d9488;
  --metal: #5eead4;
  --edge: #c084fc;
}
.aurora-nebula .face {
  background: radial-gradient(ellipse at 92% 24%, #0d9488cc, transparent 58%),
    radial-gradient(ellipse at 14% 88%, #7c3aed99, transparent 55%),
    repeating-linear-gradient(118deg, transparent 0 3px, #ffffff06 3px 4px), var(--base);
}
.titanium-silver .face {
  background: radial-gradient(ellipse at 86% 24%, #94a3b859, transparent 60%),
    repeating-linear-gradient(90deg, transparent 0 2px, #ffffff05 2px 3px), var(--base);
}
.face {
  isolation: isolate;
  border-radius: 5.2cqw;
  background: radial-gradient(ellipse at 95% 32%, var(--glow), transparent 62%),
    repeating-linear-gradient(118deg, transparent 0 3px, #ffffff06 3px 4px), var(--base);
}
.pattern-cut {
  background-image: var(--pat-layer);
  background-size: var(--pat-scale, 180% 180%);
  background-position: var(--pat-x, 50%) var(--pat-y, 50%);
  opacity: 0.72;
  filter: saturate(1.18);
  transform: scale(1.06);
}
.compact-face {
  padding: 9cqw;
}
.compact-icon {
  width: 28cqw;
  height: 28cqw;
  border-radius: 8cqw;
}
.compact-seed {
  position: absolute;
  right: 8cqw;
  bottom: 8cqw;
  font-size: 11cqw;
  font-weight: 700;
  line-height: 1;
  padding: 2.5cqw 5cqw;
  border-radius: 4cqw;
  color: #f8fafc;
  background: rgba(2, 6, 23, 0.72);
  border: 1px solid rgba(255, 255, 255, 0.25);
  letter-spacing: 0.04em;
}
.compact .engraving {
  width: 110%;
  top: -32%;
  right: -28%;
  opacity: 0.38;
}
.compact.foil {
  animation: none;
  box-shadow: 0 4px 14px -6px rgba(2, 6, 23, 0.75);
}
.engraving {
  width: 76%;
  top: -22%;
  right: -19%;
  opacity: 0.48;
  color: var(--metal);
}
.sheen {
  background: radial-gradient(circle at var(--x, 75%) var(--y, 12%), #fff6, transparent 40%),
    linear-gradient(119deg, transparent 32%, var(--edge), #7760ed, var(--metal), transparent 65%);
  background-size: 100% 100%, 215% 100%;
  background-position: center, var(--x, 14%) center;
  mix-blend-mode: soft-light;
  opacity: 0.14;
}
.details {
  padding: 5cqw 6cqw;
  font-size: clamp(10px, 3.25cqw, 15px);
  line-height: 1.35;
  text-shadow: 0 1px 4px #0006;
}
.pill {
  background: #0005;
  padding: 0.9cqw 2cqw;
  color: var(--metal);
  border-color: currentColor;
}
.fill {
  background: linear-gradient(90deg, var(--metal), var(--edge));
  transition: width 400ms ease-out;
}
.low {
  background: #fbbf24;
  animation: reward-pulse 1.5s ease-in-out infinite alternate;
}
.archived {
  filter: grayscale(1);
  animation: none;
}
.stamp {
  top: 34%;
  right: 7%;
  transform: rotate(-14deg);
  border: 4px double currentColor;
  border-radius: 1.5cqw;
  padding: 0.5cqw 2cqw;
  color: #fff;
  background: #151515bf;
  font-size: 5cqw;
  letter-spacing: 0.13em;
  font-weight: 800;
}
@keyframes reward-orbit {
  to { --reward-angle: 395deg; }
}
@keyframes reward-pulse {
  to { opacity: 0.5; }
}
@media (prefers-reduced-motion: reduce) {
  .foil, .fill { animation: none; transition: none; transform: none; }
}
</style>
