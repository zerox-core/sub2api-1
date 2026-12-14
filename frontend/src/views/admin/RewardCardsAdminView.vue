<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-6 text-gray-900 dark:text-white">
      <h1 class="text-2xl font-semibold">{{ t('rewardCards.admin.title') }}</h1>
      <form class="card grid overflow-hidden lg:grid-cols-[3fr_2fr]" @submit.prevent="grant">
        <fieldset class="min-w-0 space-y-5 p-5 sm:p-6" :disabled="submitting">
          <h2 class="text-lg font-semibold">{{ t('rewardCards.admin.grant') }}</h2>
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <label>
              <span class="input-label">{{ t('rewardCards.admin.user') }}</span>
              <input v-model="form.user" required type="number" min="1" :max="Number.MAX_SAFE_INTEGER" class="input" :placeholder="t('rewardCards.admin.enterUser')" />
            </label>
            <label>
              <span class="input-label">{{ t('rewardCards.admin.name') }}</span>
              <input v-model.trim="form.title" required maxlength="160" class="input" :placeholder="t('rewardCards.admin.example')" />
            </label>
            <label class="sm:col-span-2">
              <span class="input-label">{{ t('rewardCards.models') }}</span>
              <input v-model="form.patterns" required class="input font-mono" placeholder="gpt-*, claude-sonnet-*" />
              <span class="input-hint block">{{ t('rewardCards.admin.patternHelp') }}</span>
            </label>
            <label>
              <span class="input-label">{{ t('rewardCards.admin.platforms') }}</span>
              <input v-model="form.platforms" class="input" :placeholder="t('rewardCards.admin.platformHelp')" />
              <span class="input-hint block">{{ t('rewardCards.admin.platformExample') }}</span>
            </label>
            <label>
              <span class="input-label">{{ t('rewardCards.admin.priority') }}</span>
              <input v-model="form.priority" type="number" required min="-2147483648" max="2147483647" class="input" />
              <span class="input-hint block">{{ t('rewardCards.admin.priorityHelp') }}</span>
            </label>
            <label>
              <span class="input-label">{{ t('rewardCards.admin.tokens') }}</span>
              <input v-model="form.tokens" required type="number" min="1" :max="maxTokens" class="input" :placeholder="t('rewardCards.admin.enterTokens')" />
            </label>
            <label class="min-w-0">
              <span class="input-label">{{ t('rewardCards.admin.expiry') }}</span>
              <input v-model="form.expiry" class="input min-w-0" type="datetime-local" />
              <span class="input-hint block">{{ t('rewardCards.admin.expiryHelp') }}</span>
            </label>
            <label>
              <span class="input-label">{{ t('rewardCards.admin.theme') }}</span>
              <select v-model="form.theme" class="input">
                <option value="obsidian-gold">{{ t('rewardCards.admin.gold') }}</option>
                <option value="holo-prism">{{ t('rewardCards.admin.prism') }}</option>
                <option value="cyber-cyan">{{ t('rewardCards.admin.cyan') }}</option>
              </select>
            </label>
            <label>
              <span class="input-label">{{ t('rewardCards.admin.email') }}</span>
              <select v-model="form.email" class="input">
                <option value="none">{{ t('rewardCards.admin.none') }}</option>
                <option value="login_email">{{ t('rewardCards.admin.login') }}</option>
                <option value="notify_emails">{{ t('rewardCards.admin.notify') }}</option>
                <option value="both">{{ t('rewardCards.admin.both') }}</option>
              </select>
            </label>
          </div>
          <div class="flex flex-wrap gap-x-8 gap-y-3 text-sm">
            <div class="flex items-center gap-3">
              <Toggle v-model="form.claim" :aria-label="t('rewardCards.admin.requireClaim')" /> {{ t('rewardCards.admin.requireClaim') }}
            </div>
            <div class="flex items-center gap-3">
              <Toggle v-model="form.popup" :aria-label="t('rewardCards.admin.inApp')" /> {{ t('rewardCards.admin.inApp') }}
            </div>
          </div>
        </fieldset>
        <div class="flex min-w-0 flex-col justify-center gap-5 bg-gray-50 p-5 dark:bg-dark-900/60 sm:p-6">
          <div class="mx-auto w-full max-w-sm space-y-5">
            <h2 class="text-sm font-medium text-gray-600 dark:text-dark-300">{{ t('rewardCards.admin.preview') }}</h2>
            <RewardCardHolographic :card="preview" />
            <p class="text-sm text-gray-600 dark:text-dark-300">
              {{ form.claim ? t('rewardCards.admin.afterClaim') : t('rewardCards.admin.immediate') }} · {{ form.expiry ? t('rewardCards.expiry', { date: formatDateTime(form.expiry) }) : t('rewardCards.noExpiry') }}
            </p>
            <p v-if="grantError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ grantError }}</p>
            <button type="submit" class="btn btn-primary w-full" :disabled="submitting">
              <Icon name="gift" size="md" /> {{ submitting ? t('rewardCards.admin.granting') : t('rewardCards.admin.grant') }}
            </button>
          </div>
        </div>
      </form>

      <section class="card overflow-hidden">
        <header class="flex flex-wrap items-center justify-between gap-4 p-5">
          <h2 class="text-lg font-semibold">{{ t('rewardCards.admin.records') }} <span class="badge badge-gray">{{ total }}</span></h2>
          <form class="flex flex-wrap gap-2" @submit.prevent="applyFilters">
            <input v-model="filterUser" type="number" :aria-label="t('rewardCards.admin.filterUser')" min="1" :max="Number.MAX_SAFE_INTEGER" class="input w-32" :placeholder="t('rewardCards.admin.user')" />
            <select v-model="filterStatus" class="input w-32" :aria-label="t('rewardCards.admin.filterStatus')">
              <option value="">{{ t('rewardCards.admin.allStatuses') }}</option>
              <option v-for="(label, status) in cardStatusLabels" :key="status" :value="status">{{ t(label) }}</option>
            </select>
            <button class="btn btn-secondary" :disabled="loading">{{ t('rewardCards.admin.search') }}</button>
          </form>
        </header>
        <div v-if="listError" role="alert" class="flex items-center justify-center gap-3 p-6 text-sm text-red-600 dark:text-red-400">
          {{ listError }} <button class="btn btn-secondary btn-sm" @click="load(page)">{{ t('rewardCards.retry') }}</button>
        </div>
        <div v-else-if="loading" role="status" class="p-8 text-center text-sm">{{ t('rewardCards.admin.loading') }}</div>
        <div v-else-if="!items.length" class="p-8 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('rewardCards.admin.empty') }}</div>
        <div v-else class="overflow-x-auto">
          <table class="table whitespace-nowrap">
            <thead>
              <tr>
                <th>{{ t('rewardCards.admin.card') }}</th><th>{{ t('rewardCards.admin.user') }}</th><th>{{ t('rewardCards.models') }}</th><th>{{ t('rewardCards.admin.balance') }}</th>
                <th>{{ t('rewardCards.admin.expires') }}</th><th>{{ t('rewardCards.admin.status') }}</th><th>{{ t('rewardCards.admin.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="card in items" :key="card.id">
                <td>
                  <div class="max-w-52 truncate font-medium" :title="card.title">{{ card.title }}</div>
                  <span class="font-mono text-xs text-gray-500 dark:text-dark-400">#{{ card.id }}</span>
                </td>
                <td>{{ card.user_id }}</td>
                <td class="max-w-56 truncate font-mono text-xs" :title="card.model_patterns.join(', ')">{{ card.model_patterns.join(', ') }}</td>
                <td class="tabular-nums">{{ cardBalance(card).remaining.toLocaleString() }} / {{ cardBalance(card).total.toLocaleString() }}</td>
                <td>{{ card.expires_at ? formatDateTime(card.expires_at) : t('rewardCards.noExpiry') }}</td>
                <td>
                  <span class="badge" :class="statusStyles[cardStatus(card, now)]">
                    {{ t(cardStatusLabels[cardStatus(card, now)]) }}
                  </span>
                </td>
                <td>
                  <button v-if="canRevoke(card)" class="text-red-600 hover:underline dark:text-red-400" @click="revokeTarget = card">{{ t('rewardCards.admin.revoke') }}</button>
                  <span v-else>—</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <Pagination v-if="total > pageSize && !listError" :page="page" :page-size="pageSize" :total="total" :show-page-size-selector="false" @update:page="load" />
      </section>
      <ConfirmDialog
        :show="!!revokeTarget" :title="t('rewardCards.admin.revokeTitle')" danger
        :message="t('rewardCards.admin.revokeMessage', { user: revokeTarget?.user_id, title: revokeTarget?.title, id: revokeTarget?.id })"
        :confirm-text="revoking ? t('rewardCards.admin.revoking') : t('rewardCards.admin.confirm')"
        @confirm="revoke" @cancel="!revoking && (revokeTarget = null)"
      />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onMounted, reactive, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import rewardCardsAPI, {
  type AdminRewardCardQuery, type EmailPolicy, type ModelTokenCard,
  type RewardCardStatus, type RewardCardTheme
} from '@/api/rewardCards'
import { useAppStore } from '@/stores/app'
import { cardBalance, cardStatus, cardStatusLabels, UNITS_PER_TOKEN, useCardClock } from '@/stores/rewardCards'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'

const { t } = useI18n()
const app = useAppStore()
const now = useCardClock()
const maxTokens = Math.floor(Number.MAX_SAFE_INTEGER / UNITS_PER_TOKEN)
const form = reactive({
  user: '' as number | '', title: '', patterns: '', platforms: '', priority: 0,
  tokens: '' as number | '', expiry: '', theme: 'obsidian-gold' as RewardCardTheme,
  claim: true, popup: true, email: 'none' as EmailPolicy
})
const grantError = ref('')
const submitting = ref(false)

function splitList(value: string) {
  return [...new Set(value.split(/[,，\n]/).map(s => s.trim()).filter(Boolean))]
}

const preview = computed<ModelTokenCard>(() => ({
  id: 0,
  user_id: form.user || 0,
  title: form.title || t('rewardCards.admin.defaultName'),
  theme: form.theme,
  model_patterns: form.patterns.trim() ? splitList(form.patterns) : [t('rewardCards.admin.placeholder')],
  platforms: splitList(form.platforms),
  total_units: (form.tokens || 0) * UNITS_PER_TOKEN,
  used_units: 0,
  reserved_units: 0,
  priority: form.priority,
  status: form.claim ? 'pending_claim' : 'active',
  expires_at: form.expiry || null
}))

async function grant() {
  if (submitting.value || !form.user || !form.tokens) return
  grantError.value = ''
  const patterns = splitList(form.patterns)
  if (!form.title) {
    grantError.value = t('rewardCards.admin.nameRequired')
    return
  }
  if (!patterns.length || patterns.some(p => p !== '*' && !/^\*?[^*]+\*?$/.test(p))) {
    grantError.value = t('rewardCards.admin.patternError')
    return
  }
  const expiry = form.expiry ? new Date(form.expiry) : null
  if (expiry && !(expiry.getTime() > Date.now())) {
    grantError.value = t('rewardCards.admin.expiryError')
    return
  }
  submitting.value = true
  try {
    const { card } = await rewardCardsAPI.grant({
      user_id: form.user,
      title: form.title,
      theme: form.theme,
      model_patterns: patterns,
      platforms: splitList(form.platforms),
      total_tokens: form.tokens,
      priority: form.priority,
      require_claim: form.claim,
      expires_at: expiry?.toISOString() ?? null,
      notify_in_app: form.popup,
      email_policy: form.email
    })
    app.showSuccess(t('rewardCards.admin.granted', { user: card.user_id, id: card.id }))
    form.user = ''
    filterUser.value = ''
    filterStatus.value = ''
    applyFilters()
  } catch (err) {
    grantError.value = extractApiErrorMessage(err, t('rewardCards.admin.grantError'))
  } finally {
    submitting.value = false
  }
}

const items = ref<ModelTokenCard[]>([])
const filterUser = ref<number | ''>('')
const filterStatus = ref<RewardCardStatus | ''>('')
const pageSize = 20
const page = ref(1)
const total = ref(0)
const loading = ref(false)
const listError = ref('')
const statusStyles = {
  active: 'badge-success', pending_claim: 'badge-warning', exhausted: 'badge-gray',
  revoked: 'badge-danger', expired: 'badge-gray'
}
let filters: AdminRewardCardQuery = {}
let request = 0

function applyFilters() {
  filters = { user_id: filterUser.value || undefined, status: filterStatus.value || undefined }
  void load(1)
}

async function load(next: number) {
  const current = ++request
  loading.value = true
  listError.value = ''
  page.value = next
  try {
    const result = await rewardCardsAPI.adminList({ ...filters, page: next, page_size: pageSize })
    if (current !== request) return
    items.value = result.items ?? []
    total.value = result.total
    const lastPage = Math.max(1, Math.ceil(total.value / pageSize))
    if (next > lastPage) void load(lastPage)
  } catch (err) {
    if (current === request) listError.value = extractApiErrorMessage(err, t('rewardCards.admin.loadError'))
  } finally {
    if (current === request) loading.value = false
  }
}

const revokeTarget = ref<ModelTokenCard | null>(null)
const revoking = ref(false)

function canRevoke(card: ModelTokenCard) {
  const status = cardStatus(card, now.value)
  return status === 'pending_claim' || status === 'active'
}

async function revoke() {
  if (!revokeTarget.value || revoking.value) return
  revoking.value = true
  try {
    const result = await rewardCardsAPI.revoke(revokeTarget.value.id)
    if (!result.ok) throw new Error(t('rewardCards.admin.revokeError'))
    revokeTarget.value = null
    app.showSuccess(t('rewardCards.admin.revoked'))
    void load(page.value)
  } catch (err) {
    app.showError(extractApiErrorMessage(err, t('rewardCards.admin.revokeError')))
  } finally {
    revoking.value = false
  }
}

onMounted(() => load(1))
</script>
