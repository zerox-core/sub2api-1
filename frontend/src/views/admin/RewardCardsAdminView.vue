<template>
  <AppLayout>
    <div class="mx-auto max-w-7xl space-y-6 text-gray-900 dark:text-white">
      <!-- Top Header -->
      <header class="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold">{{ t('rewardCards.admin.title') }}</h1>
          <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
            总览全站奖励卡分发统计、SKU 与用户分布，点击任意卡片可查看真实 API 抵扣流水与流转轨迹。
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="loading || summaryLoading"
            @click="refreshAll"
          >
            <Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': loading || summaryLoading }" />
            刷新统计
          </button>
          <button
            type="button"
            class="btn btn-primary"
            @click="showGrantForm = !showGrantForm"
          >
            <Icon name="gift" size="sm" />
            {{ showGrantForm ? '收起发卡表单' : '+ 发放奖励卡' }}
          </button>
        </div>
      </header>

      <!-- Collapsible Grant Form -->
      <form
        v-if="showGrantForm"
        class="card grid overflow-hidden lg:grid-cols-[3fr_2fr]"
        @submit.prevent="grant"
      >
        <fieldset class="min-w-0 space-y-5 p-5 sm:p-6" :disabled="submitting">
          <div class="flex items-center justify-between gap-2">
            <h2 class="text-lg font-semibold">{{ t('rewardCards.admin.grant') }}</h2>
            <button type="button" class="btn btn-ghost btn-sm" @click="showGrantForm = false">收起</button>
          </div>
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
            <div class="min-w-0 sm:col-span-2 rounded-lg border border-primary-200 bg-primary-50/60 p-3 dark:border-primary-900/60 dark:bg-primary-950/20">
              <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <label class="min-w-0">
                  <span class="input-label">{{ t('rewardCards.admin.rechargeAmount') }}</span>
                  <input v-model="form.rechargeRmb" class="input" type="text" inputmode="decimal" placeholder="50" />
                </label>
                <label class="min-w-0">
                  <span class="input-label">{{ t('rewardCards.admin.maxCoveredCost') }}</span>
                  <input v-model="form.maxCoveredCost" class="input" type="text" inputmode="decimal" :placeholder="t('rewardCards.admin.unlimited')" />
                  <span class="input-hint block">{{ t('rewardCards.admin.maxCoveredCostHelp') }}</span>
                </label>
                <div class="flex flex-col justify-end gap-2">
                  <p v-if="grantSuggestion" class="text-xs text-primary-700 dark:text-primary-300">
                    {{ t('rewardCards.admin.suggestion', { tokens: formatCompactTokens(grantSuggestion.tokens), cost: formatCostAmount(grantSuggestion.maxCoveredCost), rate: grantSuggestion.tokensPerRmb.toLocaleString(), percent: grantSuggestion.maxCoveredPercent }) }}
                  </p>
                  <p v-else class="text-xs text-gray-500 dark:text-dark-400">{{ t('rewardCards.admin.suggestionEmpty') }}</p>
                  <button v-if="grantSuggestion" type="button" class="btn btn-secondary btn-sm self-start" @click="applyGrantSuggestion">
                    {{ t('rewardCards.admin.applySuggestion') }}
                  </button>
                </div>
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
              <span class="input-label">发放初始状态</span>
              <select v-model="form.initialStatus" class="input">
                <option value="pending_claim">待领取（默认 · 拆封后进入未启用，可交易或手动启用）</option>
                <option value="active">立即启用（跳过拆封，直接进入 API 抵扣池）</option>
              </select>
            </label>
            <div class="min-w-0">
              <label class="input-label" for="reward-card-theme-select">{{ t('rewardCards.admin.theme') }}</label>
              <select id="reward-card-theme-select" v-model="form.theme" class="input">
                <option v-for="item in themeOptions" :key="item.value" :value="item.value">
                  {{ t(item.labelKey) }}
                </option>
              </select>
              <div class="mt-1.5 flex flex-wrap gap-1.5">
                <button
                  v-for="item in themeOptions"
                  :key="item.value"
                  type="button"
                  :title="t(item.labelKey)"
                  :aria-label="t(item.labelKey)"
                  :aria-pressed="form.theme === item.value"
                  class="h-5 w-5 rounded-full border-2 transition-transform hover:scale-110"
                  :class="form.theme === item.value ? 'scale-110 border-primary-500 ring-2 ring-primary-500/40' : 'border-white/25'"
                  :style="{ background: item.swatch }"
                  @click="form.theme = item.value"
                />
              </div>
            </div>
            <label class="min-w-0">
              <span class="input-label">{{ t('rewardCards.admin.email') }}</span>
              <select v-model="form.email" class="input">
                <option value="none">{{ t('rewardCards.admin.none') }}</option>
                <option value="login_email">{{ t('rewardCards.admin.login') }}</option>
                <option value="notify_emails">{{ t('rewardCards.admin.notify') }}</option>
                <option value="both">{{ t('rewardCards.admin.both') }}</option>
              </select>
            </label>
            <div class="flex items-center gap-3 self-end pb-2 text-sm">
              <Toggle v-model="form.popup" :aria-label="t('rewardCards.admin.inApp')" /> {{ t('rewardCards.admin.inApp') }}
            </div>
          </div>
        </fieldset>
        <div class="flex min-w-0 flex-col justify-center gap-5 bg-gray-50 p-5 dark:bg-dark-900/60 sm:p-6">
          <div class="mx-auto w-full max-w-sm space-y-5">
            <h2 class="text-sm font-medium text-gray-600 dark:text-dark-300">{{ t('rewardCards.admin.preview') }}</h2>
            <RewardCardHolographic :card="preview" :show-cost-cap="true" />
            <p class="text-sm text-gray-600 dark:text-dark-300">
              {{ grantStatusHint }} · {{ form.expiry ? t('rewardCards.expiry', { date: formatDateTime(form.expiry) }) : t('rewardCards.noExpiry') }}
            </p>
            <p v-if="grantError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ grantError }}</p>
            <button type="submit" class="btn btn-primary w-full" :disabled="submitting">
              <Icon name="gift" size="md" /> {{ submitting ? t('rewardCards.admin.granting') : t('rewardCards.admin.grant') }}
            </button>
          </div>
        </div>
      </form>

      <!-- KPI Summary Strip -->
      <section class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        <div class="card p-4">
          <div class="text-xs text-gray-500 dark:text-dark-400">总发卡数</div>
          <div class="mt-1.5 text-2xl font-semibold tabular-nums">
            {{ (summary?.total_cards ?? 0).toLocaleString() }}
          </div>
          <div class="mt-1 text-xs text-gray-400 dark:text-dark-500">
            {{ filterExcludeBots ? '已隐藏种子号' : '含全站卡片' }}
          </div>
        </div>
        <div class="card p-4">
          <div class="text-xs text-gray-500 dark:text-dark-400">封顶卡成本上限</div>
          <div class="mt-1.5 text-2xl font-semibold tabular-nums text-sky-600 dark:text-sky-400">
            {{ formatCostAmount(summary?.total_max_covered_cost) }}
          </div>
          <div class="mt-1 text-xs text-gray-400 dark:text-dark-500">
            封顶已抵扣 {{ formatCostAmount(summary?.capped_used_covered_cost ?? summary?.used_covered_cost) }}
            <template v-if="(summary?.uncapped_cards ?? 0) > 0">
              · 不限额 {{ summary?.uncapped_cards }} 张
            </template>
          </div>
        </div>
        <div class="card p-4">
          <div class="text-xs text-gray-500 dark:text-dark-400">未启用 / 挂单中</div>
          <div class="mt-1.5 flex items-baseline gap-1.5 tabular-nums">
            <span class="text-2xl font-semibold text-primary-600 dark:text-primary-400">{{ (summary?.sealed_cards ?? 0).toLocaleString() }}</span>
            <span class="text-xs text-gray-400">/</span>
            <span class="text-base font-medium text-indigo-600 dark:text-indigo-400">{{ (summary?.listed_cards ?? 0).toLocaleString() }}</span>
          </div>
          <div class="mt-1 text-xs text-gray-400 dark:text-dark-500">可交易流通库存</div>
        </div>
        <div class="card p-4">
          <div class="text-xs text-gray-500 dark:text-dark-400">已启用 / 待领取</div>
          <div class="mt-1.5 flex items-baseline gap-1.5 tabular-nums">
            <span class="text-2xl font-semibold text-emerald-600 dark:text-emerald-400">{{ (summary?.active_cards ?? 0).toLocaleString() }}</span>
            <span class="text-xs text-gray-400">/</span>
            <span class="text-base font-medium text-amber-600 dark:text-amber-400">{{ (summary?.pending_claim_cards ?? 0).toLocaleString() }}</span>
          </div>
          <div class="mt-1 text-xs text-gray-400 dark:text-dark-500">抵扣池激活中</div>
        </div>
        <div class="card p-4">
          <div class="text-xs text-gray-500 dark:text-dark-400">已耗尽 / 过期 / 撤销</div>
          <div class="mt-1.5 text-lg font-semibold tabular-nums text-gray-700 dark:text-dark-200">
            {{ (summary?.exhausted_cards ?? 0).toLocaleString() }} / {{ (summary?.expired_cards ?? 0).toLocaleString() }} / {{ (summary?.revoked_cards ?? 0).toLocaleString() }}
          </div>
          <div class="mt-1 text-xs text-gray-400 dark:text-dark-500">历史终态卡片</div>
        </div>
        <div class="card p-4">
          <div class="text-xs text-gray-500 dark:text-dark-400">总发放 eToken</div>
          <div class="mt-1.5 text-2xl font-semibold tabular-nums">
            {{ formatCompactTokens((summary?.total_units ?? 0) / UNITS_PER_TOKEN) }}
          </div>
          <div class="mt-1 text-xs text-gray-400 dark:text-dark-500">
            剩余 {{ formatCompactTokens((summary?.remaining_units ?? 0) / UNITS_PER_TOKEN) }}
          </div>
        </div>
        <div class="card p-4">
          <div class="text-xs text-gray-500 dark:text-dark-400">真实已消耗 eToken</div>
          <div class="mt-1.5 text-2xl font-semibold tabular-nums text-emerald-600 dark:text-emerald-400">
            {{ formatCompactTokens((summary?.used_units ?? 0) / UNITS_PER_TOKEN) }}
          </div>
          <div class="mt-1 text-xs text-gray-400 dark:text-dark-500">
            消耗率 {{ overallUsageRate }}% · {{ (summary?.total_ledger_entries ?? 0).toLocaleString() }} 笔流水
          </div>
        </div>
      </section>

      <!-- Global Filter Bar + Sub-tabs -->
      <section class="card overflow-hidden">
        <header class="space-y-4 border-b border-gray-200 p-5 dark:border-dark-700">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <nav class="flex flex-wrap gap-2">
              <button
                type="button"
                class="btn btn-sm"
                :class="activeTab === 'cards' ? 'btn-primary' : 'btn-secondary'"
                @click="activeTab = 'cards'"
              >
                卡片明细与流水
                <span class="ml-1 rounded-full bg-black/10 px-1.5 text-xs tabular-nums dark:bg-white/10">{{ total }}</span>
              </button>
              <button
                type="button"
                class="btn btn-sm"
                :class="activeTab === 'sku' ? 'btn-primary' : 'btn-secondary'"
                @click="activeTab = 'sku'"
              >
                按 SKU / 型号统计
                <span class="ml-1 rounded-full bg-black/10 px-1.5 text-xs tabular-nums dark:bg-white/10">{{ summary?.by_sku?.length ?? 0 }}</span>
              </button>
              <button
                type="button"
                class="btn btn-sm"
                :class="activeTab === 'users' ? 'btn-primary' : 'btn-secondary'"
                @click="activeTab = 'users'"
              >
                按用户分发统计
                <span class="ml-1 rounded-full bg-black/10 px-1.5 text-xs tabular-nums dark:bg-white/10">{{ summary?.by_user?.length ?? 0 }}</span>
              </button>
            </nav>

            <label class="inline-flex cursor-pointer items-center gap-2 text-sm text-gray-600 dark:text-dark-300">
              <input
                v-model="filterExcludeBots"
                type="checkbox"
                class="rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                @change="applyFilters"
              />
              <span>隐藏种子号</span>
            </label>
          </div>

          <form class="flex flex-wrap items-center gap-2" @submit.prevent="applyFilters">
            <input
              v-model.trim="filterSearch"
              type="search"
              class="input min-w-52 flex-1"
              placeholder="搜索卡号 / 标题 / SKU / 用户名 / 邮箱 / 用户 ID…"
            />
            <input
              v-model="filterUser"
              type="number"
              :aria-label="t('rewardCards.admin.filterUser')"
              min="1"
              :max="Number.MAX_SAFE_INTEGER"
              class="input w-28"
              :placeholder="t('rewardCards.admin.user')"
            />
            <select v-model="filterStatus" class="input w-36" :aria-label="t('rewardCards.admin.filterStatus')">
              <option value="">{{ t('rewardCards.admin.allStatuses') }}</option>
              <option v-for="(label, status) in cardStatusLabels" :key="status" :value="status">{{ t(label) }}</option>
            </select>
            <button type="submit" class="btn btn-secondary" :disabled="loading">{{ t('rewardCards.admin.search') }}</button>
            <button
              v-if="hasActiveFilters"
              type="button"
              class="btn btn-ghost btn-sm"
              @click="resetFilters"
            >
              重置筛选
            </button>
          </form>

          <div v-if="filterSKU" class="flex items-center gap-2 text-xs">
            <span class="text-gray-500 dark:text-dark-400">当前 SKU 筛选：</span>
            <span class="inline-flex items-center gap-1 rounded-full bg-primary-50 px-2.5 py-0.5 font-mono text-primary-700 dark:bg-primary-900/30 dark:text-primary-300">
              {{ filterSKU }}
              <button type="button" class="hover:text-red-500" @click="filterSKU = ''; applyFilters()">×</button>
            </span>
          </div>
        </header>

        <!-- Tab 1: Card List & Real Usage Ledger -->
        <template v-if="activeTab === 'cards'">
          <div v-if="listError" role="alert" class="flex items-center justify-center gap-3 p-6 text-sm text-red-600 dark:text-red-400">
            {{ listError }} <button class="btn btn-secondary btn-sm" @click="load(page)">{{ t('rewardCards.retry') }}</button>
          </div>
          <div v-else-if="loading" role="status" class="p-8 text-center text-sm">{{ t('rewardCards.admin.loading') }}</div>
          <div v-else-if="!items.length" class="p-8 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('rewardCards.admin.empty') }}</div>
          <div v-else class="overflow-x-auto">
            <table class="table whitespace-nowrap text-sm">
              <thead>
                <tr>
                  <th>{{ t('rewardCards.admin.card') }}</th>
                  <th>持卡用户</th>
                  <th>{{ t('rewardCards.models') }}</th>
                  <th>已用 / 剩余 / 总额 (eToken)</th>
                  <th>{{ t('rewardCards.admin.status') }}</th>
                  <th>流水</th>
                  <th>{{ t('rewardCards.admin.expires') }}</th>
                  <th>{{ t('rewardCards.admin.actions') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="card in items" :key="card.id">
                  <td>
                    <div class="max-w-52 truncate font-medium" :title="card.title">{{ card.title }}</div>
                    <div class="flex items-center gap-1.5 font-mono text-xs text-gray-500 dark:text-dark-400">
                      <span>{{ card.card_code?.trim() || ('#' + card.id) }}</span>
                      <span v-if="card.sku_code" class="rounded bg-gray-100 px-1 text-[10px] dark:bg-dark-800">{{ card.sku_code }}</span>
                    </div>
                  </td>
                  <td>
                    <div class="flex items-center gap-1.5">
                      <button
                        type="button"
                        class="font-mono text-xs font-semibold text-primary-600 hover:underline dark:text-primary-400"
                        @click="filterByUser(card.user_id)"
                      >
                        #{{ card.user_id }}
                      </button>
                      <span v-if="card.is_seed_bot" class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-300">种子</span>
                    </div>
                    <div class="max-w-40 truncate text-xs text-gray-500 dark:text-dark-400" :title="card.user_email || card.username">
                      {{ card.username || card.user_email || '—' }}
                    </div>
                  </td>
                  <td class="max-w-44 truncate font-mono text-xs" :title="card.model_patterns.join(', ')">
                    {{ card.display_label || card.model_patterns.join(', ') }}
                  </td>
                  <td class="tabular-nums">
                    <div class="text-xs">
                      <span class="font-medium text-emerald-600 dark:text-emerald-400">{{ formatCompactTokens(card.used_units / UNITS_PER_TOKEN) }}</span>
                      <span class="text-gray-400"> / </span>
                      <span>{{ formatCompactTokens(cardBalance(card).remaining) }}</span>
                      <span class="text-gray-400"> / {{ formatCompactTokens(cardBalance(card).total) }}</span>
                    </div>
                    <div class="mt-1 h-1.5 w-28 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                      <div
                        class="h-full rounded-full bg-emerald-500"
                        :style="{ width: cardUsedPercent(card) + '%' }"
                      />
                    </div>
                    <div class="mt-1 text-[11px] text-sky-700 dark:text-sky-300">
                      {{ formatCostAmount(card.used_covered_cost) }} /
                      <span v-if="card.max_covered_cost != null">{{ formatCostAmount(card.max_covered_cost) }}</span>
                      <span v-else>{{ t('rewardCards.costCap.unlimited') }}</span>
                    </div>
                  </td>
                  <td>
                    <span class="badge" :class="statusStyleFor(cardStatus(card, now))">
                      {{ t(cardStatusLabelKey(cardStatus(card, now))) }}
                    </span>
                  </td>
                  <td class="tabular-nums">
                    <button
                      type="button"
                      class="btn btn-secondary btn-sm"
                      @click="openAdminLedger(card)"
                    >
                      真实流水
                      <span v-if="card.ledger_count > 0" class="ml-1 rounded-full bg-emerald-500/15 px-1.5 text-xs text-emerald-700 dark:text-emerald-300">
                        {{ card.ledger_count }}
                      </span>
                    </button>
                  </td>
                  <td class="text-xs text-gray-500 dark:text-dark-400">
                    {{ card.expires_at ? formatDateTime(card.expires_at) : t('rewardCards.noExpiry') }}
                  </td>
                  <td>
                    <button
                      v-if="canRevoke(card)"
                      class="text-xs text-red-600 hover:underline dark:text-red-400"
                      @click="revokeTarget = card"
                    >
                      {{ t('rewardCards.admin.revoke') }}
                    </button>
                    <span v-else class="text-gray-400">—</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <Pagination
            v-if="total > pageSize && !listError"
            :page="page"
            :page-size="pageSize"
            :total="total"
            :show-page-size-selector="false"
            @update:page="load"
          />
        </template>

        <!-- Tab 2: By SKU / Model Breakdown -->
        <template v-else-if="activeTab === 'sku'">
          <div v-if="summaryLoading" class="p-8 text-center text-sm text-gray-500">正在加载 SKU 统计…</div>
          <div v-else-if="!summary?.by_sku?.length" class="p-8 text-center text-sm text-gray-500">暂无 SKU 分布数据</div>
          <div v-else class="overflow-x-auto">
            <table class="table whitespace-nowrap text-sm">
              <thead>
                <tr>
                  <th>SKU / 标签</th>
                  <th class="text-right">总张数</th>
                  <th class="text-right">未启用</th>
                  <th class="text-right">挂单中</th>
                  <th class="text-right">已启用</th>
                  <th class="text-right">已耗尽</th>
                  <th class="text-right">总发放 eToken</th>
                  <th class="text-right">真实已消耗</th>
                  <th class="text-right">成本上限 / 已抵扣</th>
                  <th class="text-right">消耗率</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in summary.by_sku" :key="row.sku_code || row.display_label">
                  <td>
                    <div class="font-medium">{{ row.display_label || row.sku_code || '未分类' }}</div>
                    <div v-if="row.sku_code" class="font-mono text-xs text-gray-500 dark:text-dark-400">{{ row.sku_code }}</div>
                  </td>
                  <td class="text-right font-semibold tabular-nums">{{ row.total_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums text-primary-600 dark:text-primary-400">{{ row.sealed_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums text-indigo-600 dark:text-indigo-400">{{ row.listed_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums text-emerald-600 dark:text-emerald-400">{{ row.active_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums text-gray-500">{{ row.exhausted_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums">{{ formatCompactTokens(row.total_units / UNITS_PER_TOKEN) }}</td>
                  <td class="text-right tabular-nums text-emerald-600 dark:text-emerald-400">{{ formatCompactTokens(row.used_units / UNITS_PER_TOKEN) }}</td>
                  <td class="text-right tabular-nums text-sky-700 dark:text-sky-300">
                    <span v-if="row.max_covered_cost != null">{{ formatCostAmount(row.max_covered_cost) }}</span>
                    <span v-else>{{ t('rewardCards.costCap.unlimited') }}</span>
                    / {{ formatCostAmount(row.used_covered_cost) }}
                  </td>
                  <td class="text-right tabular-nums">{{ calcRate(row.used_units, row.total_units) }}%</td>
                  <td>
                    <button type="button" class="btn btn-secondary btn-sm" @click="filterBySKU(row.sku_code)">查看卡片</button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>

        <!-- Tab 3: By User Distribution -->
        <template v-else-if="activeTab === 'users'">
          <div v-if="summaryLoading" class="p-8 text-center text-sm text-gray-500">正在加载用户分发统计…</div>
          <div v-else-if="!summary?.by_user?.length" class="p-8 text-center text-sm text-gray-500">暂无用户分发数据</div>
          <div v-else class="overflow-x-auto">
            <table class="table whitespace-nowrap text-sm">
              <thead>
                <tr>
                  <th>用户</th>
                  <th class="text-right">总张数</th>
                  <th class="text-right">未启用</th>
                  <th class="text-right">挂单中</th>
                  <th class="text-right">已启用</th>
                  <th class="text-right">总发放 eToken</th>
                  <th class="text-right">真实已消耗</th>
                  <th class="text-right">消耗率</th>
                  <th>最近发卡</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="u in summary.by_user" :key="u.user_id">
                  <td>
                    <div class="flex items-center gap-1.5">
                      <span class="font-mono font-semibold">#{{ u.user_id }}</span>
                      <span class="font-medium">{{ u.username || u.user_email || '—' }}</span>
                      <span v-if="u.is_seed_bot" class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-300">种子</span>
                    </div>
                    <div v-if="u.user_email && u.username" class="text-xs text-gray-500 dark:text-dark-400">{{ u.user_email }}</div>
                  </td>
                  <td class="text-right font-semibold tabular-nums">{{ u.total_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums text-primary-600 dark:text-primary-400">{{ u.sealed_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums text-indigo-600 dark:text-indigo-400">{{ u.listed_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums text-emerald-600 dark:text-emerald-400">{{ u.active_cards.toLocaleString() }}</td>
                  <td class="text-right tabular-nums">{{ formatCompactTokens(u.total_units / UNITS_PER_TOKEN) }}</td>
                  <td class="text-right tabular-nums text-emerald-600 dark:text-emerald-400">{{ formatCompactTokens(u.used_units / UNITS_PER_TOKEN) }}</td>
                  <td class="text-right tabular-nums">{{ calcRate(u.used_units, u.total_units) }}%</td>
                  <td class="text-xs text-gray-500 dark:text-dark-400">{{ u.last_granted_at ? formatDateTime(u.last_granted_at) : '—' }}</td>
                  <td>
                    <button type="button" class="btn btn-secondary btn-sm" @click="filterByUser(u.user_id)">查看明细</button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
      </section>

      <!-- Admin Real Usage Ledger & Circulation Drawer -->
      <Teleport to="body">
        <dialog
          ref="ledgerDrawer"
          aria-labelledby="admin-ledger-heading"
          class="admin-ledger ml-auto mr-0 h-full max-h-full w-full max-w-xl flex-col bg-white text-gray-900 shadow-2xl backdrop:bg-black/50 open:flex dark:bg-dark-900 dark:text-white"
          @close="clearAdminLedger"
          @click.self="ledgerDrawer?.close()"
        >
          <div v-if="activeLedgerCard" class="flex min-h-0 flex-1 flex-col">
            <header class="border-b border-gray-200 p-5 dark:border-dark-700">
              <div class="flex items-center justify-between gap-3">
                <h2 id="admin-ledger-heading" class="text-lg font-semibold">奖励卡真实使用流水</h2>
                <button type="button" class="btn btn-ghost btn-icon" aria-label="关闭" @click="ledgerDrawer?.close()">
                  <Icon name="x" size="md" />
                </button>
              </div>
              <div class="mt-2 flex flex-wrap items-center gap-2 text-sm">
                <span class="font-medium">{{ activeLedgerCard.title }}</span>
                <span class="font-mono text-xs text-gray-500 dark:text-dark-400">{{ activeLedgerCard.card_code || ('#' + activeLedgerCard.id) }}</span>
                <span class="badge" :class="statusStyleFor(cardStatus(activeLedgerCard, now))">
                  {{ t(cardStatusLabelKey(cardStatus(activeLedgerCard, now))) }}
                </span>
              </div>
              <div class="mt-2 grid grid-cols-3 gap-2 rounded-lg bg-gray-50 p-3 text-xs dark:bg-dark-800/70">
                <div>
                  <div class="text-gray-500 dark:text-dark-400">当前持卡人</div>
                  <div class="mt-0.5 truncate font-medium">#{{ activeLedgerCard.user_id }} {{ activeLedgerCard.username || activeLedgerCard.user_email || '' }}</div>
                </div>
                <div>
                  <div class="text-gray-500 dark:text-dark-400">已消耗 / 总额度</div>
                  <div class="mt-0.5 font-mono font-medium">
                    {{ formatCompactTokens(activeLedgerCard.used_units / UNITS_PER_TOKEN) }} / {{ formatCompactTokens(activeLedgerCard.total_units / UNITS_PER_TOKEN) }}
                  </div>
                </div>
                <div>
                  <div class="text-gray-500 dark:text-dark-400">抵扣流水笔数</div>
                  <div class="mt-0.5 font-mono font-semibold text-emerald-600 dark:text-emerald-400">{{ ledgerTotal }} 笔</div>
                </div>
              </div>
              <div class="mt-3 flex gap-2">
                <button
                  type="button"
                  class="btn btn-sm"
                  :class="ledgerTab === 'usage' ? 'btn-primary' : 'btn-secondary'"
                  @click="ledgerTab = 'usage'"
                >
                  API 抵扣流水 ({{ ledgerTotal }})
                </button>
                <button
                  type="button"
                  class="btn btn-sm"
                  :class="ledgerTab === 'events' ? 'btn-primary' : 'btn-secondary'"
                  @click="ledgerTab = 'events'"
                >
                  流转与生命周期 ({{ ledgerEvents.length }})
                </button>
              </div>
            </header>

            <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 py-3 text-sm">
              <div v-if="ledgerError" class="space-y-3 py-8 text-center text-red-600 dark:text-red-400" role="alert">
                <p>{{ ledgerError }}</p>
                <button type="button" class="btn btn-secondary btn-sm" @click="loadAdminLedger(ledgerPage)">重试</button>
              </div>
              <p v-else-if="ledgerLoading" role="status" class="py-8 text-center text-gray-500">正在加载真实流水…</p>

              <!-- Real API Deduction Ledger -->
              <template v-else-if="ledgerTab === 'usage'">
                <p v-if="!ledgerEntries.length" class="py-10 text-center text-gray-500 dark:text-dark-400">
                  该卡片暂无真实 API 抵扣记录（未启用或尚未触发模型调用）。
                </p>
                <ul v-else class="divide-y divide-gray-100 dark:divide-dark-700">
                  <li v-for="entry in ledgerEntries" :key="entry.id" class="py-3.5">
                    <div class="flex items-start justify-between gap-3">
                      <div class="min-w-0">
                        <div class="truncate font-mono text-xs font-semibold text-gray-900 dark:text-white">
                          {{ entry.effective_billing_model || entry.requested_model || 'unknown' }}
                        </div>
                        <div class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
                          {{ formatDateTime(entry.created_at) }} · Key #{{ entry.api_key_id }} · 用户 #{{ entry.user_id }}
                        </div>
                      </div>
                      <div class="shrink-0 text-right tabular-nums">
                        <div class="font-mono text-xs font-semibold text-emerald-600 dark:text-emerald-400">
                          −{{ (entry.units_deducted / UNITS_PER_TOKEN).toLocaleString() }} eToken
                        </div>
                        <div class="text-xs text-gray-500 dark:text-dark-400">
                          抵扣 {{ formatLedgerCostAmount(entry.covered_cost) }}
                        </div>
                      </div>
                    </div>
                    <div class="mt-1.5 flex flex-wrap items-center justify-between gap-2 text-[11px] text-gray-500 dark:text-dark-400">
                      <span class="truncate font-mono" :title="entry.request_id">Req: {{ entry.request_id }}</span>
                      <span class="tabular-nums">扣后剩余 {{ (entry.remaining_after / UNITS_PER_TOKEN).toLocaleString() }} eToken</span>
                    </div>
                  </li>
                </ul>
              </template>

              <!-- Circulation / Lifecycle Timeline -->
              <template v-else>
                <p v-if="!ledgerEvents.length" class="py-10 text-center text-gray-500 dark:text-dark-400">暂无流转事件</p>
                <ul v-else class="space-y-3 py-2">
                  <li
                    v-for="(ev, idx) in ledgerEvents"
                    :key="idx"
                    class="rounded-lg border border-gray-200 p-3 dark:border-dark-700"
                  >
                    <div class="flex items-center justify-between gap-2">
                      <span class="font-medium">{{ ev.summary }}</span>
                      <span class="text-xs text-gray-500 dark:text-dark-400">{{ formatDateTime(ev.created_at) }}</span>
                    </div>
                    <div class="mt-1 flex flex-wrap gap-3 text-xs text-gray-500 dark:text-dark-400">
                      <span v-if="ev.actor_id">发起/持有人: #{{ ev.actor_id }} {{ ev.actor_name }}</span>
                      <span v-if="ev.peer_id">对手方: #{{ ev.peer_id }} {{ ev.peer_name }}</span>
                    </div>
                  </li>
                </ul>
              </template>
            </div>

            <Pagination
              v-if="ledgerTab === 'usage' && ledgerTotal > ledgerPageSize"
              :page="ledgerPage"
              :page-size="ledgerPageSize"
              :total="ledgerTotal"
              :show-page-size-selector="false"
              @update:page="loadAdminLedger"
            />
          </div>
        </dialog>
      </Teleport>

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
  type AdminRewardCardEvent,
  type AdminRewardCardItem,
  type AdminRewardCardQuery,
  type AdminRewardCardSummary,
  type EmailPolicy,
  type ModelTokenCard,
  type ModelTokenCardLedger,
  type RewardCardPickerModel,
  type RewardCardPickerUser,
  type RewardCardPickerUserSort,
  type RewardCardStatus,
  type RewardCardTheme
} from '@/api/rewardCards'
import { useAppStore } from '@/stores/app'
import { cardBalance, cardStatus, cardStatusLabelKey, cardStatusLabels, UNITS_PER_TOKEN, useCardClock } from '@/stores/rewardCards'
import { extractApiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'
import {
  calculateRewardGrantSuggestion,
  formatCostAmount,
  formatLedgerCostAmount,
  validateMaxCoveredCostInput
} from '@/utils/rewardCard'

const { t } = useI18n()
const app = useAppStore()
const now = useCardClock()
const maxTokens = Math.floor(Number.MAX_SAFE_INTEGER / UNITS_PER_TOKEN)

const showGrantForm = ref(false)
const activeTab = ref<'cards' | 'sku' | 'users'>('cards')

const tokenPresets = [
  { label: '100K eToken', value: 100_000 },
  { label: '200K eToken', value: 200_000 },
  { label: '1M eToken', value: 1_000_000 },
  { label: '5M eToken', value: 5_000_000 },
  { label: '10M eToken', value: 10_000_000 }
]

const themeOptions: Array<{ value: RewardCardTheme; labelKey: string; swatch: string }> = [
  { value: 'obsidian-gold', labelKey: 'rewardCards.admin.gold', swatch: 'linear-gradient(135deg, #111116 15%, #ffda87 100%)' },
  { value: 'holo-prism', labelKey: 'rewardCards.admin.prism', swatch: 'linear-gradient(135deg, #181336 10%, #ffbee9 60%, #86ffef 100%)' },
  { value: 'cyber-cyan', labelKey: 'rewardCards.admin.cyan', swatch: 'linear-gradient(135deg, #031b2c 15%, #73fffa 100%)' },
  { value: 'emerald-jade', labelKey: 'rewardCards.admin.emerald', swatch: 'linear-gradient(135deg, #051c16 15%, #6ef7c8 75%, #d9ff8f 100%)' },
  { value: 'crimson-velvet', labelKey: 'rewardCards.admin.crimson', swatch: 'linear-gradient(135deg, #1f080f 15%, #ff9eb5 70%, #ffd27d 100%)' },
  { value: 'royal-sapphire', labelKey: 'rewardCards.admin.sapphire', swatch: 'linear-gradient(135deg, #07122c 15%, #3b82f6 65%, #e0f2fe 100%)' },
  { value: 'rose-titanium', labelKey: 'rewardCards.admin.rose', swatch: 'linear-gradient(135deg, #1d1218 15%, #f6c1cf 75%, #ffe8d6 100%)' },
  { value: 'titanium-silver', labelKey: 'rewardCards.admin.silver', swatch: 'linear-gradient(135deg, #14161c 15%, #cbd5e1 75%, #ffffff 100%)' },
  { value: 'amber-sunset', labelKey: 'rewardCards.admin.sunset', swatch: 'linear-gradient(135deg, #1f1006 15%, #f97316 65%, #fef08a 100%)' },
  { value: 'aurora-nebula', labelKey: 'rewardCards.admin.aurora', swatch: 'linear-gradient(135deg, #0c0a24 10%, #5eead4 55%, #c084fc 100%)' }
]

const form = reactive({
  user: '' as number | '',
  title: '',
  displayLabel: '',
  patterns: '',
  platforms: '',
  priority: 0,
  tokens: '' as number | '',
  rechargeRmb: '',
  maxCoveredCost: '',
  expiry: '',
  theme: 'obsidian-gold' as RewardCardTheme,
  initialStatus: 'pending_claim' as 'pending_claim' | 'active',
  popup: true,
  email: 'none' as EmailPolicy
})
const grantError = ref('')
const submitting = ref(false)
const selectedUser = ref<RewardCardPickerUser | null>(null)
const grantSuggestion = computed(() => calculateRewardGrantSuggestion(form.rechargeRmb))

function applyGrantSuggestion() {
  if (!grantSuggestion.value) return
  form.tokens = grantSuggestion.value.tokens
  form.maxCoveredCost = grantSuggestion.value.maxCoveredCost
}

function splitList(value: string) {
  return [...new Set(value.split(/[,，\n]/).map(s => s.trim()).filter(Boolean))]
}

const selectedPatterns = computed(() => splitList(form.patterns))
const displayLabelOptions = computed(() => {
  const providers = ['OpenAI', 'Anthropic', 'Gemini', 'DeepSeek', 'GPT-6-Luna']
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
  return Math.round(n).toLocaleString()
}

function calcRate(used: number, totalUnits: number) {
  if (!totalUnits || totalUnits <= 0) return '0.0'
  return ((used * 100) / totalUnits).toFixed(1)
}

function cardUsedPercent(card: ModelTokenCard) {
  if (!card.total_units || card.total_units <= 0) return 0
  return Math.min(100, Math.round((card.used_units * 100) / card.total_units))
}

const grantStatusHint = computed(() => {
  if (form.initialStatus === 'pending_claim') return '用户拆封领取后进入未启用状态（可交易或手动启用）'
  return '发放后立即进入 API 抵扣池'
})

const maxCoveredCostCheck = computed(() => validateMaxCoveredCostInput(form.maxCoveredCost))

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
  max_covered_cost: maxCoveredCostCheck.value.valid ? maxCoveredCostCheck.value.normalized : null,
  used_covered_cost: 0,
  reserved_covered_cost: 0,
  priority: form.priority,
  status: form.initialStatus,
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
  if (!maxCoveredCostCheck.value.valid) {
    grantError.value = t('rewardCards.admin.costCapError')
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
      max_covered_cost: maxCoveredCostCheck.value.normalized,
      priority: Number(form.priority),
      require_claim: form.initialStatus === 'pending_claim',
      initial_status: form.initialStatus,
      expires_at: expiry?.toISOString() ?? null,
      notify_in_app: form.popup,
      email_policy: form.email
    })
    app.showSuccess(t('rewardCards.admin.granted', { user: card.user_id, id: card.id }))
    form.user = ''
    form.tokens = ''
    form.rechargeRmb = ''
    form.maxCoveredCost = ''
    selectedUser.value = null
    showGrantForm.value = false
    refreshAll()
  } catch (err) {
    grantError.value = extractApiErrorMessage(err, t('rewardCards.admin.grantError'))
  } finally {
    submitting.value = false
  }
}

// --- Summary & Filters ---
const summary = ref<AdminRewardCardSummary | null>(null)
const summaryLoading = ref(false)
const overallUsageRate = computed(() => calcRate(summary.value?.used_units ?? 0, summary.value?.total_units ?? 0))

const items = ref<AdminRewardCardItem[]>([])
const filterSearch = ref('')
const filterUser = ref<number | ''>('')
const filterStatus = ref<RewardCardStatus | ''>('')
const filterSKU = ref('')
const filterExcludeBots = ref(false)
const pageSize = 20
const page = ref(1)
const total = ref(0)
const loading = ref(false)
const listError = ref('')

const statusStyles: Record<string, string> = {
  sealed: 'badge-primary',
  listed: 'badge-info',
  active: 'badge-success',
  pending_claim: 'badge-warning',
  exhausted: 'badge-gray',
  revoked: 'badge-danger',
  expired: 'badge-gray'
}

function statusStyleFor(status: string) {
  return statusStyles[status] ?? 'badge-gray'
}

const hasActiveFilters = computed(() =>
  Boolean(filterSearch.value || filterUser.value || filterStatus.value || filterSKU.value || filterExcludeBots.value)
)

function buildFilterQuery(): Omit<AdminRewardCardQuery, 'page' | 'page_size'> {
  return {
    user_id: filterUser.value ? Number(filterUser.value) : undefined,
    status: filterStatus.value || undefined,
    sku_code: filterSKU.value || undefined,
    search: filterSearch.value || undefined,
    exclude_seed_bots: filterExcludeBots.value || undefined
  }
}

let listReq = 0
let summaryReq = 0

function applyFilters() {
  void loadSummary()
  void load(1)
}

function resetFilters() {
  filterSearch.value = ''
  filterUser.value = ''
  filterStatus.value = ''
  filterSKU.value = ''
  filterExcludeBots.value = false
  applyFilters()
}

function filterByUser(userId: number) {
  filterUser.value = userId
  activeTab.value = 'cards'
  applyFilters()
}

function filterBySKU(sku: string) {
  filterSKU.value = sku
  activeTab.value = 'cards'
  applyFilters()
}

function refreshAll() {
  void loadSummary()
  void load(page.value)
}

async function loadSummary() {
  const current = ++summaryReq
  summaryLoading.value = true
  try {
    const res = await rewardCardsAPI.adminSummary(buildFilterQuery())
    if (current === summaryReq) summary.value = res
  } catch {
    // Keep existing summary visible on transient refresh error
  } finally {
    if (current === summaryReq) summaryLoading.value = false
  }
}

async function load(next: number) {
  const current = ++listReq
  loading.value = true
  listError.value = ''
  page.value = next
  try {
    const result = await rewardCardsAPI.adminList({ ...buildFilterQuery(), page: next, page_size: pageSize })
    if (current !== listReq) return
    items.value = result.items ?? []
    total.value = result.total
    const lastPage = Math.max(1, Math.ceil(total.value / pageSize))
    if (next > lastPage) void load(lastPage)
  } catch (err) {
    if (current === listReq) listError.value = extractApiErrorMessage(err, t('rewardCards.admin.loadError'))
  } finally {
    if (current === listReq) loading.value = false
  }
}

// --- Admin Real Usage Ledger Drawer ---
const ledgerDrawer = ref<HTMLDialogElement>()
const activeLedgerCard = ref<AdminRewardCardItem | null>(null)
const ledgerTab = ref<'usage' | 'events'>('usage')
const ledgerEntries = ref<ModelTokenCardLedger[]>([])
const ledgerEvents = ref<AdminRewardCardEvent[]>([])
const ledgerTotal = ref(0)
const ledgerPage = ref(1)
const ledgerPageSize = 30
const ledgerLoading = ref(false)
const ledgerError = ref('')
let ledgerReq = 0

function openAdminLedger(card: AdminRewardCardItem) {
  activeLedgerCard.value = card
  ledgerTab.value = 'usage'
  ledgerDrawer.value?.showModal()
  void loadAdminLedger(1)
}

function clearAdminLedger() {
  ledgerReq++
  activeLedgerCard.value = null
  ledgerEntries.value = []
  ledgerEvents.value = []
  ledgerTotal.value = 0
}

async function loadAdminLedger(next: number) {
  if (!activeLedgerCard.value) return
  const current = ++ledgerReq
  ledgerLoading.value = true
  ledgerError.value = ''
  ledgerPage.value = next
  try {
    const detail = await rewardCardsAPI.adminLedger(
      activeLedgerCard.value.id,
      ledgerPageSize,
      (next - 1) * ledgerPageSize
    )
    if (current !== ledgerReq) return
    activeLedgerCard.value = detail.card
    ledgerEntries.value = detail.ledgers ?? []
    ledgerTotal.value = detail.total_ledgers ?? 0
    ledgerEvents.value = detail.events ?? []
  } catch (err) {
    if (current === ledgerReq) ledgerError.value = extractApiErrorMessage(err, t('rewardCards.ledgerError'))
  } finally {
    if (current === ledgerReq) ledgerLoading.value = false
  }
}

// --- Revoke ---
const revokeTarget = ref<AdminRewardCardItem | null>(null)
const revoking = ref(false)

function canRevoke(card: ModelTokenCard) {
  const status = cardStatus(card, now.value)
  return status === 'pending_claim' || status === 'active' || status === 'sealed'
}

async function revoke() {
  if (!revokeTarget.value || revoking.value) return
  revoking.value = true
  try {
    const result = await rewardCardsAPI.revoke(revokeTarget.value.id)
    if (!result.ok) throw new Error(t('rewardCards.admin.revokeError'))
    revokeTarget.value = null
    app.showSuccess(t('rewardCards.admin.revoked'))
    refreshAll()
  } catch (err) {
    app.showError(extractApiErrorMessage(err, t('rewardCards.admin.revokeError')))
  } finally {
    revoking.value = false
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

onMounted(() => {
  void loadSummary()
  void load(1)
})
</script>

<style scoped>
.admin-ledger[open] {
  animation: admin-slide-in 220ms ease-out;
}
@keyframes admin-slide-in {
  from {
    transform: translateX(100%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .admin-ledger[open] {
    animation: none;
  }
}
</style>
