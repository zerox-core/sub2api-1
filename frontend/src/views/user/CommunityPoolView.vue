<script setup lang="ts">
import AppLayout from '@/components/layout/AppLayout.vue'
import { computed, onMounted, ref } from 'vue'
import { money, usePreviewStore, stamp, day } from '@/mock/store'
import * as portalApi from '@/api/portalEcosystem'
import { useAppStore } from '@/stores/app'
import Sheet from '@/components/assets/AssetSheet.vue'
import Icon from '@/components/icons/Icon.vue'

const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const appStore = useAppStore()

const realNodes = ref<portalApi.PoolNode[]>([])
const realShares = ref<portalApi.PoolRevenueShare[]>([])
const realWallet = ref<portalApi.WalletSummary | null>(null)
const loading = ref(false)
const submitting = ref(false)

const provider = ref('OpenAI')
const open = ref(false)
const credential = ref('')

function toast(msg: string, isError = false) {
  if (isMock) p.notify(msg)
  else if (isError) appStore.showError(msg)
  else appStore.showSuccess(msg)
}

async function loadData() {
  if (isMock) return
  loading.value = true
  try {
    const [nodesRes, sharesRes, walletRes] = await Promise.all([
      portalApi.listPoolNodes(),
      portalApi.listPoolShares(30),
      portalApi.walletSummary(),
    ])
    realNodes.value = nodesRes.nodes ?? []
    realShares.value = sharesRes.shares ?? []
    realWallet.value = walletRes
  } catch (err: any) {
    toast(err?.message || '加载管理自组数据失败', true)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadData()
})

const nodeRows = computed(() => {
  if (isMock) {
    return p.nodeList.map((n, idx) => ({
      id: idx,
      provider: n.provider,
      mask: n.mask,
      online: n.online,
      latency: n.latency,
      shareRatePct: p.rate,
    }))
  }
  return realNodes.value.map((n) => ({
    id: n.id,
    provider: n.provider,
    mask: n.credential_mask,
    online: n.online,
    latency: n.latency_ms,
    shareRatePct: Math.round((n.share_rate_bps ?? 2000) / 100),
  }))
})

const online = computed(() => nodeRows.value.filter((n) => n.online).length)

const shareRateDisplay = computed(() => {
  if (isMock) return p.rate
  const first = realNodes.value[0]
  return first ? Math.round((first.share_rate_bps ?? 2000) / 100) : 20
})

const frozenDisplay = computed(() => {
  if (isMock) return money(p.frozen)
  return money(realWallet.value?.frozen_share_balance ?? 0)
})

const settledDisplay = computed(() => {
  if (isMock) return money(p.settled)
  return money(realWallet.value?.settled_share_balance ?? 0)
})

const shareRows = computed(() => {
  if (isMock) {
    return p.shares.map((s, idx) => ({
      id: idx,
      amount: s.amount,
      settlesText: stamp(s.time + 7 * day),
      reversed: !!s.refunded,
      status: s.refunded ? 'reversed' : 'frozen',
    }))
  }
  return realShares.value.map((s) => ({
    id: s.id,
    amount: s.share_cents / 100,
    settlesText: new Date(s.settles_at).toLocaleString(),
    reversed: s.status === 'reversed' || s.refunded_cents > 0,
    status: s.status,
  }))
})

function probe(indexOrId: number) {
  if (isMock) {
    const n = p.nodeList[indexOrId]
    if (!n) return
    n.latency = Math.floor(80 + Math.random() * 160)
    toast(n.provider + ' · 验活通过 ' + n.latency + ' ms')
    return
  }
  const n = realNodes.value.find((item) => item.id === indexOrId)
  if (!n) return
  toast(`${n.provider} (${n.credential_mask}) · 当前状态：${n.online ? '在线' : '已暂停'}`)
}

async function toggleNode(indexOrId: number) {
  if (isMock) {
    const n = p.nodeList[indexOrId]
    if (n) n.online = !n.online
    return
  }
  const n = realNodes.value.find((item) => item.id === indexOrId)
  if (!n) return
  try {
    const res = await portalApi.togglePoolNode(n.id, !n.online)
    Object.assign(n, res.node)
    toast(n.online ? `已启用 ${n.provider} 节点` : `已暂停 ${n.provider} 节点`)
  } catch (err: any) {
    toast(err?.message || '切换节点状态失败', true)
  }
}

async function handleReverseShare(indexOrId: number) {
  if (isMock) {
    p.reverseShare(indexOrId)
    return
  }
  try {
    await portalApi.reversePoolShare(indexOrId)
    toast('已冲减该笔待结算分成')
    await loadData()
  } catch (err: any) {
    toast(err?.message || '冲减分成失败', true)
  }
}

function close() {
  credential.value = ''
  open.value = false
}

async function add() {
  const raw = credential.value.trim()
  if (raw.length < 8 || submitting.value) return
  const mask = '•••• ' + raw.slice(-4)
  if (isMock) {
    p.nodeList.push({
      provider: provider.value,
      mask,
      online: true,
      latency: 0,
    })
    credential.value = ''
    open.value = false
    probe(p.nodeList.length - 1)
    return
  }

  submitting.value = true
  try {
    await portalApi.upsertPoolNode({
      provider: provider.value,
      credential_mask: mask,
      encrypted_secret: raw,
    })
    credential.value = ''
    open.value = false
    toast(`已添加 ${provider.value} 节点`)
    await loadData()
  } catch (err: any) {
    toast(err?.message || '添加节点失败', true)
  } finally {
    submitting.value = false
  }
}
</script>
<template>
  <AppLayout
    ><div class="asset-ui stack">
      <div class="metrics">
        <div>
          在线节点<strong>{{ online }} / {{ nodeRows.length }}</strong>
        </div>
        <div>
          分成比例<strong>{{ shareRateDisplay }}%</strong>
        </div>
        <div>
          待结算冻结 · T+7<strong>{{ frozenDisplay }}</strong>
        </div>
        <div>
          已结算分成<strong class="accent">{{ settledDisplay }}</strong>
        </div>
      </div>
      <section class="surface">
        <div class="line mb-4">
          <h3>我的节点</h3>
          <button class="primary" @click="open = true">
            <Icon name="plus" size="sm" />投喂自有凭证
          </button>
        </div>
        <div class="overflow-x-auto">
          <table>
            <thead>
              <tr>
                <th>服务商</th>
                <th>凭证</th>
                <th>状态</th>
                <th>最近验活</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!nodeRows.length">
                <td colspan="5" class="py-6 text-center text-xs text-[var(--muted)]">
                  {{ loading ? '正在加载节点…' : '暂未添加自有凭证节点，点击右上角「投喂自有凭证」开始' }}
                </td>
              </tr>
              <tr v-for="n in nodeRows" :key="n.id">
                <td>{{ n.provider }}</td>
                <td>{{ n.mask }}</td>
                <td :class="{ accent: n.online }">{{ n.online ? '在线' : '已暂停' }}</td>
                <td>{{ n.latency ? n.latency + ' ms' : '已就绪' }}</td>
                <td>
                  <button class="link mr-4" @click="probe(n.id)">验活</button
                  ><button class="secondary" @click="toggleNode(n.id)">
                    {{ n.online ? '暂停' : '启用' }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <section class="surface">
        <div class="line flex-wrap mb-3">
          <h3>独立冻结账户 · T+7</h3>
          <button v-if="isMock" class="secondary" :disabled="!online" @click="p.contribute(1000)">
            模拟他人付费调用 $10
          </button>
        </div>
        <p>仅对站内付费消费分成，排除本人自调。冻结期覆盖 7 天重置窗口，退款会冲减待结算分成。</p>
        <div class="rows">
          <p v-if="!shareRows.length" class="py-4 text-center text-xs text-[var(--muted)]">
            暂无分成记录
          </p>
          <div v-for="s in shareRows" :key="s.id" class="line">
            <span
              >{{ money(s.amount) }}<small>预计结算 {{ s.settlesText }}</small></span
            >
            <button class="link" :disabled="s.reversed || s.status === 'settled'" @click="handleReverseShare(s.id)">
              {{ s.reversed ? '已冲减' : s.status === 'settled' ? '已结算' : '冲减待结算' }}
            </button>
          </div>
        </div>
      </section>
      <Sheet v-if="open" title="投喂自有凭证" drawer @close="close"
        ><form @submit.prevent="add">
          <label
            >服务商<select v-model="provider">
              <option>OpenAI</option>
              <option>Anthropic</option>
              <option>Google</option>
            </select></label
          >
          <label
            >自有凭证<input
              v-model="credential"
              required
              type="password"
              minlength="8"
              autocomplete="off"
              :placeholder="isMock ? '请勿输入真实凭证' : '输入服务商 API Key / 凭证'"
          /></label>
          <p>
            {{
              isMock
                ? '正式流程要求凭证加密落库。本地仅保留末四位，不上传、不落库。仅站内付费消费参与分成，排除本人自调。'
                : '凭证将提交至后端加密保存，界面仅展示脱敏末四位。仅站内付费消费参与分成，排除本人自调。'
            }}
          </p>
          <button class="primary" :disabled="credential.trim().length < 8 || submitting">
            {{ submitting ? '保存中…' : '添加并启用' }}
          </button>
        </form></Sheet
      >
    </div></AppLayout
  >
</template>
