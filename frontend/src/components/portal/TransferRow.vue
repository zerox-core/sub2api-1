<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import { useRouter } from 'vue-router'
import { usePreferredReducedMotion } from '@vueuse/core'
import { usePreviewStore, type Transfer, series, number, stamp, type Card } from '@/mock/store'
import type { ModelTokenCard, RewardCardTheme } from '@/api/rewardCards'
import type { CardTransfer } from '@/api/portalEcosystem'
import { usePortalSocial } from '@/composables/usePortalSocial'
import { person } from '@/mock/community'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import Icon from '@/components/icons/Icon.vue'

const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const social = usePortalSocial()
const router = useRouter()
const props = defineProps<{ item?: Transfer; realItem?: CardTransfer }>()
const motion = usePreferredReducedMotion()

const mine = computed(() => {
  if (props.realItem) return props.realItem.from_user_id === social.myUserId.value
  return props.item ? props.item.from === p.user.id : false
})

const peerName = computed(() => {
  if (props.realItem) {
    return mine.value
      ? props.realItem.to_name || `用户 #${props.realItem.to_user_id}`
      : props.realItem.from_name || `用户 #${props.realItem.from_user_id}`
  }
  if (!props.item) return '好友'
  return person(mine.value ? props.item.to : props.item.from)?.name ?? '好友'
})

const transferState = computed<'pending' | 'accepted' | 'revoked' | 'rejected' | 'expired'>(() => {
  const s = props.realItem ? props.realItem.status : props.item?.state
  if (s === 'accepted' || s === 'revoked' || s === 'rejected' || s === 'expired') return s
  return 'pending'
})

const transferNote = computed(() =>
  props.realItem ? props.realItem.note : props.item?.note ?? '',
)

const transferExpiresMs = computed(() => {
  if (props.realItem) return Date.parse(props.realItem.expires_at) || Date.now()
  return props.item?.expires ?? Date.now()
})

const cardCount = computed(() =>
  props.realItem ? props.realItem.card_ids.length : props.item?.cards.length ?? 0,
)

const primaryCard = computed(() => props.item?.cards[0])
const primaryRealCard = computed<ModelTokenCard | null>(() => {
  if (!props.realItem) return null
  const firstId = props.realItem.card_ids[0]
  if (!firstId) return null
  const found = social.cardById.value.get(firstId)
  if (found) return found
  return {
    id: firstId,
    user_id: props.realItem.to_user_id,
    title: `奖励卡 #${firstId}`,
    display_label: 'ZeroX Core',
    card_code: `CARD-${firstId}`,
    theme: 'obsidian-gold',
    model_patterns: ['*'],
    platforms: [],
    priority: 10,
    status: 'active',
    total_units: 0,
    used_units: 0,
    reserved_units: 0,
    expires_at: null,
    created_at: props.realItem.created_at,
  }
})

const primaryTitle = computed(() => {
  if (primaryRealCard.value) return primaryRealCard.value.title
  return primaryCard.value ? series[primaryCard.value.sku].name : '奖励卡'
})

const primaryQuotaText = computed(() => {
  if (primaryRealCard.value) {
    const units = primaryRealCard.value.total_units
    return units > 0 ? `${number(Math.round(units / 10))} eToken` : `共 ${cardCount.value} 张奖励卡`
  }
  if (!primaryCard.value) return ''
  return series[primaryCard.value.sku].units
    ? number(series[primaryCard.value.sku].units) + ' eToken'
    : '7日消费重置卡'
})

const primaryCode = computed(() => {
  if (primaryRealCard.value) return primaryRealCard.value.card_code || `#${primaryRealCard.value.id}`
  return primaryCard.value?.code ?? ''
})

const inlineStageRef = ref<HTMLElement | null>(null)
const modalCardRef = ref<HTMLElement | null>(null)
const ceremonyDialogRef = ref<HTMLDialogElement | null>(null)

const unsealing = ref(false)
const inlineCanvas = ref<HTMLCanvasElement>()
const modalCanvas = ref<HTMLCanvasElement>()
let frame = 0

// FLIP Shared-Element Center Stage State
const zoomed = ref(false)
const closing = ref(false)
const backdropVisible = ref(false)
const flipTransform = ref('')
const flipAnimated = ref(false)

const themesBySku: RewardCardTheme[] = ['obsidian-gold', 'cyber-cyan', 'obsidian-gold', 'holo-prism']
const modelPatternsBySku: string[][] = [
  ['claude-sonnet-*'],
  ['gpt-6.3-*'],
  ['weekly-reset'],
  ['claude-*', 'gpt-*', 'gemini-*'],
]

function toModelTokenCard(card: Card): ModelTokenCard {
  const s = series[card.sku]
  const total = Math.max(s.units, card.left)
  return {
    id: card.id,
    user_id: p.user.id,
    title: s.name,
    display_label: s.displayLabel,
    card_code: card.code,
    theme: themesBySku[card.sku] ?? 'obsidian-gold',
    model_patterns: modelPatternsBySku[card.sku] ?? ['*'],
    platforms: [],
    priority: 10,
    status: 'active',
    total_units: total,
    used_units: 0,
    reserved_units: 0,
    max_covered_cost: card.max_covered_cost ?? null,
    used_covered_cost: card.used_covered_cost ?? 0,
    expires_at: null,
    created_at: new Date().toISOString(),
  }
}

const holoCard = computed(() => {
  if (primaryRealCard.value) return primaryRealCard.value
  return primaryCard.value ? toModelTokenCard(primaryCard.value) : null
})
const isOpened = computed(() => transferState.value === 'accepted')
const isReturned = computed(
  () => transferState.value === 'revoked' || transferState.value === 'rejected' || transferState.value === 'expired',
)

const statusLabel = computed(() => {
  switch (transferState.value) {
    case 'pending':
      return mine.value ? '待对方拆封' : '待你拆封'
    case 'accepted':
      return '已拆封入库'
    case 'revoked':
      return '已手动退还'
    case 'rejected':
      return '已拒收退回'
    case 'expired':
      return '已超时退回'
    default:
      return '待拆封'
  }
})

function computeFlipFromSource(): string {
  const src = inlineStageRef.value?.getBoundingClientRect()
  const dst = modalCardRef.value?.getBoundingClientRect()
  if (!src || !dst || !dst.width || !dst.height) return 'scale(0.88)'
  const srcCx = src.left + src.width / 2
  const srcCy = src.top + src.height / 2
  const dstCx = dst.left + dst.width / 2
  const dstCy = dst.top + dst.height / 2
  const dx = srcCx - dstCx
  const dy = srcCy - dstCy
  const sx = Math.max(0.25, src.width / dst.width)
  const sy = Math.max(0.25, src.height / dst.height)
  return `translate3d(${dx}px, ${dy}px, 0) scale(${sx}, ${sy})`
}

async function openCenterStage() {
  if (zoomed.value || closing.value) return
  zoomed.value = true
  closing.value = false
  backdropVisible.value = false
  flipAnimated.value = false

  await nextTick()

  const dlg = ceremonyDialogRef.value
  if (dlg && !dlg.open) {
    dlg.showModal()
  }

  if (motion.value === 'reduce') {
    flipTransform.value = 'translate3d(0, 0, 0) scale(1)'
    backdropVisible.value = true
    return
  }

  flipTransform.value = computeFlipFromSource()
  void modalCardRef.value?.offsetWidth

  requestAnimationFrame(() => {
    flipAnimated.value = true
    backdropVisible.value = true
    flipTransform.value = 'translate3d(0, 0, 0) scale(1)'
  })
}

function finishCloseDialog() {
  const dlg = ceremonyDialogRef.value
  if (dlg?.open) dlg.close()
  zoomed.value = false
  closing.value = false
  flipAnimated.value = false
  flipTransform.value = ''
}

function closeCenterStage() {
  if (!zoomed.value || closing.value || unsealing.value) return
  if (motion.value === 'reduce') {
    backdropVisible.value = false
    finishCloseDialog()
    return
  }
  closing.value = true
  flipAnimated.value = true
  backdropVisible.value = false
  flipTransform.value = computeFlipFromSource()
  setTimeout(finishCloseDialog, 340)
}

function celebrate(targetCanvas?: HTMLCanvasElement) {
  const el = targetCanvas ?? (zoomed.value ? modalCanvas.value : inlineCanvas.value)
  const ctx = el?.getContext('2d')
  if (!el || !ctx || motion.value === 'reduce') return
  const w = el.width
  const h = el.height
  const sparks = Array.from({ length: 58 }, () => ({
    x: (Math.random() - 0.5) * w * 1.15,
    y: Math.random() * h * 0.95 + 50,
    size: 3 + Math.random() * 6,
  }))
  const colors = ['#ffda87', '#7afaff', '#ffa9d6', '#ffffff']
  const start = performance.now() + 200
  function draw(time: number) {
    if (!ctx) return
    ctx.clearRect(0, 0, w, h)
    const t = (time - start) / 1100
    if (t >= 1) return
    if (t >= 0) {
      ctx.globalAlpha = 1 - t * t
      sparks.forEach(({ x, y, size }, i) => {
        ctx.fillStyle = colors[i % colors.length]
        ctx.fillRect(w / 2 + x * t, h * 0.48 - y * t + h * 0.95 * t * t, size, size * Math.cos(t * 14 + i))
      })
    }
    frame = requestAnimationFrame(draw)
  }
  frame = requestAnimationFrame(draw)
}

async function acceptGift() {
  if (unsealing.value || transferState.value !== 'pending') return
  unsealing.value = true
  if (props.realItem) {
    const ok = await social.respondTransfer(props.realItem.id, 'accepted')
    unsealing.value = false
    if (ok) celebrate()
    return
  }
  if (!props.item) {
    unsealing.value = false
    return
  }
  const itemId = props.item.id
  const count = props.item.cards.length
  setTimeout(() => {
    p.respond(itemId, 'accepted')
    unsealing.value = false
    celebrate()
    p.notify(`已拆封接收 ${peerName.value} 赠送的 ${count} 张奖励卡`)
  }, 180)
}

async function rejectGift() {
  if (props.realItem) {
    const ok = await social.respondTransfer(props.realItem.id, 'rejected')
    if (ok && zoomed.value) closeCenterStage()
    return
  }
  if (!props.item) return
  p.respond(props.item.id, 'rejected')
  p.notify(`已拒收并退还给 ${peerName.value}`)
  if (zoomed.value) closeCenterStage()
}

async function manualReturn() {
  if (props.realItem) {
    const ok = await social.respondTransfer(props.realItem.id, 'revoked')
    if (ok && zoomed.value) closeCenterStage()
    return
  }
  if (!props.item) return
  p.respond(props.item.id, 'revoked')
  p.notify('已手动退还，奖励卡已回到你的封存金库')
  if (zoomed.value) closeCenterStage()
}

function mockPeerAccept() {
  if (!isMock || !props.item) return
  p.respond(props.item.id, 'accepted', true)
  celebrate()
  p.notify(`模拟：${peerName.value} 已拆封接收`)
}

function goToVault() {
  finishCloseDialog()
  p.drawer = false
  void router.push('/reward-cards')
}

onBeforeUnmount(() => {
  if (frame) cancelAnimationFrame(frame)
  if (ceremonyDialogRef.value?.open) {
    ceremonyDialogRef.value.close()
  }
})
</script>

<template>
  <article class="gift-packet-wrap" :class="{ returned: isReturned }">
    <div
      ref="inlineStageRef"
      class="stage inline-clickable relative"
      :class="{ 'source-hidden': zoomed && !closing }"
      role="button"
      tabindex="0"
      :aria-label="isOpened ? '点击居中放大浏览奖励卡' : '点击居中放大并拆封赠礼'"
      @click="openCenterStage"
      @keydown.enter.prevent="openCenterStage"
    >
      <div
        class="packet relative aspect-[1.586/1]"
        :class="{ opened: isOpened, busy: unsealing && !zoomed }"
      >
        <div
          class="sleeve absolute inset-0 flex flex-col items-center justify-between px-4 py-3 text-center"
          :aria-hidden="isOpened"
        >
          <div class="flex w-full items-center justify-between text-[11px] opacity-80">
            <span>{{ mine ? `赠予 ${peerName}` : `${peerName} 赠予` }}</span>
            <span class="sleeve-status">{{ statusLabel }}</span>
          </div>

          <div class="flex flex-col items-center gap-1.5">
            <span class="seal grid h-11 w-11 place-items-center rounded-full">
              <Icon name="gift" size="md" />
            </span>

            <strong class="sleeve-title max-w-[92%] truncate">
              {{ primaryTitle }}
              <template v-if="cardCount > 1"> 等 {{ cardCount }} 张</template>
            </strong>
            <span v-if="primaryQuotaText" class="font-mono text-[11.5px] tracking-wider opacity-90">
              {{ primaryQuotaText }}
            </span>
          </div>

          <span class="zoom-cue">
            {{ transferNote ? `“${transferNote}”` : '点击封面居中展开查收' }}
          </span>
        </div>

        <div class="reveal absolute inset-0" :aria-hidden="!isOpened">
          <RewardCardHolographic v-if="isOpened && holoCard" :card="holoCard" />
        </div>
      </div>

      <canvas
        ref="inlineCanvas"
        aria-hidden="true"
        class="pointer-events-none absolute inset-0 h-full w-full"
        width="520"
        height="340"
      />
    </div>

    <div class="packet-footer">
      <div class="packet-meta">
        <template v-if="transferState === 'pending'">
          <Icon name="clock" size="xs" />
          <span>24h 自动退回 · {{ stamp(transferExpiresMs).slice(0, 11) }}</span>
        </template>
        <template v-else-if="transferState === 'accepted'">
          <Icon name="check" size="xs" />
          <span>点击卡面可居中放大浏览</span>
        </template>
        <template v-else>
          <span>{{ statusLabel }} · 已回到原封存金库</span>
        </template>
      </div>

      <div v-if="transferState === 'pending'" class="packet-actions">
        <template v-if="mine">
          <button v-if="isMock" type="button" class="packet-btn subtle" @click.stop="mockPeerAccept">
            模拟拆封
          </button>
          <button type="button" class="packet-btn outline" @click.stop="manualReturn">
            手动退还
          </button>
        </template>
        <template v-else>
          <button type="button" class="packet-btn subtle" @click.stop="rejectGift">
            拒收
          </button>
          <button
            type="button"
            class="packet-btn gold"
            :disabled="unsealing"
            @click.stop="acceptGift"
          >
            {{ unsealing ? '拆封中…' : '直接拆封' }}
          </button>
        </template>
      </div>
    </div>

    <Teleport to="body">
      <dialog
        v-if="zoomed"
        ref="ceremonyDialogRef"
        class="ceremony-dialog"
        :class="{ visible: backdropVisible }"
        :aria-label="isOpened ? '浏览奖励卡' : '查收奖励卡赠礼'"
        @cancel.prevent="closeCenterStage"
        @click.self="closeCenterStage"
      >
        <div class="ceremony-shell" @click.self="closeCenterStage">
          <header class="ceremony-header" :class="{ visible: backdropVisible }">
            <div>
              <span class="ceremony-kicker">SUB2API · REWARD CARD GIFT</span>
              <h3 class="ceremony-title">
                <template v-if="isOpened">
                  {{ primaryTitle }}
                </template>
                <template v-else-if="mine">
                  赠予 {{ peerName }} 的奖励卡
                </template>
                <template v-else>
                  {{ peerName }} 送你一份奖励卡赠礼
                </template>
              </h3>
            </div>
            <button
              type="button"
              class="ceremony-close"
              aria-label="收起"
              @click="closeCenterStage"
            >
              <Icon name="x" size="sm" />
            </button>
          </header>

          <div
            ref="modalCardRef"
            class="ceremony-card-stage stage relative"
            :class="{ animated: flipAnimated }"
            :style="{ transform: flipTransform }"
          >
            <div
              class="packet relative aspect-[1.586/1]"
              :class="{ opened: isOpened, busy: unsealing }"
            >
              <div
                class="sleeve sleeve-lg absolute inset-0 flex flex-col items-center justify-between px-7 py-6 text-center"
                :aria-hidden="isOpened"
              >
                <div class="flex w-full items-center justify-between text-xs opacity-85">
                  <span class="tracking-wide">{{ mine ? `TO ${peerName}` : `FROM ${peerName}` }}</span>
                  <span class="sleeve-status">{{ statusLabel }}</span>
                </div>

                <div class="flex flex-col items-center gap-3">
                  <button
                    v-if="!mine && transferState === 'pending'"
                    type="button"
                    class="seal seal-lg seal-interactive grid h-16 w-16 place-items-center rounded-full"
                    :disabled="unsealing"
                    title="点击火漆印拆封"
                    @click="acceptGift"
                  >
                    <Icon name="gift" size="lg" />
                  </button>
                  <span v-else class="seal seal-lg grid h-16 w-16 place-items-center rounded-full">
                    <Icon name="gift" size="lg" />
                  </span>

                  <strong class="sleeve-title-lg">
                    {{ primaryTitle }}
                    <template v-if="cardCount > 1"> · 共 {{ cardCount }} 张</template>
                  </strong>
                  <span v-if="primaryQuotaText" class="font-mono text-sm tracking-wider opacity-90">
                    {{ primaryQuotaText }}
                    <template v-if="primaryCode"> · {{ primaryCode }}</template>
                  </span>
                </div>

                <p v-if="transferNote" class="sleeve-note-lg">“{{ transferNote }}”</p>
                <span v-else class="text-xs opacity-70">
                  点击火漆印或下方按钮即可拆封接收
                </span>
              </div>

              <div class="reveal absolute inset-0" :aria-hidden="!isOpened">
                <RewardCardHolographic v-if="isOpened && holoCard" :card="holoCard" />
              </div>
            </div>

            <canvas
              ref="modalCanvas"
              aria-hidden="true"
              class="pointer-events-none absolute -inset-12 h-[calc(100%+6rem)] w-[calc(100%+6rem)]"
              width="760"
              height="520"
            />
          </div>

          <footer class="ceremony-footer" :class="{ visible: backdropVisible }">
            <p class="ceremony-sub">
              <template v-if="transferState === 'pending'">
                24 小时内未接收将自动退回原封存金库 · 截止 {{ stamp(transferExpiresMs) }}
              </template>
              <template v-else-if="isOpened">
                移动鼠标可体验 3D 金属全息光影 · 卡片已存入你的封存金库
              </template>
              <template v-else>
                {{ statusLabel }} · 卡片已安全退回原封存金库
              </template>
            </p>

            <div class="ceremony-actions">
              <template v-if="transferState === 'pending'">
                <template v-if="mine">
                  <button type="button" class="c-btn ghost" @click="closeCenterStage">
                    收起
                  </button>
                  <button v-if="isMock" type="button" class="c-btn ghost" @click="mockPeerAccept">
                    模拟对方拆封
                  </button>
                  <button type="button" class="c-btn outline" @click="manualReturn">
                    手动退还
                  </button>
                </template>
                <template v-else>
                  <button type="button" class="c-btn ghost" @click="closeCenterStage">
                    稍后再看
                  </button>
                  <button type="button" class="c-btn outline" @click="rejectGift">
                    拒收退回
                  </button>
                  <button
                    type="button"
                    class="c-btn gold"
                    :disabled="unsealing"
                    @click="acceptGift"
                  >
                    {{ unsealing ? '正在拆封…' : '拆封并接收' }}
                  </button>
                </template>
              </template>

              <template v-else-if="isOpened">
                <button type="button" class="c-btn ghost" @click="closeCenterStage">
                  收起
                </button>
                <button type="button" class="c-btn gold" @click="goToVault">
                  前往奖励卡包
                </button>
              </template>

              <template v-else>
                <button type="button" class="c-btn ghost" @click="closeCenterStage">
                  关闭
                </button>
              </template>
            </div>
          </footer>
        </div>
      </dialog>
    </Teleport>
  </article>
</template>

<style scoped>
.gift-packet-wrap {
  display: grid;
  gap: 8px;
  width: 100%;
  max-width: 380px;
}

.gift-packet-wrap.returned .sleeve {
  filter: grayscale(0.82);
  opacity: 0.72;
}

.stage {
  perspective: 1100px;
}

.inline-clickable {
  cursor: zoom-in;
  transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.16s ease;
}

.inline-clickable:hover {
  transform: translateY(-2px) scale(1.012);
}

.inline-clickable.source-hidden {
  opacity: 0;
  pointer-events: none;
}

.packet {
  transform-style: preserve-3d;
  transition: transform 820ms cubic-bezier(0.22, 0.7, 0.22, 1);
}

.sleeve,
.reveal {
  backface-visibility: hidden;
}

/* Native V-fold wax-sealed envelope from RewardCardClaimModal.vue */
.sleeve {
  border-radius: 1.15rem;
  border: 1px solid #bb9053;
  color: #ffe2aa;
  background:
    linear-gradient(147deg, #ffffff09 49.5%, #c7a16466 50%, transparent 50.5%) left top / 50% 85% no-repeat,
    linear-gradient(-147deg, #ffffff09 49.5%, #c7a16466 50%, transparent 50.5%) right top / 50% 85% no-repeat,
    repeating-linear-gradient(40deg, transparent 0 4px, #ffffff04 4px 5px),
    #171923;
  box-shadow:
    inset 0 0 0 5px #171923,
    inset 0 0 0 6px #c7a16455,
    0 12px 28px rgba(0, 0, 0, 0.34);
}

.sleeve-lg {
  border-radius: 1.45rem;
  box-shadow:
    inset 0 0 0 7px #171923,
    inset 0 0 0 8px #c7a16455,
    0 28px 70px rgba(0, 0, 0, 0.62);
}

.sleeve-status {
  font-size: 10.5px;
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid rgba(255, 226, 170, 0.32);
  background: rgba(0, 0, 0, 0.28);
}

.sleeve-title {
  display: block !important;
  font-size: 15px !important;
  font-weight: 600 !important;
  color: #ffe8ba !important;
  line-height: 1.25 !important;
}

.sleeve-title-lg {
  display: block;
  font-size: 20px;
  font-weight: 600;
  color: #ffe8ba;
  line-height: 1.25;
}

.zoom-cue {
  font-size: 11px;
  color: rgba(255, 226, 170, 0.72);
  max-width: 92%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sleeve-note-lg {
  font-size: 13px;
  color: rgba(255, 226, 170, 0.82);
  font-style: italic;
}

.seal {
  background: linear-gradient(135deg, #fff2c2, #ca9043);
  color: #332014;
  outline: 1px dashed #f5d69b;
  outline-offset: 3px;
  box-shadow: 0 4px 14px rgba(202, 144, 67, 0.35);
}

.seal-lg {
  outline-offset: 4px;
  box-shadow: 0 8px 24px rgba(202, 144, 67, 0.45);
}

.seal-interactive {
  cursor: pointer;
  transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1), box-shadow 0.24s ease;
}

.seal-interactive:hover {
  transform: scale(1.09);
  box-shadow: 0 10px 28px rgba(245, 199, 107, 0.6);
}

.busy {
  transform: translateY(-4%) rotateX(8deg);
}

.reveal,
.opened {
  transform: rotateY(180deg);
}

.packet-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 0 2px;
}

.packet-meta {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  color: var(--muted);
  min-width: 0;
}

.packet-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

.packet-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 28px;
  padding: 4px 11px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 500;
  transition: background 0.18s ease, color 0.18s ease, border-color 0.18s ease;
}

.packet-btn.gold {
  background: linear-gradient(135deg, #f7d27d, #d9a441);
  color: #17130f;
  font-weight: 600;
}

.packet-btn.gold:hover {
  filter: brightness(1.06);
}

.packet-btn.outline {
  color: var(--text);
  background: var(--surface-2);
  border: 1px solid var(--line-strong);
}

.packet-btn.outline:hover {
  color: var(--accent);
  border-color: var(--accent);
}

.packet-btn.subtle {
  color: var(--muted);
  background: transparent;
}

.packet-btn.subtle:hover {
  color: var(--text);
  background: var(--surface-2);
}

/* ===== Formal Center-Screen FLIP Ceremony Dialog (Native Top Layer) ===== */
.ceremony-dialog {
  position: fixed;
  inset: 0;
  margin: 0;
  padding: 24px;
  width: 100vw;
  height: 100dvh;
  max-width: none;
  max-height: none;
  border: 0;
  border-radius: 0;
  box-shadow: none;
  overflow: visible;
  display: grid;
  place-items: center;
  background: rgba(4, 6, 12, 0);
  -webkit-backdrop-filter: blur(0px);
  backdrop-filter: blur(0px);
  transition:
    background 0.38s cubic-bezier(0.22, 1, 0.36, 1),
    backdrop-filter 0.38s cubic-bezier(0.22, 1, 0.36, 1);
}

.ceremony-dialog:not([open]) {
  display: none;
}

.ceremony-dialog::backdrop {
  background: transparent;
}

.ceremony-dialog.visible {
  background: rgba(4, 6, 12, 0.78);
  -webkit-backdrop-filter: blur(14px);
  backdrop-filter: blur(14px);
}

.ceremony-shell {
  width: min(480px, 92vw);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 20px;
}

.ceremony-header {
  width: 100%;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  opacity: 0;
  transform: translateY(-10px);
  transition: opacity 0.32s ease 0.08s, transform 0.34s cubic-bezier(0.22, 1, 0.36, 1) 0.08s;
}

.ceremony-header.visible {
  opacity: 1;
  transform: translateY(0);
}

.ceremony-kicker {
  display: block;
  font-size: 10.5px;
  font-weight: 700;
  letter-spacing: 0.16em;
  color: #f5c76b;
}

.ceremony-title {
  margin-top: 3px;
  font-size: 20px;
  font-weight: 600;
  color: #f5f5f7;
  letter-spacing: -0.015em;
}

.ceremony-close {
  width: 34px;
  height: 34px;
  border-radius: 999px;
  display: grid;
  place-items: center;
  color: #d4d4d8;
  background: rgba(255, 255, 255, 0.08);
  border: 1px solid rgba(255, 255, 255, 0.12);
  cursor: pointer;
  transition: background 0.18s ease, color 0.18s ease;
}

.ceremony-close:hover {
  background: rgba(255, 255, 255, 0.16);
  color: #ffffff;
}

.ceremony-card-stage {
  width: 100%;
  will-change: transform;
}

.ceremony-card-stage.animated {
  transition: transform 0.42s cubic-bezier(0.22, 1, 0.36, 1);
}

.ceremony-footer {
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  opacity: 0;
  transform: translateY(12px);
  transition: opacity 0.32s ease 0.1s, transform 0.34s cubic-bezier(0.22, 1, 0.36, 1) 0.1s;
}

.ceremony-footer.visible {
  opacity: 1;
  transform: translateY(0);
}

.ceremony-sub {
  font-size: 12px;
  color: #a1a1aa;
  text-align: center;
}

.ceremony-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 10px;
}

.c-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 38px;
  padding: 8px 18px;
  border-radius: 10px;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition: transform 0.18s var(--ease), background 0.18s ease, border-color 0.18s ease, filter 0.18s ease;
}

.c-btn:active {
  transform: scale(0.97);
}

.c-btn.gold {
  background: linear-gradient(135deg, #f7d586 0%, #d8a23d 100%);
  color: #141210;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.42), 0 8px 24px rgba(245, 199, 107, 0.28);
}

.c-btn.gold:hover {
  filter: brightness(1.06);
}

.c-btn.outline {
  color: #f5f5f7;
  background: rgba(255, 255, 255, 0.08);
  border: 1px solid rgba(255, 255, 255, 0.18);
}

.c-btn.outline:hover {
  border-color: #f5c76b;
  color: #f5c76b;
}

.c-btn.ghost {
  color: #a1a1aa;
  background: transparent;
}

.c-btn.ghost:hover {
  color: #f5f5f7;
  background: rgba(255, 255, 255, 0.08);
}

@media (prefers-reduced-motion: reduce) {
  .packet,
  .ceremony-dialog,
  .ceremony-card-stage.animated,
  .ceremony-header,
  .ceremony-footer {
    transition: none;
  }
  .busy { transform: none; }
}
</style>
