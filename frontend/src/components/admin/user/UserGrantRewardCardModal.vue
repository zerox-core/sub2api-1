<template>
  <BaseDialog
    :show="show"
    :title="dialogTitle"
    width="wide"
    :close-on-click-outside="false"
    @close="emit('close')"
  >
    <div v-if="user" class="grid grid-cols-1 gap-6 lg:grid-cols-12">
      <!-- Form -->
      <form id="user-grant-reward-card-form" class="space-y-4 lg:col-span-7" @submit.prevent="submitGrant">
        <!-- Target User Pill -->
        <div
          class="flex items-center justify-between gap-2 rounded-lg border border-gray-200 bg-gray-50 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-800"
        >
          <div class="min-w-0">
            <span class="font-medium text-gray-900 dark:text-white">{{ user.email }}</span>
            <span class="ml-1.5 font-mono text-gray-500">#{{ user.id }}</span>
            <span v-if="user.notes" class="ml-2 text-gray-500 dark:text-dark-400">({{ user.notes }})</span>
          </div>
          <span class="shrink-0 font-mono text-emerald-600 dark:text-emerald-400">
            余额 ${{ user.balance.toFixed(2) }}
          </span>
        </div>

        <!-- Title & Display Label -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="input-label">卡片标题 *</label>
            <input v-model="form.title" type="text" required class="input w-full" placeholder="例如：专属算力奖励卡" />
          </div>
          <div>
            <label class="input-label">卡面展示标签</label>
            <input v-model="form.display_label" type="text" class="input w-full" placeholder="留空默认取首个模型" />
          </div>
        </div>

        <!-- Recharge Quick Estimator -->
        <div class="rounded-lg border border-primary-200/70 bg-primary-50/40 p-3 dark:border-primary-900/40 dark:bg-primary-950/20">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <label class="text-xs font-medium text-primary-800 dark:text-primary-300">
              按充值金额快速估算（可选）
            </label>
            <div class="flex items-center gap-2">
              <input
                v-model="rechargeRmb"
                type="text"
                inputmode="decimal"
                placeholder="输入 RMB 金额"
                class="input h-7 w-28 text-xs"
              />
              <button
                type="button"
                class="btn btn-secondary btn-xs"
                :disabled="!grantSuggestion"
                @click="applySuggestion"
              >
                一键填入
              </button>
            </div>
          </div>
          <p v-if="grantSuggestion" class="mt-1.5 text-[11px] text-primary-700 dark:text-primary-300">
            建议：{{ grantSuggestion.tokens.toLocaleString() }} eToken（{{ grantSuggestion.tokensPerRmb.toLocaleString() }}/元）·
            封顶 ${{ grantSuggestion.maxCoveredCost }}（{{ grantSuggestion.maxCoveredPercent }}%）
          </p>
        </div>

        <!-- eToken & Max Covered Cost -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="input-label">eToken 总额 *</label>
            <input
              v-model.number="form.total_tokens"
              type="number"
              min="1"
              step="1"
              required
              class="input w-full tabular-nums"
            />
            <div class="mt-1.5 flex flex-wrap gap-1">
              <button
                v-for="preset in tokenPresets"
                :key="preset.value"
                type="button"
                class="rounded border border-gray-200 px-1.5 py-0.5 text-[11px] text-gray-600 hover:border-primary-400 hover:text-primary-600 dark:border-dark-600 dark:text-dark-300"
                @click="form.total_tokens = preset.value"
              >
                {{ preset.label }}
              </button>
            </div>
          </div>
          <div>
            <label class="input-label">最高抵扣上限（USD，留空不限）</label>
            <input
              v-model="form.max_covered_cost"
              type="text"
              inputmode="decimal"
              class="input w-full tabular-nums"
              placeholder="留空表示不限美元上限"
            />
            <p v-if="!costCapCheck.valid" class="mt-1 text-xs text-red-500">
              请输入大于 0 且最多 8 位小数的 USD 金额，或留空
            </p>
          </div>
        </div>

        <!-- Model Patterns -->
        <div>
          <label class="input-label">适用模型（逗号或换行分隔，支持通配符 *）*</label>
          <textarea
            v-model="form.model_patterns_text"
            rows="2"
            required
            class="input w-full font-mono text-xs"
            placeholder="例如：gpt-6.3-astra, gpt-6.2-sol"
          />
          <div class="mt-1.5 flex flex-wrap gap-1">
            <button
              v-for="m in quickModels"
              :key="m"
              type="button"
              class="rounded border border-gray-200 px-1.5 py-0.5 font-mono text-[11px] text-gray-600 hover:border-primary-400 hover:text-primary-600 dark:border-dark-600 dark:text-dark-300"
              @click="appendModel(m)"
            >
              + {{ m }}
            </button>
          </div>
        </div>

        <!-- Theme, Priority, Expiry -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div>
            <label class="input-label">卡面主题</label>
            <select v-model="form.theme" class="input w-full">
              <option v-for="th in themeOptions" :key="th.value" :value="th.value">
                {{ th.label }}
              </option>
            </select>
          </div>
          <div>
            <label class="input-label">优先级（越小越先用）</label>
            <input v-model.number="form.priority" type="number" class="input w-full tabular-nums" />
          </div>
          <div>
            <label class="input-label">过期时间（可选）</label>
            <input v-model="form.expires_at" type="datetime-local" class="input w-full" />
          </div>
        </div>

        <!-- Delivery Options -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="input-label">邮件通知策略</label>
            <select v-model="form.email_policy" class="input w-full">
              <option value="none">不发邮件</option>
              <option value="login_email">仅登录邮箱</option>
              <option value="notify_emails">仅通知邮箱</option>
              <option value="both">登录 + 通知邮箱</option>
            </select>
          </div>
          <div class="flex flex-col justify-end gap-2 pb-1">
            <label class="inline-flex cursor-pointer items-center gap-2 text-xs text-gray-700 dark:text-dark-200">
              <input v-model="form.require_claim" type="checkbox" class="rounded border-gray-300" />
              需用户手动领取（不勾选则直接激活）
            </label>
            <label class="inline-flex cursor-pointer items-center gap-2 text-xs text-gray-700 dark:text-dark-200">
              <input v-model="form.notify_in_app" type="checkbox" class="rounded border-gray-300" />
              发送站内通知
            </label>
          </div>
        </div>

        <p v-if="errorMsg" class="text-xs text-red-600 dark:text-red-400" role="alert">
          {{ errorMsg }}
        </p>
      </form>

      <!-- Live Holographic Preview -->
      <div class="flex flex-col justify-between gap-4 lg:col-span-5">
        <div class="space-y-2">
          <div class="text-xs font-medium text-gray-500 dark:text-dark-400">
            后台预览（含内部美元上限，用户侧不会展示美元字段）
          </div>
          <RewardCardHolographic :card="previewCard" :show-cost-cap="true" />
        </div>
        <div class="rounded-lg border border-gray-200 bg-gray-50 p-3 text-xs text-gray-600 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-300">
          <div class="flex justify-between py-0.5">
            <span>发放对象</span>
            <span class="font-medium text-gray-900 dark:text-white">{{ user.email }}</span>
          </div>
          <div class="flex justify-between py-0.5">
            <span>初始状态</span>
            <span>{{ form.require_claim ? '待领取 (pending_claim)' : '直接生效 (active)' }}</span>
          </div>
          <div class="flex justify-between py-0.5">
            <span>成本封顶</span>
            <span>{{ costCapCheck.normalized ? `$${costCapCheck.normalized}` : '不限' }}</span>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" :disabled="submitting" @click="emit('close')">
          取消
        </button>
        <button
          type="submit"
          form="user-grant-reward-card-form"
          class="btn btn-primary"
          :disabled="submitting || !costCapCheck.valid"
        >
          {{ submitting ? '发放中...' : '确认发放奖励卡' }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import rewardCardsAPI, {
  type EmailPolicy,
  type ModelTokenCard,
  type RewardCardTheme
} from '@/api/rewardCards'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import {
  calculateRewardGrantSuggestion,
  validateMaxCoveredCostInput
} from '@/utils/rewardCard'
import type { AdminUser } from '@/types'

const props = defineProps<{
  show: boolean
  user: AdminUser | null
}>()

const emit = defineEmits<{
  close: []
  success: []
}>()

const appStore = useAppStore()

const tokenPresets = [
  { label: '1M', value: 1_000_000 },
  { label: '10M', value: 10_000_000 },
  { label: '50M', value: 50_000_000 },
  { label: '100M', value: 100_000_000 },
  { label: '500M', value: 500_000_000 }
]

const quickModels = ['gpt-6.3-astra', 'gpt-6.2-sol', 'gpt-6.1-sol', 'gpt-6-luna', 'gpt-*', 'claude-*']

const themeOptions: { value: RewardCardTheme; label: string }[] = [
  { value: 'obsidian-gold', label: '曜石鎏金 (obsidian-gold)' },
  { value: 'cyber-cyan', label: '赛博青蓝 (cyber-cyan)' },
  { value: 'aurora-nebula', label: '极光星云 (aurora-nebula)' },
  { value: 'holo-prism', label: '全息棱镜 (holo-prism)' },
  { value: 'emerald-jade', label: '翡翠玉翠 (emerald-jade)' },
  { value: 'crimson-velvet', label: '绯红丝绒 (crimson-velvet)' },
  { value: 'royal-sapphire', label: '皇家蓝宝 (royal-sapphire)' },
  { value: 'rose-titanium', label: '玫瑰钛金 (rose-titanium)' },
  { value: 'titanium-silver', label: '钛银金属 (titanium-silver)' },
  { value: 'amber-sunset', label: '琥珀日落 (amber-sunset)' }
]

const form = reactive({
  title: '专属模型奖励卡',
  display_label: '',
  theme: 'obsidian-gold' as RewardCardTheme,
  model_patterns_text: 'gpt-6.3-astra, gpt-6.2-sol, gpt-6.1-sol',
  total_tokens: 10_000_000,
  max_covered_cost: '',
  priority: 100,
  require_claim: true,
  expires_at: '',
  notify_in_app: true,
  email_policy: 'login_email' as EmailPolicy
})

const rechargeRmb = ref('')
const submitting = ref(false)
const errorMsg = ref('')

const dialogTitle = computed(() =>
  props.user ? `发放奖励卡 · ${props.user.email}` : '发放奖励卡'
)

const grantSuggestion = computed(() => calculateRewardGrantSuggestion(rechargeRmb.value))
const costCapCheck = computed(() => validateMaxCoveredCostInput(form.max_covered_cost))

const parsedModels = computed(() =>
  form.model_patterns_text
    .split(/[\n,，]+/)
    .map((s) => s.trim())
    .filter(Boolean)
)

const previewCard = computed<ModelTokenCard>(() => ({
  id: 0,
  user_id: props.user?.id ?? 0,
  title: form.title.trim() || '专属模型奖励卡',
  display_label: form.display_label.trim() || undefined,
  theme: form.theme,
  model_patterns: parsedModels.value.length ? parsedModels.value : ['gpt-*'],
  platforms: [],
  priority: Number(form.priority) || 100,
  status: form.require_claim ? 'pending_claim' : 'active',
  total_units: Math.max(0, Math.round((Number(form.total_tokens) || 0) * 10)),
  used_units: 0,
  reserved_units: 0,
  max_covered_cost: costCapCheck.value.valid ? costCapCheck.value.normalized : null,
  used_covered_cost: 0,
  reserved_covered_cost: 0,
  expires_at: form.expires_at ? new Date(form.expires_at).toISOString() : null
}))

function applySuggestion() {
  if (!grantSuggestion.value) return
  form.total_tokens = grantSuggestion.value.tokens
  form.max_covered_cost = grantSuggestion.value.maxCoveredCost
}

function appendModel(model: string) {
  const current = parsedModels.value
  if (current.includes(model)) return
  form.model_patterns_text = [...current, model].join(', ')
}

function resetForm() {
  form.title = '专属模型奖励卡'
  form.display_label = ''
  form.theme = 'obsidian-gold'
  form.model_patterns_text = 'gpt-6.3-astra, gpt-6.2-sol, gpt-6.1-sol'
  form.total_tokens = 10_000_000
  form.max_covered_cost = ''
  form.priority = 100
  form.require_claim = true
  form.expires_at = ''
  form.notify_in_app = true
  form.email_policy = 'login_email'
  rechargeRmb.value = ''
  errorMsg.value = ''
}

watch(
  () => props.show,
  (open) => {
    if (open) resetForm()
  }
)

async function submitGrant() {
  if (!props.user || submitting.value) return
  if (!costCapCheck.value.valid) {
    errorMsg.value = '最高抵扣上限格式不正确'
    return
  }
  const models = parsedModels.value
  if (models.length === 0) {
    errorMsg.value = '请至少填写一个适用模型'
    return
  }
  if (!Number.isFinite(form.total_tokens) || form.total_tokens <= 0) {
    errorMsg.value = 'eToken 总额必须大于 0'
    return
  }

  submitting.value = true
  errorMsg.value = ''
  try {
    await rewardCardsAPI.grant({
      user_id: props.user.id,
      title: form.title.trim(),
      display_label: form.display_label.trim() || undefined,
      theme: form.theme,
      model_patterns: models,
      platforms: [],
      total_tokens: Math.round(form.total_tokens),
      max_covered_cost: costCapCheck.value.normalized,
      priority: Number(form.priority) || 100,
      require_claim: form.require_claim,
      initial_status: form.require_claim ? 'pending_claim' : 'active',
      expires_at: form.expires_at ? new Date(form.expires_at).toISOString() : null,
      notify_in_app: form.notify_in_app,
      email_policy: form.email_policy
    })
    appStore.showSuccess(`已向 ${props.user.email} 发放奖励卡「${form.title.trim()}」`)
    emit('success')
    emit('close')
  } catch (err) {
    errorMsg.value = extractApiErrorMessage(err, '发放奖励卡失败')
  } finally {
    submitting.value = false
  }
}
</script>
