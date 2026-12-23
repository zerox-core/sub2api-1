import i18n from '@/i18n'
import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { createSharedComposable, useTimestamp } from '@vueuse/core'
import rewardCardsAPI, { type ModelTokenCard, type RewardCardStatus } from '@/api/rewardCards'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDualBound, type DualBoundDisplay } from '@/utils/rewardCard'

export const cardStatusLabels: Record<RewardCardStatus, string> = {
  sealed: 'rewardCards.status.sealed',
  listed: 'rewardCards.status.listed',
  active: 'rewardCards.status.active',
  pending_claim: 'rewardCards.status.pending_claim',
  exhausted: 'rewardCards.status.exhausted',
  expired: 'rewardCards.status.expired',
  revoked: 'rewardCards.status.revoked'
}

export function cardStatusLabelKey(status: string): string {
  return (cardStatusLabels as Record<string, string>)[status] ?? 'rewardCards.status.sealed'
}

export const useCardClock = createSharedComposable(() => useTimestamp({ interval: 1000 }))

export function cardStatus(card: ModelTokenCard, now: number): RewardCardStatus {
  if (card.status === 'active' || card.status === 'pending_claim' || card.status === 'sealed') {
    if (card.expires_at && Date.parse(card.expires_at) <= now) return 'expired'
  }
  return card.status
}

export const UNITS_PER_TOKEN = 10

export function cardBalance(card: ModelTokenCard) {
  // Keep the fractional credit usable for cache reads, even below one token.
  const units = card.total_units
  const available = units - card.used_units - card.reserved_units
  const remaining = card.status === 'exhausted' ? 0 : Math.max(0, available)
  return {
    total: units / UNITS_PER_TOKEN,
    remaining: remaining / UNITS_PER_TOKEN,
    percent: units > 0 ? remaining * 100 / units : 0
  }
}

export function cardCostCap(card: ModelTokenCard): DualBoundDisplay {
  return formatDualBound(card.used_covered_cost, card.max_covered_cost, card.reserved_covered_cost)
}

export const useRewardCardsStore = defineStore('rewardCards', () => {
  const claimTarget = ref<ModelTokenCard | null>(null)
  const cards = ref<ModelTokenCard[]>([])
  const loading = ref(false)
  const error = ref('')
  const now = useCardClock()
  const sealedCards = computed(() => cards.value.filter(c => cardStatus(c, now.value) === 'sealed'))
  const listedCards = computed(() => cards.value.filter(c => cardStatus(c, now.value) === 'listed'))
  const activeCards = computed(() => cards.value.filter(c => cardStatus(c, now.value) === 'active'))
  const pendingCards = computed(() => cards.value.filter(c => cardStatus(c, now.value) === 'pending_claim'))
  const historyCards = computed(() => cards.value.filter(c => {
    const status = cardStatus(c, now.value)
    return status !== 'active' && status !== 'pending_claim' && status !== 'sealed' && status !== 'listed'
  }))

  let session = 0
  let request = 0
  const claims = new Map<number, Promise<ModelTokenCard>>()

  async function fetchCards() {
    const current = ++request
    loading.value = true
    error.value = ''
    try {
      const data = await rewardCardsAPI.list()
      if (current === request) cards.value = data.cards ?? []
    } catch (err) {
      if (current === request) error.value = extractApiErrorMessage(err, i18n.global.t('rewardCards.loadError'))
    } finally {
      if (current === request) loading.value = false
    }
  }

  function claimCard(id: number) {
    const pending = claims.get(id)
    if (pending) return pending
    const owner = session
    const result = rewardCardsAPI.claim(id).then(({ card }) => {
      if (owner !== session) throw new Error(i18n.global.t('rewardCards.sessionChanged'))
      const index = cards.value.findIndex(c => c.id === id)
      if (index < 0) cards.value.unshift(card)
      else cards.value[index] = card
      // A list requested before this claim may still report it as pending.
      if (loading.value) void fetchCards()
      return card
    }).finally(() => {
      if (owner === session) claims.delete(id)
    })
    claims.set(id, result)
    return result
  }

  async function activateCard(id: number) {
    const { card } = await rewardCardsAPI.activate(id)
    const index = cards.value.findIndex(c => c.id === id)
    if (index < 0) cards.value.unshift(card)
    else cards.value[index] = card
    return card
  }

  function reset() {
    session++
    request++
    claims.clear()
    claimTarget.value = null
    cards.value = []
    error.value = ''
    loading.value = false
  }

  return {
    claimTarget,
    cards,
    sealedCards,
    listedCards,
    activeCards,
    pendingCards,
    historyCards,
    loading,
    error,
    fetchCards,
    claimCard,
    activateCard,
    reset
  }
})
