<template>
  <AppLayout>
    <CardVault v-if="preview" />
    <details :open="!preview" class="mt-4">
      <summary v-if="preview" class="cursor-pointer text-sm text-gray-500">{{ t('rewardCards.title') }} · {{ t('assets.details') }}</summary>
    <div class="mx-auto max-w-7xl space-y-6">
      <header class="flex items-start justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">{{ t('rewardCards.title') }}</h1>
          <p class="mt-2 inline-flex flex-wrap items-center gap-1.5 text-sm text-gray-500 dark:text-dark-400">
            <span>{{ t('rewardCards.description') }}</span>
            <ETokenGuide mode="banner" />
          </p>
        </div>
        <button class="btn btn-secondary btn-icon shrink-0" :aria-label="t('rewardCards.refresh')" :disabled="store.loading" @click="store.fetchCards()">
          <Icon name="refresh" size="md" :class="{ 'motion-safe:animate-spin': store.loading }" />
        </button>
      </header>

      <nav :aria-label="t('rewardCards.statusFilter')" class="flex flex-wrap gap-4 border-b border-gray-200 dark:border-dark-700 sm:gap-7">
        <button
          v-for="(tab, key) in tabs" :key="key" :aria-pressed="selected === key"
          class="flex items-center gap-1.5 border-b-2 pb-3 text-sm font-medium transition-colors"
          :class="selected === key
            ? 'border-primary-500 text-primary-600 dark:text-primary-400'
            : 'border-transparent text-gray-500 hover:text-primary-500 dark:text-dark-400'"
          @click="selected = key"
        >
          {{ tab.label }}
          <span
            class="rounded-full px-1.5 text-xs tabular-nums"
            :class="key === 'pending' && tab.cards.length ? 'badge-warning' : key === 'sealed' && tab.cards.length ? 'badge-primary' : 'badge-gray'"
          >
            {{ tab.cards.length }}
          </span>
        </button>
      </nav>

      <div v-if="store.error" role="alert" class="flex items-center gap-3 text-sm text-red-600 dark:text-red-400">
        {{ store.error }}
        <button class="btn btn-secondary btn-sm" @click="store.fetchCards()">{{ t('rewardCards.retry') }}</button>
      </div>
      <div v-if="store.loading && !store.cards.length" role="status" class="py-12 text-center text-sm">{{ t('rewardCards.loading') }}</div>
      <div v-else-if="tabs[selected].cards.length" class="wallet-grid grid gap-x-6 gap-y-8">
        <section v-for="card in tabs[selected].cards" :key="card.id" class="min-w-0">
          <RewardCardHolographic :card="card" />
          <div class="mt-3 flex flex-wrap items-center justify-between gap-2">
            <span class="truncate text-xs text-gray-500 dark:text-dark-400" :title="card.platforms?.join(', ')">
              {{ card.platforms?.join(', ') || t('rewardCards.allPlatforms') }}
            </span>

            <template v-if="selected === 'pending'">
              <button class="btn btn-primary btn-sm shrink-0" @click="store.claimTarget = card">
                <Icon name="gift" size="sm" /> {{ t('rewardCards.claimNow') }}
              </button>
            </template>

            <template v-else-if="selected === 'sealed'">
              <div class="flex flex-wrap items-center gap-1.5">
                <button class="btn btn-primary btn-sm shrink-0" @click="activateTarget = card">
                  <Icon name="bolt" size="xs" /> {{ t('rewardCards.activate') }}
                </button>
                <button
                  v-if="canSplit(card)"
                  class="btn btn-secondary btn-sm shrink-0"
                  @click="openSplit(card)"
                >
                  {{ t('rewardCards.split') }}
                </button>
                <RouterLink to="/portal" class="btn btn-ghost btn-sm shrink-0">
                  {{ t('rewardCards.goTrade') }}
                </RouterLink>
              </div>
            </template>

            <template v-else-if="selected === 'listed'">
              <div class="flex items-center gap-1.5">
                <RouterLink to="/portal" class="btn btn-secondary btn-sm shrink-0">
                  {{ t('rewardCards.goTrade') }}
                </RouterLink>
              </div>
            </template>

            <template v-else>
              <button class="btn btn-secondary btn-sm shrink-0" @click="openLedger(card)">
                {{ t('rewardCards.ledger') }} <Icon name="chevronRight" size="xs" />
              </button>
            </template>
          </div>
        </section>
      </div>
      <div v-else-if="!store.error" class="card empty-state py-14 text-center">
        <Icon name="creditCard" size="xl" class="mx-auto mb-3 text-gray-400 dark:text-dark-500" />
        <p class="text-sm text-gray-500 dark:text-dark-400">{{ tabs[selected].empty }}</p>
        <button v-if="selected !== 'pending' && store.pendingCards.length" class="btn btn-primary mt-4" @click="selected = 'pending'">
          {{ t('rewardCards.viewPending') }}
        </button>
      </div>

      <!-- Manual Activate Confirmation -->
      <ConfirmDialog
        :show="!!activateTarget"
        :title="t('rewardCards.activateTitle')"
        :message="t('rewardCards.activateMessage', { title: activateTarget?.title ?? '' })"
        :confirm-text="activating ? t('rewardCards.activating') : t('rewardCards.activate')"
        @confirm="confirmActivate"
        @cancel="!activating && (activateTarget = null)"
      />

      <!-- Split Unactivated Card Dialog -->
      <BaseDialog
        :show="!!splitTarget"
        :title="t('rewardCards.splitTitle')"
        width="narrow"
        @close="!splitting && (splitTarget = null)"
      >
        <div v-if="splitTarget" class="space-y-4">
          <p class="text-sm text-gray-600 dark:text-dark-300">{{ t('rewardCards.splitHint') }}</p>
          <div class="rounded-lg border border-gray-200 bg-gray-50 p-3 text-sm dark:border-dark-700 dark:bg-dark-800/60">
            <div class="font-medium">{{ splitTarget.title }}</div>
            <div class="mt-0.5 font-mono text-xs text-gray-500 dark:text-dark-400">
              {{ splitTarget.card_code || ('#' + splitTarget.id) }} · {{ cardBalance(splitTarget).total.toLocaleString() }} {{ t('rewardCards.etoken.unit') }}
            </div>
          </div>
          <div>
            <label class="input-label" for="split-parts-input">{{ t('rewardCards.splitParts') }} (2–10)</label>
            <div class="mt-1.5 flex flex-wrap gap-2">
              <button
                v-for="n in [2, 4, 5, 10]"
                :key="n"
                type="button"
                class="btn btn-sm"
                :class="splitParts === n ? 'btn-primary' : 'btn-secondary'"
                @click="splitParts = n"
              >
                {{ n }}
              </button>
              <input
                id="split-parts-input"
                v-model.number="splitParts"
                type="number"
                min="2"
                max="10"
                class="input w-20"
              />
            </div>
            <p v-if="splitValid" class="mt-2 text-sm font-medium text-primary-600 dark:text-primary-400">
              {{ t('rewardCards.splitPerCard', { tokens: splitPerCardTokens.toLocaleString() }) }}
            </p>
            <p v-else class="mt-2 text-xs text-red-600 dark:text-red-400">
              {{ t('rewardCards.splitMinError') }}
            </p>
            <p v-if="splitError" class="mt-2 text-xs text-red-600 dark:text-red-400" role="alert">{{ splitError }}</p>
          </div>
        </div>
        <template #footer>
          <button type="button" class="btn btn-secondary" :disabled="splitting" @click="splitTarget = null">
            {{ t('rewardCards.admin.cancel') }}
          </button>
          <button type="button" class="btn btn-primary" :disabled="splitting || !splitValid" @click="confirmSplit">
            {{ splitting ? t('rewardCards.splitting') : t('rewardCards.split') }}
          </button>
        </template>
      </BaseDialog>

      <Teleport to="body">
        <dialog
          ref="drawer" aria-labelledby="ledger-heading"
          class="ledger ml-auto mr-0 h-full max-h-full w-full max-w-lg flex-col bg-white text-gray-900 shadow-2xl backdrop:bg-black/50 open:flex dark:bg-dark-900 dark:text-white"
          @close="clearLedger" @click.self="drawer?.close()"
        >
          <div v-if="ledgerCard" class="flex min-h-0 flex-1 flex-col">
            <header class="border-b border-gray-200 p-5 dark:border-dark-700">
              <div class="flex items-center justify-between gap-3">
                <h2 id="ledger-heading" class="text-lg font-semibold">{{ t('rewardCards.ledger') }}</h2>
                <button class="btn btn-ghost btn-icon" :aria-label="t('rewardCards.closeLedger')" @click="drawer?.close()">
                  <Icon name="x" size="md" />
                </button>
              </div>
              <p class="break-words font-medium">
                {{ ledgerCard.title }} · <span class="font-mono text-sm">{{ ledgerCard.card_code?.trim() || ('#' + ledgerCard.id) }}</span>
              </p>
              <p class="mt-2 break-words text-sm text-gray-500 dark:text-dark-400">
                {{ ledgerCard.model_patterns.join(', ') }}
              </p>
            </header>
            <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 text-sm">
              <div v-if="ledgerError" class="space-y-3 py-8 text-center" role="alert">
                <p>{{ ledgerError }}</p>
                <button class="btn btn-secondary" @click="loadLedger(page)">{{ t('rewardCards.retry') }}</button>
              </div>
              <p v-else-if="ledgerLoading" role="status" class="py-8 text-center">{{ t('rewardCards.loadingLedger') }}</p>
              <p v-else-if="!entries.length" class="py-8 text-center text-gray-500 dark:text-dark-400">{{ t('rewardCards.emptyLedger') }}</p>
              <ul v-else class="divide-y divide-gray-100 dark:divide-dark-700">
                <li v-for="entry in entries" :key="entry.id" class="py-4">
                  <div class="flex justify-between gap-3 font-medium">
                    <span class="break-all">{{ entry.effective_billing_model || entry.requested_model }}</span>
                    <span class="shrink-0 tabular-nums">−{{ (entry.units_deducted / UNITS_PER_TOKEN).toLocaleString() }} {{ t('rewardCards.etoken.unit') }}</span>
                  </div>
                  <div class="mt-1 flex flex-wrap justify-between gap-1 text-xs text-gray-500 dark:text-dark-400">
                    <span>{{ formatDateTime(entry.created_at) }}</span>
                    <span>{{ t('rewardCards.balanceAfter', { tokens: (entry.remaining_after / UNITS_PER_TOKEN).toLocaleString() }) }}</span>
                  </div>
                </li>
              </ul>
            </div>
            <Pagination v-if="total > pageSize" :page="page" :total="total" :page-size="pageSize" :show-page-size-selector="false" @update:page="loadLedger" />
          </div>
        </dialog>
      </Teleport>
    </div>
    </details>
  </AppLayout>
</template>

<script setup lang="ts">
import CardVault from '@/components/assets/CardVault.vue'
const preview = import.meta.env.VITE_MOCK_API === '1'
import { useI18n } from 'vue-i18n'
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import Pagination from '@/components/common/Pagination.vue'
import ETokenGuide from '@/components/rewards/ETokenGuide.vue'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import rewardCardsAPI, { type ModelTokenCard, type ModelTokenCardLedger } from '@/api/rewardCards'
import { useAppStore } from '@/stores/app'
import { cardBalance, UNITS_PER_TOKEN, useRewardCardsStore } from '@/stores/rewardCards'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'

const { t } = useI18n()
const app = useAppStore()
const store = useRewardCardsStore()

const tabs = computed(() => ({
  sealed: { label: t('rewardCards.tabs.sealed'), empty: t('rewardCards.emptySealed'), cards: store.sealedCards },
  active: { label: t('rewardCards.tabs.active'), empty: t('rewardCards.emptyActive'), cards: store.activeCards },
  listed: { label: t('rewardCards.tabs.listed'), empty: t('rewardCards.emptyListed'), cards: store.listedCards },
  pending: { label: t('rewardCards.tabs.pending'), empty: t('rewardCards.emptyPending'), cards: store.pendingCards },
  history: { label: t('rewardCards.tabs.history'), empty: t('rewardCards.emptyHistory'), cards: store.historyCards }
}))
type TabKey = keyof typeof tabs.value
const selected = ref<TabKey>('sealed')
const route = useRoute()

watch(() => route.query.tab, tab => {
  if (tab === 'pending' || tab === 'active' || tab === 'sealed' || tab === 'listed' || tab === 'history') {
    selected.value = tab
  }
}, { immediate: true })

// Auto-switch to active if user has active cards and no sealed cards on first load
watch(() => store.cards, () => {
  if (route.query.tab) return
  if (selected.value === 'sealed' && !store.sealedCards.length) {
    if (store.activeCards.length) selected.value = 'active'
    else if (store.pendingCards.length) selected.value = 'pending'
  }
})

// After claiming, cards enter 'sealed' (unactivated), so switch to sealed tab
watch(() => store.claimTarget, (card, previous) => {
  if (!card && previous) {
    if (store.sealedCards.some(item => item.id === previous.id)) selected.value = 'sealed'
    else if (store.activeCards.some(item => item.id === previous.id)) selected.value = 'active'
  }
})

// --- Activate (sealed -> active) ---
const activateTarget = ref<ModelTokenCard | null>(null)
const activating = ref(false)

async function confirmActivate() {
  if (!activateTarget.value || activating.value) return
  activating.value = true
  try {
    await store.activateCard(activateTarget.value.id)
    activateTarget.value = null
    app.showSuccess(t('rewardCards.activateSuccess'))
    selected.value = 'active'
  } catch (err) {
    app.showError(extractApiErrorMessage(err, t('rewardCards.activateError')))
  } finally {
    activating.value = false
  }
}

// --- Split (sealed -> N sealed child cards) ---
const splitTarget = ref<ModelTokenCard | null>(null)
const splitParts = ref(2)
const splitting = ref(false)
const splitError = ref('')

function canSplit(card: ModelTokenCard) {
  return card.used_units === 0 && card.reserved_units === 0 && card.total_units >= 200_000
}

function openSplit(card: ModelTokenCard) {
  splitTarget.value = card
  splitParts.value = 2
  splitError.value = ''
}

const splitPerCardTokens = computed(() => {
  if (!splitTarget.value || !Number.isInteger(splitParts.value) || splitParts.value < 2 || splitParts.value > 10) return 0
  return Math.floor(splitTarget.value.total_units / splitParts.value / UNITS_PER_TOKEN)
})

const splitValid = computed(() => {
  if (!splitTarget.value || !Number.isInteger(splitParts.value) || splitParts.value < 2 || splitParts.value > 10) return false
  return splitTarget.value.total_units % splitParts.value === 0 && (splitTarget.value.total_units / splitParts.value) >= 100_000
})

async function confirmSplit() {
  if (!splitTarget.value || !splitValid.value || splitting.value) return
  splitting.value = true
  splitError.value = ''
  try {
    const children = await store.splitCard(splitTarget.value.id, splitParts.value)
    splitTarget.value = null
    app.showSuccess(t('rewardCards.splitSuccess', { count: children.length || splitParts.value }))
  } catch (err) {
    splitError.value = extractApiErrorMessage(err, t('rewardCards.splitError'))
  } finally {
    splitting.value = false
  }
}

// --- Ledger Drawer ---
const drawer = ref<HTMLDialogElement>()
const ledgerCard = ref<ModelTokenCard | null>(null)
const entries = ref<ModelTokenCardLedger[]>([])
const ledgerError = ref('')
const ledgerLoading = ref(false)
const pageSize = 20
const page = ref(1)
const total = ref(0)
let request = 0

function openLedger(card: ModelTokenCard) {
  ledgerCard.value = card
  drawer.value?.showModal()
  void loadLedger(1)
}

function clearLedger() {
  request++
  ledgerCard.value = null
  entries.value = []
  total.value = 0
}

async function loadLedger(next: number) {
  if (!ledgerCard.value) return
  const current = ++request
  ledgerLoading.value = true
  ledgerError.value = ''
  page.value = next
  try {
    const data = await rewardCardsAPI.ledgers(ledgerCard.value.id, pageSize, (next - 1) * pageSize)
    if (current !== request) return
    entries.value = data.ledgers ?? []
    total.value = data.total
  } catch (err) {
    if (current === request) ledgerError.value = extractApiErrorMessage(err, t('rewardCards.ledgerError'))
  } finally {
    if (current === request) ledgerLoading.value = false
  }
}

onMounted(() => store.fetchCards())
</script>

<style scoped>
.wallet-grid {
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 19rem), 1fr));
}
.ledger[open] { animation: slide-in 220ms ease-out; }
@keyframes slide-in {
  from { transform: translateX(100%); }
}
@media (prefers-reduced-motion: reduce) {
  .ledger[open] { animation: none; }
}
</style>
