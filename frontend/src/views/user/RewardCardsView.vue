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

      <nav :aria-label="t('rewardCards.statusFilter')" class="flex gap-4 border-b border-gray-200 dark:border-dark-700 sm:gap-8">
        <button
          v-for="(tab, key) in tabs" :key="key" :aria-pressed="selected === key"
          class="flex items-center gap-1 border-b-2 pb-3 text-sm font-medium sm:gap-2"
          :class="selected === key
            ? 'border-primary-500 text-primary-600 dark:text-primary-400'
            : 'border-transparent text-gray-500 hover:text-primary-500 dark:text-dark-400'"
          @click="selected = key"
        >
          {{ tab.label }}
          <span class="rounded-full px-1.5 text-xs tabular-nums" :class="key === 'pending' && tab.cards.length ? 'badge-warning' : 'badge-gray'">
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
          <div class="mt-3 flex items-center justify-between gap-2">
            <span class="truncate text-xs text-gray-500 dark:text-dark-400" :title="card.platforms?.join(', ')">
              {{ card.platforms?.join(', ') || t('rewardCards.allPlatforms') }}
            </span>
            <button v-if="selected === 'pending'" class="btn btn-primary btn-sm shrink-0" @click="store.claimTarget = card">
              <Icon name="gift" size="sm" /> {{ t('rewardCards.claimNow') }}
            </button>
            <button v-else class="btn btn-secondary btn-sm shrink-0" @click="openLedger(card)">
              {{ t('rewardCards.ledger') }} <Icon name="chevronRight" size="xs" />
            </button>
          </div>
        </section>
      </div>
      <div v-else-if="!store.error" class="card empty-state py-14 text-center">
        <Icon name="creditCard" size="xl" class="mx-auto mb-3 text-gray-400 dark:text-dark-500" />
        <p class="text-sm text-gray-500 dark:text-dark-400">{{ tabs[selected].empty }}</p>
        <button v-if="selected === 'active' && store.pendingCards.length" class="btn btn-primary mt-4" @click="selected = 'pending'">
          {{ t('rewardCards.viewPending') }}
        </button>
      </div>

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
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import Pagination from '@/components/common/Pagination.vue'
import ETokenGuide from '@/components/rewards/ETokenGuide.vue'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import { useRoute } from 'vue-router'
import rewardCardsAPI, { type ModelTokenCard, type ModelTokenCardLedger } from '@/api/rewardCards'
import { UNITS_PER_TOKEN, useRewardCardsStore } from '@/stores/rewardCards'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'

const { t } = useI18n()
const store = useRewardCardsStore()
const tabs = computed(() => ({
  active: { label: t('rewardCards.status.active'), empty: t('rewardCards.emptyActive'), cards: store.activeCards },
  pending: { label: t('rewardCards.status.pending_claim'), empty: t('rewardCards.emptyPending'), cards: store.pendingCards },
  history: { label: t('rewardCards.history'), empty: t('rewardCards.emptyHistory'), cards: store.historyCards }
}))
const selected = ref<keyof typeof tabs.value>('active')
const route = useRoute()
watch(() => route.query.tab, tab => {
  selected.value = tab === 'pending' ? 'pending' : 'active'
}, { immediate: true })
watch(() => store.claimTarget, (card, previous) => {
  if (!card && previous && store.activeCards.some(item => item.id === previous.id)) selected.value = 'active'
})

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
