<template>
  <BaseDialog
    :show="show && !!card"
    :title="claimed ? t('rewardCards.claimed') : t('rewardCards.received')"
    width="narrow"
    :show-close-button="!busy"
    :close-on-escape="!busy"
    @close="emit('close')"
  >
    <div v-if="card" class="relative py-3 text-center">
      <div class="stage">
        <div class="packet relative aspect-[1.586/1]" :class="{ opened: claimed, instant: skip, busy }">
          <div class="sleeve absolute inset-0 flex flex-col items-center justify-center gap-3" :aria-hidden="!!claimed">
            <span class="seal grid h-14 w-14 place-items-center rounded-full">
              <Icon name="gift" size="lg" />
            </span>
            <strong class="max-w-[85%] truncate text-lg">{{ card.title }}</strong>
            <span class="font-mono text-sm tracking-wider">{{ cardBalance(card).total.toLocaleString() }} {{ t('rewardCards.etoken.unit') }}</span>
          </div>
          <div class="reveal absolute inset-0" :aria-hidden="!claimed">
            <RewardCardHolographic v-if="claimed" :card="claimed" />
          </div>
        </div>
      </div>
      <canvas ref="canvas" aria-hidden="true" class="pointer-events-none absolute inset-0 h-full w-full" width="800" height="550" />
      <p class="mt-5 break-words text-sm text-gray-600 dark:text-dark-300">
        {{ t('rewardCards.models') }} · {{ card.model_patterns.join(', ') }}
      </p>
      <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
        {{ t('rewardCards.costCap.used', { amount: formatCostAmount(card.used_covered_cost) }) }}
        /
        <span v-if="card.max_covered_cost != null">{{ formatCostAmount(card.max_covered_cost) }}</span>
        <span v-else>{{ t('rewardCards.costCap.unlimited') }}</span>
      </p>
      <p v-if="card.expires_at" class="mt-1 text-xs text-gray-500 dark:text-dark-400">
        {{ t('rewardCards.expiry', { date: formatDateTime(card.expires_at) }) }}
      </p>
      <p v-if="claimed" class="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-left text-xs text-amber-800 dark:border-amber-800/60 dark:bg-amber-950/40 dark:text-amber-200">
        {{ t('rewardCards.claimedSealedHint') }}
      </p>
      <ETokenGuide mode="compact" class="mt-3 text-left" />
      <p v-if="error" class="mt-3 text-sm text-red-600 dark:text-red-400" role="alert">{{ error }}</p>
      <label v-if="!claimed && motion !== 'reduce'" class="mt-4 inline-flex items-center gap-2 text-xs text-gray-500 dark:text-dark-400">
        <input v-model="skip" type="checkbox" /> {{ t('rewardCards.skip') }}
      </label>
    </div>
    <template #footer>
      <button v-if="claimed" class="btn btn-primary w-full" @click="save">{{ t('rewardCards.save') }}</button>
      <template v-else>
        <button class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ t('rewardCards.later') }}</button>
        <button class="btn btn-primary" :disabled="busy || !claimable" @click="unseal">
          {{ busy ? t('rewardCards.claiming') : !claimable ? t('rewardCards.unavailable') : error ? t('rewardCards.claimRetry') : t('rewardCards.claim') }}
        </button>
      </template>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onUnmounted, ref, watch } from 'vue'
import { usePreferredReducedMotion } from '@vueuse/core'
import type { ModelTokenCard } from '@/api/rewardCards'
import { cardBalance, cardStatus, useCardClock, useRewardCardsStore } from '@/stores/rewardCards'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'
import { formatCostAmount } from '@/utils/rewardCard'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import ETokenGuide from './ETokenGuide.vue'
import RewardCardHolographic from './RewardCardHolographic.vue'

const { t } = useI18n()
const props = defineProps<{ show: boolean; card: ModelTokenCard | null }>()
const emit = defineEmits<{
  close: []
  claimed: [card: ModelTokenCard]
  saved: [card: ModelTokenCard]
}>()
const store = useRewardCardsStore()
const now = useCardClock()
const motion = usePreferredReducedMotion()
const skip = ref(false)
const busy = ref(false)
const error = ref('')
const claimed = ref<ModelTokenCard | null>(null)
const claimable = computed(() => props.card && cardStatus(props.card, now.value) === 'pending_claim')
const canvas = ref<HTMLCanvasElement>()
let frame = 0
let generation = 0

function reset() {
  generation++
  if (frame) cancelAnimationFrame(frame)
  claimed.value = null
  busy.value = false
  skip.value = false
  error.value = ''
}
watch([() => props.show, () => props.card?.id], reset)
onUnmounted(reset)

async function unseal() {
  if (!props.show || !props.card || !claimable.value || busy.value || claimed.value) return
  const current = generation
  busy.value = true
  error.value = ''
  try {
    const card = await store.claimCard(props.card.id)
    if (current !== generation) return
    claimed.value = card
    emit('claimed', card)
  } catch (err) {
    if (current === generation) error.value = extractApiErrorMessage(err, t('rewardCards.claimError'))
    return
  } finally {
    if (current === generation) busy.value = false
  }
  if (!skip.value && motion.value !== 'reduce') celebrate()
}

function save() {
  if (claimed.value) emit('saved', claimed.value)
  emit('close')
}

function celebrate() {
  const ctx = canvas.value?.getContext('2d')
  if (!ctx) return
  const sparks = Array.from({ length: 60 }, () => ({
    x: (Math.random() - 0.5) * 1100,
    y: Math.random() * 650 + 60,
    size: 3 + Math.random() * 7
  }))
  const colors = ['#ffda87', '#7afaff', '#ffa9d6', '#ffffff']
  const start = performance.now() + 280
  function draw(time: number) {
    if (!ctx) return
    ctx.clearRect(0, 0, 800, 550)
    const t = (time - start) / 1150
    if (t >= 1 || motion.value === 'reduce') return
    if (t >= 0) {
      ctx.globalAlpha = 1 - t * t
      sparks.forEach(({ x, y, size }, i) => {
        ctx.fillStyle = colors[i % colors.length]
        ctx.fillRect(400 + x * t, 250 - y * t + 530 * t * t, size, size * Math.cos(t * 14 + i))
      })
    }
    frame = requestAnimationFrame(draw)
  }
  frame = requestAnimationFrame(draw)
}
</script>

<style scoped>
.stage { perspective: 1000px; }
.packet {
  transform-style: preserve-3d;
  transition: transform 820ms cubic-bezier(.22,.7,.22,1);
}
.sleeve, .reveal { backface-visibility: hidden; }
.sleeve {
  border-radius: 1.25rem;
  border: 1px solid #bb9053;
  color: #ffe2aa;
  background: linear-gradient(147deg, #ffffff09 49.5%, #c7a16466 50%, transparent 50.5%) left top / 50% 85% no-repeat,
    linear-gradient(-147deg, #ffffff09 49.5%, #c7a16466 50%, transparent 50.5%) right top / 50% 85% no-repeat,
    repeating-linear-gradient(40deg, transparent 0 4px, #ffffff04 4px 5px), #171923;
  box-shadow: inset 0 0 0 6px #171923, inset 0 0 0 7px #c7a16455;
}
.seal {
  background: linear-gradient(135deg, #fff2c2, #ca9043);
  color: #332014;
  outline: 1px dashed #f5d69b;
  outline-offset: 4px;
}
.busy { transform: translateY(-4%) rotateX(8deg); }
.reveal, .opened { transform: rotateY(180deg); }
.instant { transition: none; }
@media (prefers-reduced-motion: reduce) {
  .packet { transition: none; }
  .busy { transform: none; }
}
</style>
