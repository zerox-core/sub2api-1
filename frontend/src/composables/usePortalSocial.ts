import { computed, ref } from 'vue'
import * as portalApi from '@/api/portalEcosystem'
import { rewardCardsAPI, type ModelTokenCard } from '@/api/rewardCards'
import { useAppStore, useAuthStore } from '@/stores'

const isMock = import.meta.env.VITE_MOCK_API === '1'

const loaded = ref(false)
const loading = ref(false)
const friends = ref<portalApi.Friendship[]>([])
const transfers = ref<portalApi.CardTransfer[]>([])
const cards = ref<ModelTokenCard[]>([])
const dmByPeer = ref<Record<number, portalApi.DMMessage[]>>({})

export function usePortalSocial() {
  const app = useAppStore()
  const auth = useAuthStore()

  const myUserId = computed(() => auth.user?.id ?? 0)

  const acceptedFriends = computed(() =>
    friends.value.filter((f) => f.status === 'accepted'),
  )

  const incomingFriendRequests = computed(() =>
    friends.value.filter((f) => f.status === 'pending' && f.incoming),
  )

  const incomingPendingTransfers = computed(() =>
    transfers.value.filter(
      (tr) => tr.status === 'pending' && tr.to_user_id === myUserId.value,
    ),
  )

  const pendingCount = computed(
    () => incomingFriendRequests.value.length + incomingPendingTransfers.value.length,
  )

  const sealedCards = computed(() =>
    cards.value.filter((c) => c.status === 'pending_claim'),
  )

  const cardById = computed(() => {
    const map = new Map<number, ModelTokenCard>()
    for (const c of cards.value) map.set(c.id, c)
    return map
  })

  async function refresh(force = false) {
    if (isMock) return
    if (loading.value || (loaded.value && !force)) return
    loading.value = true
    try {
      const [friendsRes, transfersRes, cardsRes] = await Promise.all([
        portalApi.listFriends(),
        portalApi.listTransfers(),
        rewardCardsAPI.list(),
      ])
      friends.value = friendsRes.friends ?? []
      transfers.value = transfersRes.transfers ?? []
      cards.value = cardsRes.cards ?? []
      loaded.value = true
    } catch {
      // Keep previous state on transient network error
    } finally {
      loading.value = false
    }
  }

  async function loadDM(peerId: number) {
    if (isMock || !peerId) return
    try {
      const res = await portalApi.listDMMessages(peerId, 60)
      dmByPeer.value = {
        ...dmByPeer.value,
        [peerId]: (res.messages ?? []).slice().sort((a, b) => a.id - b.id),
      }
    } catch {
      // ignore
    }
  }

  async function sendFriendRequest(target: string) {
    const trimmed = target.trim()
    if (!trimmed) return false
    try {
      await portalApi.sendFriendRequest(trimmed)
      app.showSuccess('已发送好友申请')
      await refresh(true)
      return true
    } catch (err: any) {
      app.showError(err?.message || '添加好友失败')
      return false
    }
  }

  async function respondFriendRequest(id: number, accept: boolean) {
    try {
      await portalApi.respondFriendRequest(id, accept)
      app.showSuccess(accept ? '已通过好友申请' : '已忽略该申请')
      await refresh(true)
      return true
    } catch (err: any) {
      app.showError(err?.message || '处理好友申请失败')
      return false
    }
  }

  async function sendDM(
    peerId: number,
    payload: { body: string; msg_type?: 'text' | 'listing_ref' | 'transfer_card'; ref_id?: number },
  ) {
    try {
      await portalApi.sendDMMessage(peerId, payload)
      await loadDM(peerId)
      return true
    } catch (err: any) {
      app.showError(err?.message || '发送消息失败')
      return false
    }
  }

  async function createTransfer(payload: { to_user_id: number; card_ids: number[]; note?: string }) {
    try {
      const res = await portalApi.createTransfer(payload)
      app.showSuccess(`已免密赠送 ${payload.card_ids.length} 张奖励卡，等待对方确认接收`)
      await Promise.all([refresh(true), loadDM(payload.to_user_id)])
      return res.transfer
    } catch (err: any) {
      app.showError(err?.message || '发起赠卡失败')
      return null
    }
  }

  async function respondTransfer(id: number, action: 'accepted' | 'rejected' | 'revoked') {
    try {
      await portalApi.respondTransfer(id, action)
      const msg =
        action === 'accepted'
          ? '已拆封接收奖励卡，已存入卡包'
          : action === 'rejected'
            ? '已拒收并退还给对方'
            : '已手动退还，奖励卡已回到你的封存金库'
      app.showSuccess(msg)
      await refresh(true)
      return true
    } catch (err: any) {
      app.showError(err?.message || '操作失败')
      return false
    }
  }

  return {
    isMock,
    loaded,
    loading,
    myUserId,
    friends,
    acceptedFriends,
    incomingFriendRequests,
    transfers,
    incomingPendingTransfers,
    pendingCount,
    cards,
    sealedCards,
    cardById,
    dmByPeer,
    refresh,
    loadDM,
    sendFriendRequest,
    respondFriendRequest,
    sendDM,
    createTransfer,
    respondTransfer,
  }
}
