<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import Sheet from '@/components/assets/AssetSheet.vue'
import ETokenGuide from '@/components/rewards/ETokenGuide.vue'
import FriendsDrawer from '@/components/portal/FriendsDrawer.vue'
import TransferDialog from '@/components/portal/TransferDialog.vue'
import {
  usePreviewStore,
  models,
  money,
  number,
  stamp,
  sum,
  series,
  cap,
  cents,
} from '@/mock/store'
const p = usePreviewStore()
type DialogName = Exclude<typeof p.dialog, ''>
const history = ref<DialogName[]>([])
watch(
  () => p.dialog,
  (next, previous) => {
    // Closing or completing an action starts a fresh navigation chain.
    if (!next || next === 'ledger') history.value = []
    else if (previous === 'ledger' || (previous === 'pack' && next === 'reset')) {
      history.value.push(previous)
    }
  },
  { flush: 'sync' },
)
function back() {
  p.dialog = history.value.pop() ?? ''
}
const tokens = ref(520000)
const fee = ref(12)
const model = ref(0)
const amount = ref(10)
const quote = computed(() => p.quote(p.keyId, model.value, tokens.value, cents(fee.value)))
const titles = {
  pack: '快捷卡包 · 7 日重置',
  gateway: '模拟一次网关调用',
  ledger: '统一账本流水',
  reset: '核销周消费重置卡',
  withdraw: '模拟提现',
  '': '',
}
function submit() {
  if (p.invoke(p.keyId, model.value, tokens.value, cents(fee.value))) {
    p.dialog = 'ledger'
  }
}
let clock: number
onMounted(() => {
  p.tick()
  clock = window.setInterval(() => p.tick(), 30000)
})
onUnmounted(() => clearInterval(clock))
function redeem() {
  if (p.target) p.reset(p.target)
  p.dialog = 'ledger'
}
function withdraw() {
  p.withdraw(cents(amount.value))
  p.dialog = 'ledger'
}
const availableKeys = computed(() => p.keys.filter((k) => k.status === 'active'))
const unopened = computed(() =>
  p.cards.filter((c) => ['pending_claim', 'sealed'].includes(c.status)),
)
function signed(n: number) {
  return (n > 0 ? '+' : '−') + money(Math.abs(n))
}
</script>
<template>
  <FriendsDrawer v-if="p.drawer" />
  <TransferDialog v-if="p.draft" />
  <div v-if="p.notice" class="asset-ui">
    <div role="status" class="notice">{{ p.notice }}</div>
  </div>
  <Sheet
    v-if="p.dialog"
    :key="p.dialog"
    :title="titles[p.dialog]"
    :drawer="p.dialog === 'gateway' || p.dialog === 'ledger'"
    :can-back="history.length > 0"
    @back="back"
    @close="p.dialog = ''"
  >
    <template v-if="p.dialog === 'pack'">
      <div v-for="card in unopened" :key="card.id" class="line">
        <span
          >{{ series[card.sku].name }} <small>#{{ card.id }}</small></span
        >
        <button class="primary" @click="p.unpack(card)">
          {{ card.status === 'pending_claim' ? '领取' : card.sku === 2 ? '预览核销' : '拆封激活' }}
        </button>
      </div>
      <p v-if="!unopened.length">暂无待领取或封存的卡片</p>
    </template>
    <form v-else-if="p.dialog === 'gateway'" @submit.prevent="submit">
      <label
        >API 密钥<select v-model="p.keyId">
          <option v-for="k in availableKeys" :key="k.id" :value="k.id">{{ k.name }}</option>
        </select></label
      >
      <label
        >模型<select v-model="model">
          <option v-for="(m, i) in models" :key="m" :value="i">{{ m }}</option>
        </select></label
      >
      <div class="pair">
        <label
          >等效消耗 (eToken)<input
            v-model.number="tokens"
            required
            min="1"
            max="1000000000"
            type="number" /></label
        ><label
          >抵扣前费用 ($)<input v-model.number="fee" required min="0.01" step="0.01" type="number"
        /></label>
      </div>
      <h3>扣费预览</h3>
      <p v-if="!availableKeys.find((k) => k.id === p.keyId)?.use_reward_cards">
        此密钥已关闭奖励卡抵扣
      </p>
      <p v-else-if="!quote.cuts.length">无可用的匹配卡片</p>
      <div v-for="(c, i) in quote.cuts" :key="c.card.id" class="line">
        <span
          >{{ i ? '续扣' : '首扣' }} · 顺位 #{{ c.rank }} <small>卡号 {{ c.card.id }}</small></span
        ><b>{{ number(c.units) }} eToken</b>
      </div>
      <div class="line">
        <span>赠送余额优先</span><b>{{ money(quote.bonus) }}</b>
      </div>
      <div class="line">
        <span>付费余额</span><b>{{ money(quote.paid) }}</b>
      </div>
      <ETokenGuide mode="compact" />
      <p>按剩余 eToken 比例计费。仅付费部分计入周重置和供方分成，排除本人自调。</p>
      <p v-if="quote.error" class="negative">{{ quote.error }}</p>
      <button class="primary" :disabled="!!quote.error">确认调用</button>
    </form>
    <template v-else-if="p.dialog === 'ledger'">
      <div class="line">
        <span>付费 {{ money(p.user.balance) }} · 赠送 {{ money(p.user.bonus_balance) }}</span
        ><button class="secondary" @click="p.dialog = 'withdraw'">提现</button>
      </div>
      <p>付费余额可交易、提现和支付调用费用。赠送余额仅抵扣调用，优先于付费余额使用。</p>
      <div class="pair">
        <button class="secondary" @click="p.gateway()">扣费模拟器</button>
        <button class="secondary" @click="p.dialog = 'pack'">快捷卡包</button>
      </div>
      <div class="rows">
        <div v-for="(e, i) in p.entries" :key="i" class="line">
          <div>
            <b>{{ e.title }}</b><small>{{ stamp(e.time) }} · {{ e.detail }}</small>
          </div>
          <div class="text-right shrink-0">
            <div v-if="e.paid" :class="{ accent: e.paid > 0 }">付费 {{ signed(e.paid) }}</div>
            <div v-if="e.bonus" :class="{ accent: e.bonus > 0 }">赠送 {{ signed(e.bonus) }}</div>
            <div v-if="e.frozen">冻结 {{ signed(e.frozen) }}</div>
            <small v-if="!e.bonus && !e.paid && !e.frozen">余额未变</small>
          </div>
        </div>
      </div>
    </template>
    <template v-else-if="p.dialog === 'reset' && p.target">
      <p>卡号 #{{ p.target.id }} · 滚动 7 天</p>
      <div class="line">
        付费消费 <b>{{ money(sum(p.week, (c) => c.paid)) }}</b>
      </div>
      <div class="line">
        已返还 <b>{{ money(sum(p.week, (c) => c.refunded)) }}</b>
      </div>
      <div class="line">
        已排除奖励卡抵扣 <b>{{ money(sum(p.week, (c) => c.fee - c.paid - c.bonus)) }}</b>
      </div>
      <div class="line">
        已排除赠送余额消耗 <b>{{ money(sum(p.week, (c) => c.bonus)) }}</b>
      </div>
      <div class="line">
        本次返还至赠送余额 <strong class="accent">{{ money(p.rebate) }}</strong>
      </div>
      <p>
        每卡封顶 {{ money(cap) }}，优先核销最早的未返还消费。赠金仅限 API
        调用，无法交易、提现或再次重置。
      </p>
      <button class="primary" :disabled="!p.rebate" @click="redeem">
        {{ p.rebate ? '确认核销' : '暂无可返还消费' }}
      </button>
    </template>
    <form v-else @submit.prevent="withdraw">
      <label
        >提现金额 ($) · 可提 {{ money(p.user.balance)
        }}<input
          v-model.number="amount"
          type="number"
          min="0.01"
          :max="p.user.balance / 100"
          step="0.01"
          required
      /></label>
      <p>仅扣付费余额，本地预览不会发起真实转账。</p>
      <button class="primary">确认提现</button>
    </form>
  </Sheet>
</template>
