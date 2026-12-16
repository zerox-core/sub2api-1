<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePreviewStore, money } from '@/mock/store'
import { useAuthStore } from '@/stores/auth'
import * as portalApi from '@/api/portalEcosystem'
import { useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import ThemeSwitcher from '@/components/common/ThemeSwitcher.vue'

const { t } = useI18n()
const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const authStore = useAuthStore()
const props = defineProps<{ consoleMode?: boolean }>()
const router = useRouter()

const realPaid = ref(0)
const realBonus = ref(0)
const realPending = ref(0)

onMounted(async () => {
  if (isMock) return
  try {
    const [wallet, friendsRes, transfersRes] = await Promise.all([
      portalApi.walletSummary(),
      portalApi.listFriends(),
      portalApi.listTransfers(),
    ])
    realPaid.value = wallet.paid_balance ?? 0
    realBonus.value = wallet.bonus_balance ?? 0
    const myId = authStore.user?.id
    const pendingFriends = (friendsRes.friends ?? []).filter((f) => f.status === 'pending' && f.incoming).length
    const pendingTransfers = (transfersRes.transfers ?? []).filter(
      (tr) => tr.status === 'pending' && (!myId || tr.to_user_id === myId),
    ).length
    realPending.value = pendingFriends + pendingTransfers
  } catch {
    realPaid.value = authStore.user?.balance ?? 0
    realBonus.value = 0
  }
})

const paidBalance = computed(() => (isMock ? p.user.balance : realPaid.value))
const bonusBalance = computed(() => (isMock ? p.user.bonus_balance : realBonus.value))
const pendingBadge = computed(() => (isMock ? p.pendingCount : realPending.value))

function toggle() {
  if (!isMock) return
  p.user.role = p.user.role === 'user' ? 'admin' : 'user'
  if (props.consoleMode) router.push(p.user.role === 'admin' ? '/admin/dashboard' : '/dashboard')
}
</script>
<template>
  <div class="portal-tools">
    <button
      class="balance-pair"
      :title="t('assets.ledger')"
      :aria-label="t('assets.paid') + ' ' + money(paidBalance) + ' · ' + t('assets.bonus') + ' ' + money(bonusBalance)"
      @click="p.dialog = 'ledger'"
    >
      <Icon name="creditCard" size="sm" /><b>{{ money(paidBalance) }}</b>
      <Icon name="gift" size="sm" /><span>{{ money(bonusBalance) }}</span>
    </button>
    <button
      class="friend-bell"
      :title="t('portal.friends')"
      :aria-label="t('portal.friends')"
      @click="p.openFriends()"
    >
      <Icon name="users" /><span v-if="pendingBadge">{{ pendingBadge }}</span>
    </button>
    <ThemeSwitcher />
    <button
      v-if="isMock"
      class="role-switch"
      :title="t('assets.switch')"
      :aria-label="t('assets.switch') + ' · ' + t('assets.' + p.user.role)"
      @click="toggle"
    >
      <span>{{ t('assets.' + p.user.role) }}</span> <Icon name="arrowsUpDown" size="sm" />
    </button>
  </div>
</template>
