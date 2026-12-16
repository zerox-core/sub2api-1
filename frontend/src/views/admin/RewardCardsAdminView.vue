<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-6 text-gray-900 dark:text-white">
      <h1 class="text-2xl font-semibold">{{ t('rewardCards.admin.title') }}</h1>
      <form class="card grid overflow-hidden lg:grid-cols-[3fr_2fr]" @submit.prevent="grant">
        <fieldset class="min-w-0 space-y-5 p-5 sm:p-6" :disabled="submitting">
          <h2 class="text-lg font-semibold">{{ t('rewardCards.admin.grant') }}</h2>
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div class="min-w-0">
              <span class="input-label">{{ t('rewardCards.admin.user') }}</span>
              <div class="flex gap-2">
                <input
                  v-model="form.user"
                  required
                  type="number"
                  min="1"
                  :max="Number.MAX_SAFE_INTEGER"
                  class="input min-w-0 flex-1"
                  :placeholder="t('rewardCards.admin.enterUser')"
                />
                <button type="button" class="btn btn-secondary shrink-0" @click="openUserPicker">
                  {{ t('rewardCards.admin.selectUser') }}
                </button>
              </div>
              <div
                v-if="selectedUser && selectedUser.id === Number(form.user)"
                class="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs text-gray-600 dark:text-dark-300"
              >
                <span class="badge badge-primary">#{{ selectedUser.id }}</span>
                <span v-if="selectedUser.notes" class="font-medium text-amber-600 dark:text-amber-400">
                  {{ selectedUser.notes }}
                </span>
                <span class="truncate">{{ selectedUser.email || selectedUser.username }}</span>
              </div>
            </div>
            <label class="min-w-0">
              <span class="input-label">{{ t('rewardCards.admin.name') }}</span>
              <input
                v-model.trim="form.title"
                required
                maxlength="160"
                class="input"
                :placeholder="t('rewardCards.admin.example')"
              />
            </label>
            <div class="min-w-0 sm:col-span-2">
              <span class="input-label">{{ t('rewardCards.models') }}</span>
              <div class="flex gap-2">
                <input
                  v-model="form.patterns"
                  required
                  class="input min-w-0 flex-1 font-mono"
                  placeholder="gpt-*, claude-sonnet-*"
                />
                <button type="button" class="btn btn-secondary shrink-0" @click="openModelPicker">
                  {{ t('rewardCards.admin.selectModels') }}
                </button>
              </div>
              <div v-if="selectedPatterns.length" class="mt-2 flex flex-wrap gap-1.5">
                <span
                  v-for="pattern in selectedPatterns"
                  :key="pattern"
                  class="inline-flex items-center gap-1 rounded-md bg-gray-100 px-2 py-0.5 font-mono text-xs text-gray-800 dark:bg-dark-800 dark:text-dark-200"
                >
                  {{ pattern }}
                  <button
                    type="button"
                    class="text-gray-400 hover:text-red-500"
                    :aria-label="`Remove ${pattern}`"
                    @click="removePattern(pattern)"
                  >
                    ×
                  </button>
                </span>
              </div>
              <span class="input-hint block">{{ t('rewardCards.admin.patternHelp') }}</span>
            </div>
            <div class="min-w-0 sm:col-span-2">
              <label class="input-label" for="reward-card-display-label">{{ t('rewardCards.admin.displayLabel') }}</label>
              <input
                id="reward-card-display-label"
                v-model.trim="form.displayLabel"
                maxlength="80"
                class="input"
                :placeholder="t('rewardCards.admin.displayLabelPlaceholder')"
              />
              <div class="mt-1.5 flex flex-wrap gap-1.5">
                <button
                  v-for="label in displayLabelOptions"
                  :key="label"
                  type="button"
                  :aria-pressed="form.displayLabel === label"
                  class="max-w-full truncate rounded border px-1.5 py-0.5 text-xs transition-colors"
                  :class="form.displayLabel === label
                    ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/30 dark:text-primary-300'
                    : 'border-gray-200 text-gray-700 hover:border-primary-500 hover:text-primary-600 dark:border-dark-700 dark:text-dark-300 dark:hover:border-primary-400 dark:hover:text-primary-300'"
                  @click="form.displayLabel = form.displayLabel === label ? '' : label"
                >
                  {{ label }}
                </button>
              </div>
              <span class="input-hint block">{{ t('rewardCards.admin.displayLabelHelp') }}</span>
            </div>
            <label class="min-w-0">
              <span class="input-label">{{ t('rewardCards.admin.platforms') }}</span>
              <input
                v-model="form.platforms"
                class="input"
                :placeholder="t('rewardCards.admin.platformHelp')"
              />
              <span class="input-hint block">{{ t('rewardCards.admin.platformExample') }}</span>
            </label>
            <label class="min-w-0">
              <span class="input-label">{{ t('rewardCards.admin.priority') }}</span>
              <input
                v-model="form.priority"
                type="number"
                required
                min="-2147483648"
                max="2147483647"
                class="input"
              />
              <span class="input-hint block">{{ t('rewardCards.admin.priorityHelp') }}</span>
            </label>
            <div class="min-w-0">
              <span class="input-label inline-flex items-center gap-1.5">
                {{ t('rewardCards.admin.tokens') }}
                <ETokenGuide mode="compact" />
              </span>
              <input
                v-model="form.tokens"
                required
                type="number"
                min="1"
                :max="maxTokens"
                class="input"
                :placeholder="t('rewardCards.admin.enterTokens')"
              />
              <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('rewardCards.admin.tokenPresets') }}:</span>
                <button
                  v-for="preset in tokenPresets"
                  :key="preset.value"
                  type="button"
                  class="rounded border border-gray-200 px-1.5 py-0.5 text-xs text-gray-700 hover:border-primary-500 hover:text-primary-600 dark:border-dark-700 dark:text-dark-300 dark:hover:border-primary-400 dark:hover:text-primary-300"
                  @click="form.tokens = preset.value"
                >
                  {{ preset.label }}
                </button>
              </div>
            </div>
            <label class="min-w-0">
              <span class="input-label">{{ t('rewardCards.admin.expiry') }}</span>
              <input v-model="form.expiry" class="input min-w-0" type="datetime-local" />
              <span class="input-hint block">{{ t('rewardCards.admin.expiryHelp') }}</span>
            </label>
            <label class="min-w-0">
              <span class="input-label">{{ t('rewardCards.admin.theme') }}</span>
              <select v-model="form.theme" class="input">
                <option value="obsidian-gold">{{ t('rewardCards.admin.gold') }}</option>
                <option value="holo-prism">{{ t('rewardCards.admin.prism') }}</option>
                <option value="cyber-cyan">{{ t('rewardCards.admin.cyan') }}</option>
              </select>
            </label>
            <label class="min-w-0">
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
                  <span class="font-mono text-xs text-gray-500 dark:text-dark-400">{{ card.card_code?.trim() || ('#' + card.id) }}</span>
                </td>
                <td>{{ card.user_id }}</td>
                <td class="max-w-56 truncate font-mono text-xs" :title="card.model_patterns.join(', ')">{{ card.model_patterns.join(', ') }}</td>
                <td class="tabular-nums">{{ cardBalance(card).remaining.toLocaleString() }} / {{ cardBalance(card).total.toLocaleString() }} {{ t('rewardCards.etoken.unit') }}</td>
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

      <!-- User Picker Dialog -->
      <BaseDialog
        :show="userPickerOpen"
        :title="t('rewardCards.admin.userPickerTitle')"
        width="wide"
        @close="userPickerOpen = false"
      >
        <div class="space-y-4">
          <div class="flex flex-wrap items-center gap-2">
            <form class="flex min-w-0 flex-1 gap-2" @submit.prevent="loadPickerUsers(1)">
              <input
                v-model.trim="userSearch"
                type="search"
                class="input min-w-0 flex-1"
                :placeholder="t('rewardCards.admin.userSearchPlaceholder')"
              />
              <button type="submit" class="btn btn-secondary shrink-0" :disabled="userPickerLoading">
                {{ t('rewardCards.admin.search') }}
              </button>
            </form>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="option in userSortOptions"
                :key="option.value"
                type="button"
                class="btn btn-sm"
                :class="userSort === option.value ? 'btn-primary' : 'btn-secondary'"
                @click="toggleUserSort(option.value)"
              >
                {{ t(option.labelKey) }}
                <span v-if="userSort === option.value" class="ml-1">{{ userOrder === 'desc' ? '↓' : '↑' }}</span>
              </button>
            </div>
          </div>

          <div v-if="userPickerError" role="alert" class="flex items-center justify-center gap-3 p-6 text-sm text-red-600 dark:text-red-400">
            {{ userPickerError }}
            <button type="button" class="btn btn-secondary btn-sm" @click="loadPickerUsers(userPickerPage)">
              {{ t('rewardCards.retry') }}
            </button>
          </div>
          <div v-else-if="userPickerLoading" role="status" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">
            {{ t('rewardCards.admin.pickerUsersLoading') }}
          </div>
          <div v-else-if="!pickerUsers.length" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">
            {{ t('rewardCards.admin.pickerUsersEmpty') }}
          </div>
          <div v-else class="max-h-[52vh] overflow-auto rounded-lg border border-gray-200 dark:border-dark-700">
            <table class="table whitespace-nowrap text-sm">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>{{ t('rewardCards.admin.notes') }}</th>
                  <th>{{ t('rewardCards.admin.account') }}</th>
                  <th class="text-right">{{ t('rewardCards.admin.recentSpend') }}</th>
                  <th class="text-right">{{ t('rewardCards.admin.totalSpend') }}</th>
                  <th class="text-right">{{ t('rewardCards.admin.walletBalance') }}</th>
                  <th>{{ t('rewardCards.admin.actions') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="u in pickerUsers"
                  :key="u.id"
                  class="cursor-pointer hover:bg-gray-50 dark:hover:bg-dark-800/60"
                  :class="Number(form.user) === u.id ? 'bg-primary-50/60 dark:bg-primary-900/20' : ''"
                  @click="selectPickerUser(u)"
                >
                  <td class="font-mono font-semibold">#{{ u.id }}</td>
                  <td class="max-w-44 truncate" :title="u.notes || ''">
                    <span v-if="u.notes" class="font-medium text-amber-600 dark:text-amber-400">{{ u.notes }}</span>
                    <span v-else class="text-gray-400 dark:text-dark-500">{{ t('rewardCards.admin.noNotes') }}</span>
                  </td>
                  <td class="max-w-56">
                    <div class="truncate font-medium" :title="u.email">{{ u.email }}</div>
                    <div v-if="u.username" class="truncate text-xs text-gray-500 dark:text-dark-400">{{ u.username }}</div>
                  </td>
                  <td class="text-right tabular-nums">
                    <div class="font-medium">${{ formatUsd(u.recent_cost) }}</div>
                    <div class="text-xs text-gray-500 dark:text-dark-400">{{ formatCompactTokens(u.recent_tokens) }}</div>
                  </td>
                  <td class="text-right tabular-nums">
                    <div class="font-medium">${{ formatUsd(u.total_cost) }}</div>
                    <div class="text-xs text-gray-500 dark:text-dark-400">{{ formatCompactTokens(u.total_tokens) }}</div>
                  </td>
                  <td class="text-right tabular-nums">${{ formatUsd(u.balance) }}</td>
                  <td>
                    <button
                      type="button"
                      class="btn btn-sm"
                      :class="Number(form.user) === u.id ? 'btn-primary' : 'btn-secondary'"
                      @click.stop="selectPickerUser(u)"
                    >
                      {{ Number(form.user) === u.id ? t('rewardCards.admin.selected') : t('rewardCards.admin.choose') }}
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <Pagination
            v-if="userPickerTotal > userPickerPageSize && !userPickerError"
            :page="userPickerPage"
            :page-size="userPickerPageSize"
            :total="userPickerTotal"
            :show-page-size-selector="false"
            @update:page="loadPickerUsers"
          />
        </div>
      </BaseDialog>

      <!-- Model Picker Dialog -->
      <BaseDialog
        :show="modelPickerOpen"
        :title="t('rewardCards.admin.modelPickerTitle')"
        width="wide"
        @close="modelPickerOpen = false"
      >
        <div class="space-y-4">
          <div class="flex flex-wrap items-center gap-2">
            <form class="flex min-w-0 flex-1 gap-2" @submit.prevent="loadPickerModels">
              <input
                v-model.trim="modelSearch"
                type="search"
                class="input min-w-0 flex-1 font-mono"
                :placeholder="t('rewardCards.admin.modelSearchPlaceholder')"
              />
              <button type="submit" class="btn btn-secondary shrink-0" :disabled="modelPickerLoading">
                {{ t('rewardCards.admin.search') }}
              </button>
            </form>
            <button type="button" class="btn btn-secondary btn-sm" @click="toggleWildcardAll">
              {{ t('rewardCards.admin.selectAllModelsWildcard') }}
            </button>
            <button type="button" class="btn btn-ghost btn-sm" @click="draftModels = []">
              {{ t('rewardCards.admin.clearSelection') }}
            </button>
          </div>

          <div v-if="modelPickerError" role="alert" class="flex items-center justify-center gap-3 p-6 text-sm text-red-600 dark:text-red-400">
            {{ modelPickerError }}
            <button type="button" class="btn btn-secondary btn-sm" @click="loadPickerModels">
              {{ t('rewardCards.retry') }}
            </button>
          </div>
          <div v-else-if="modelPickerLoading" role="status" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">
            {{ t('rewardCards.admin.pickerModelsLoading') }}
          </div>
          <div v-else-if="!filteredPickerModels.length" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">
            {{ t('rewardCards.admin.pickerModelsEmpty') }}
          </div>
          <div v-else class="max-h-[50vh] overflow-auto rounded-lg border border-gray-200 dark:border-dark-700">
            <table class="table whitespace-nowrap text-sm">
              <thead>
                <tr>
                  <th class="w-10"></th>
                  <th>{{ t('rewardCards.admin.modelId') }}</th>
                  <th class="text-right">{{ t('rewardCards.admin.recentRequests') }}</th>
                  <th class="text-right">{{ t('rewardCards.admin.recentTokens') }}</th>
                  <th class="text-right">{{ t('rewardCards.admin.totalTokensCol') }}</th>
                  <th>{{ t('rewardCards.admin.lastUsed') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="m in filteredPickerModels"
                  :key="m.model"
                  class="cursor-pointer hover:bg-gray-50 dark:hover:bg-dark-800/60"
                  :class="draftModels.includes(m.model) ? 'bg-primary-50/60 dark:bg-primary-900/20' : ''"
                  @click="toggleDraftModel(m.model)"
                >
                  <td>
                    <input
                      type="checkbox"
                      class="rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                      :checked="draftModels.includes(m.model)"
                      @click.stop
                      @change="toggleDraftModel(m.model)"
                    />
                  </td>
                  <td class="font-mono font-medium">{{ m.model }}</td>
                  <td class="text-right tabular-nums">{{ m.recent_requests.toLocaleString() }}</td>
                  <td class="text-right tabular-nums">{{ formatCompactTokens(m.recent_tokens) }}</td>
                  <td class="text-right tabular-nums">{{ formatCompactTokens(m.total_tokens) }}</td>
                  <td class="text-xs text-gray-500 dark:text-dark-400">
                    {{ m.last_used_at ? formatDateTime(m.last_used_at) : '—' }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        <template #footer>
          <div class="flex w-full items-center justify-between gap-3">
            <span class="text-sm text-gray-600 dark:text-dark-300">
              {{ t('rewardCards.admin.selectedModelsCount', { count: draftModels.length }) }}
            </span>
            <div class="flex gap-2">
              <button type="button" class="btn btn-secondary" @click="modelPickerOpen = false">
                {{ t('rewardCards.admin.cancel') }}
              </button>
              <button type="button" class="btn btn-primary" @click="applyModelSelection">
                {{ t('rewardCards.admin.confirmSelection') }}
              </button>
            </div>
          </div>
        </template>
      </BaseDialog>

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
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import ETokenGuide from '@/components/rewards/ETokenGuide.vue'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import rewardCardsAPI, {
  type AdminRewardCardQuery,
  type EmailPolicy,
  type ModelTokenCard,
  type RewardCardPickerModel,
  type RewardCardPickerUser,
  type RewardCardPickerUserSort,
  type RewardCardStatus,
  type RewardCardTheme
} from '@/api/rewardCards'
import { useAppStore } from '@/stores/app'
import { cardBalance, cardStatus, cardStatusLabels, UNITS_PER_TOKEN, useCardClock } from '@/stores/rewardCards'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'

const { t } = useI18n()
const app = useAppStore()
const now = useCardClock()
const maxTokens = Math.floor(Number.MAX_SAFE_INTEGER / UNITS_PER_TOKEN)

const tokenPresets = [
  { label: '1M eToken', value: 1_000_000 },
  { label: '5M eToken', value: 5_000_000 },
  { label: '10M eToken', value: 10_000_000 },
  { label: '20M eToken', value: 20_000_000 },
  { label: '50M eToken', value: 50_000_000 }
]

const form = reactive({
  user: '' as number | '',
  title: '',
  displayLabel: '',
  patterns: '',
  platforms: '',
  priority: 0,
  tokens: '' as number | '',
  expiry: '',
  theme: 'obsidian-gold' as RewardCardTheme,
  claim: true,
  popup: true,
  email: 'none' as EmailPolicy
})
const grantError = ref('')
const submitting = ref(false)
const selectedUser = ref<RewardCardPickerUser | null>(null)

function splitList(value: string) {
  return [...new Set(value.split(/[,，\n]/).map(s => s.trim()).filter(Boolean))]
}

const selectedPatterns = computed(() => splitList(form.patterns))
const displayLabelOptions = computed(() => {
  const providers = ['OpenAI', 'Anthropic', 'Gemini', 'DeepSeek']
  const labels = selectedPatterns.value.filter(p => p !== '*' && p.length <= 80)
  return [...new Set([...providers, ...labels])]
})

function removePattern(pattern: string) {
  form.patterns = selectedPatterns.value.filter(p => p !== pattern).join(', ')
}

function formatUsd(val: number) {
  const n = Number.isFinite(val) ? val : 0
  return n >= 100 ? n.toFixed(2) : n >= 1 ? n.toFixed(3) : n.toFixed(4)
}

function formatCompactTokens(tokens: number) {
  const n = Number.isFinite(tokens) ? tokens : 0
  if (n >= 1_000_000_000) return `${(n / 1_000_000_000).toFixed(2)}B`
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`
  return n.toLocaleString()
}

const preview = computed<ModelTokenCard>(() => ({
  id: 0,
  user_id: form.user || 0,
  title: form.title || t('rewardCards.admin.defaultName'),
  display_label: form.displayLabel || undefined,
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
      user_id: Number(form.user),
      title: form.title,
      display_label: form.displayLabel || undefined,
      theme: form.theme,
      model_patterns: patterns,
      platforms: splitList(form.platforms),
      total_tokens: Number(form.tokens),
      priority: Number(form.priority),
      require_claim: form.claim,
      expires_at: expiry?.toISOString() ?? null,
      notify_in_app: form.popup,
      email_policy: form.email
    })
    app.showSuccess(t('rewardCards.admin.granted', { user: card.user_id, id: card.id }))
    form.user = ''
    selectedUser.value = null
    filterUser.value = ''
    filterStatus.value = ''
    applyFilters()
  } catch (err) {
    grantError.value = extractApiErrorMessage(err, t('rewardCards.admin.grantError'))
  } finally {
    submitting.value = false
  }
}

// --- User Picker ---
const userPickerOpen = ref(false)
const userSearch = ref('')
const userSort = ref<RewardCardPickerUserSort>('recent_cost')
const userOrder = ref<'asc' | 'desc'>('desc')
const userPickerPage = ref(1)
const userPickerPageSize = 12
const userPickerTotal = ref(0)
const pickerUsers = ref<RewardCardPickerUser[]>([])
const userPickerLoading = ref(false)
const userPickerError = ref('')
let userPickerReq = 0

const userSortOptions: Array<{ value: RewardCardPickerUserSort; labelKey: string }> = [
  { value: 'recent_cost', labelKey: 'rewardCards.admin.sortRecent' },
  { value: 'total_cost', labelKey: 'rewardCards.admin.sortTotal' },
  { value: 'id', labelKey: 'rewardCards.admin.sortId' }
]

function openUserPicker() {
  userPickerOpen.value = true
  void loadPickerUsers(1)
}

function toggleUserSort(nextSort: RewardCardPickerUserSort) {
  if (userSort.value === nextSort) {
    userOrder.value = userOrder.value === 'desc' ? 'asc' : 'desc'
  } else {
    userSort.value = nextSort
    userOrder.value = nextSort === 'id' ? 'asc' : 'desc'
  }
  void loadPickerUsers(1)
}

async function loadPickerUsers(nextPage: number) {
  const current = ++userPickerReq
  userPickerLoading.value = true
  userPickerError.value = ''
  userPickerPage.value = nextPage
  try {
    const res = await rewardCardsAPI.pickerUsers({
      search: userSearch.value || undefined,
      sort: userSort.value,
      order: userOrder.value,
      page: nextPage,
      page_size: userPickerPageSize
    })
    if (current !== userPickerReq) return
    pickerUsers.value = res.items ?? []
    userPickerTotal.value = res.total ?? 0
  } catch (err) {
    if (current === userPickerReq) {
      userPickerError.value = extractApiErrorMessage(err, t('rewardCards.admin.pickerUsersError'))
    }
  } finally {
    if (current === userPickerReq) userPickerLoading.value = false
  }
}

function selectPickerUser(u: RewardCardPickerUser) {
  form.user = u.id
  selectedUser.value = u
  userPickerOpen.value = false
}

// --- Model Picker ---
const modelPickerOpen = ref(false)
const modelSearch = ref('')
const pickerModels = ref<RewardCardPickerModel[]>([])
const modelPickerLoading = ref(false)
const modelPickerError = ref('')
const draftModels = ref<string[]>([])
let modelPickerReq = 0

const filteredPickerModels = computed(() => {
  const q = modelSearch.value.trim().toLowerCase()
  if (!q) return pickerModels.value
  return pickerModels.value.filter(m => m.model.toLowerCase().includes(q))
})

function openModelPicker() {
  draftModels.value = [...selectedPatterns.value]
  modelPickerOpen.value = true
  void loadPickerModels()
}

async function loadPickerModels() {
  const current = ++modelPickerReq
  modelPickerLoading.value = true
  modelPickerError.value = ''
  try {
    const res = await rewardCardsAPI.pickerModels(modelSearch.value, 200)
    if (current !== modelPickerReq) return
    pickerModels.value = res.items ?? []
  } catch (err) {
    if (current === modelPickerReq) {
      modelPickerError.value = extractApiErrorMessage(err, t('rewardCards.admin.pickerModelsError'))
    }
  } finally {
    if (current === modelPickerReq) modelPickerLoading.value = false
  }
}

function toggleDraftModel(model: string) {
  const list = draftModels.value.filter(m => m !== '*')
  if (list.includes(model)) {
    draftModels.value = list.filter(m => m !== model)
  } else {
    draftModels.value = [...list, model]
  }
}

function toggleWildcardAll() {
  draftModels.value = ['*']
}

function applyModelSelection() {
  form.patterns = draftModels.value.join(', ')
  modelPickerOpen.value = false
}

// --- Grant History ---
const items = ref<ModelTokenCard[]>([])
const filterUser = ref<number | ''>('')
const filterStatus = ref<RewardCardStatus | ''>('')
const pageSize = 20
const page = ref(1)
const total = ref(0)
const loading = ref(false)
const listError = ref('')
const statusStyles = {
  active: 'badge-success',
  pending_claim: 'badge-warning',
  exhausted: 'badge-gray',
  revoked: 'badge-danger',
  expired: 'badge-gray'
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
