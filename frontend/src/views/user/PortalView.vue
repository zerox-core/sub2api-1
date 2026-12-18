<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { usePreviewStore, money, day, number, series, sum, cents } from '@/mock/store'
import { useAppStore, useAuthStore } from '@/stores'
import * as portalApi from '@/api/portalEcosystem'
import { keysAPI } from '@/api/keys'
import { usePortalSocial } from '@/composables/usePortalSocial'
import { masked } from '@/mock/community'
import PortalShell from '@/components/portal/PortalShell.vue'
import InboxList from '@/components/portal/InboxList.vue'
import AssetWidget from '@/components/assets/AssetWidget.vue'
import PortalRewardShowcase from '@/components/portal/PortalRewardShowcase.vue'
import PortalQuickKeys from '@/components/portal/PortalQuickKeys.vue'
import CommunityFeed from '@/components/portal/CommunityFeed.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const app = useAppStore()
const auth = useAuthStore()
const social = usePortalSocial()
const route = useRoute()

const wallet = ref<portalApi.WalletSummary | null>(null)
const realNodes = ref<portalApi.PoolNode[]>([])
const realActiveKeysCount = ref(0)
const displayUserName = computed(() =>
  isMock ? p.user.name : auth.user?.username || auth.user?.email || 'User',
)
const displayPaidCents = computed(() =>
  isMock ? p.user.balance : cents(wallet.value?.paid_balance ?? auth.user?.balance ?? 0),
)
const displayBonusCents = computed(() =>
  isMock ? p.user.bonus_balance : cents(wallet.value?.bonus_balance ?? 0),
)
const activeCardCount = computed(() =>
  isMock ? p.active.length : social.cards.value.filter((c) => c.status === 'active').length,
)
const sealedCardCount = computed(() =>
  isMock ? p.sealed.length : social.sealedCards.value.length,
)
const portalPendingCount = computed(() =>
  isMock ? p.pendingCount : social.pendingCount.value,
)
const portalActiveKeysCount = computed(() =>
  isMock ? p.keys.filter((k) => k.status === 'active').length : realActiveKeysCount.value,
)
const portalFriendsList = computed(() => {
  if (isMock) {
    return p.contacts.slice(0, 3).map((f) => ({
      id: f.id,
      name: f.name,
      emailMask: masked(f.email),
      online: f.online,
    }))
  }
  return social.acceptedFriends.value.slice(0, 3).map((f) => ({
    id: f.friend_id,
    name: f.friend_name || `用户 #${f.friend_id}`,
    emailMask: f.email_mask,
    online: true,
  }))
})
const portalNodesList = computed(() => {
  if (isMock) {
    return p.nodeList.map((n, idx) => ({
      id: idx,
      provider: n.provider,
      mask: n.mask,
      online: n.online,
      latency: n.latency,
    }))
  }
  return realNodes.value.map((n) => ({
    id: n.id,
    provider: n.provider,
    mask: n.credential_mask,
    online: n.online,
    latency: n.latency_ms,
  }))
})
const portalShareRate = computed(() => {
  if (isMock) return p.rate
  const first = realNodes.value[0]
  return first ? Math.round((first.share_rate_bps ?? 2000) / 100) : 20
})
const portalSettledShare = computed(() =>
  isMock ? p.settled : cents(wallet.value?.settled_share_balance ?? 0),
)
const portalFrozenShare = computed(() =>
  isMock ? p.frozen : cents(wallet.value?.frozen_share_balance ?? 0),
)

if (!isMock) {
  onMounted(() => {
    void social.refresh()
    void portalApi.walletSummary().then((data) => {
      wallet.value = data
    }).catch(() => {})
    void portalApi.listPoolNodes().then((res) => {
      realNodes.value = res.nodes ?? []
    }).catch(() => {})
    void keysAPI.list(1, 50).then((res) => {
      realActiveKeysCount.value = (res.items ?? []).filter((k) => k.status === 'active').length
    }).catch(() => {})
  })
}

const communitySectionRef = ref<HTMLElement | null>(null)
const locked = computed(() => p.portalSection === 'community')

// Continuous FLIP-style magnetic glide state (0px jump between Portal and Docked Community)
const foldHidden = ref(false)
const isGliding = ref(false)
let glideRaf = 0

// Pull-to-refresh state when locked in Community mode
const pullProgress = ref(0) // 0..100
const refreshing = ref(false)
const refreshLabel = ref('')
let pullResetTimer: ReturnType<typeof setTimeout> | null = null
let touchStartY = 0
let snapGuardUntil = 0

// Damped rubber-band vertical offset (px) for elastic pull-to-refresh feel
const pullOffset = computed(() => {
  if (!locked.value || !foldHidden.value) return 0
  if (refreshing.value) return 52
  if (pullProgress.value <= 0) return 0
  return Math.round(Math.pow(pullProgress.value / 100, 0.85) * 62)
})

// Circular SVG ring stroke-dashoffset (circumference = 2 * PI * 9 ≈ 56.55)
const ringCircumference = 56.55
const ringDashOffset = computed(() => {
  if (refreshing.value) return ringCircumference * 0.28
  return ringCircumference * (1 - Math.min(100, pullProgress.value) / 100)
})

const stock = computed(() =>
  sum(
    series.flatMap((_, i) => p.book(i)),
    (a) => a.qty,
  ),
)

// Quick usage summary & 7-day mini trend bars
const todayStart = computed(() => {
  const d = new Date(p.now)
  d.setHours(0, 0, 0, 0)
  return d.getTime()
})
const todayCalls = computed(() => p.calls.filter((c) => c.time >= todayStart.value))
const todayCost = computed(() => sum(todayCalls.value, (c) => c.paid + c.bonus))
const weekTokens = computed(() => sum(p.week, (c) => c.tokens))
const weekSpendCents = computed(() => sum(p.week, (c) => c.paid + c.bonus))
const weekCardCovered = computed(() => p.week.filter((c) => c.paid === 0 && c.bonus === 0).length)
const usageBars = computed(() => {
  const days = Array.from({ length: 7 }, (_, i) => {
    const startMs = todayStart.value - (6 - i) * day
    const endMs = startMs + day
    const list = p.calls.filter((c) => c.time >= startMs && c.time < endMs)
    const tokens = sum(list, (c) => c.tokens)
    const label = new Date(startMs).toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' })
    return { label, count: list.length, tokens }
  })
  const maxTokens = Math.max(1, ...days.map((d) => d.tokens))
  return days.map((d) => ({ ...d, pct: Math.max(14, Math.round((d.tokens / maxTokens) * 100)) }))
})

const onlineNodesCount = computed(() => portalNodesList.value.filter((n) => n.online).length)
const onlineFriendsCount = computed(() => portalFriendsList.value.filter((f) => f.online).length)

async function toggleNodeOnline(idOrIndex: number) {
  if (isMock) {
    const node = p.nodeList[idOrIndex]
    if (!node) return
    node.online = !node.online
    if (node.online && !node.latency) node.latency = 148
    p.notify(node.online ? `${node.provider} 自组节点已上线` : `${node.provider} 自组节点已下线`)
    return
  }
  const node = realNodes.value.find((n) => n.id === idOrIndex)
  if (!node) return
  try {
    const res = await portalApi.togglePoolNode(node.id, !node.online)
    Object.assign(node, res.node)
    app.showSuccess(node.online ? `${node.provider} 自组节点已上线` : `${node.provider} 自组节点已下线`)
  } catch (err: any) {
    app.showError(err?.message || '切换节点状态失败')
  }
}

function getAnchorY(): number {
  const main = communitySectionRef.value?.parentElement
  const topbarH = 56
  if (!main) return topbarH + 26
  const padTop = parseFloat(getComputedStyle(main).paddingTop) || 26
  return topbarH + padTop
}

function cancelGlide() {
  if (glideRaf) {
    cancelAnimationFrame(glideRaf)
    glideRaf = 0
  }
}

function animateScrollTo(targetY: number, duration = 460): Promise<void> {
  cancelGlide()
  const startY = window.scrollY
  const delta = targetY - startY
  if (Math.abs(delta) < 2) {
    window.scrollTo({ top: targetY, behavior: 'instant' as globalThis.ScrollBehavior })
    return Promise.resolve()
  }
  return new Promise((resolve) => {
    const startTime = performance.now()
    const step = (now: number) => {
      const t = Math.min(1, (now - startTime) / duration)
      // Quartic ease-out (Apple-like magnetic deceleration)
      const eased = 1 - Math.pow(1 - t, 4)
      window.scrollTo({ top: startY + delta * eased, behavior: 'instant' as globalThis.ScrollBehavior })
      if (t < 1) {
        glideRaf = requestAnimationFrame(step)
      } else {
        glideRaf = 0
        resolve()
      }
    }
    glideRaf = requestAnimationFrame(step)
  })
}

async function enterCommunity(pushHistory = true, instant = false) {
  if ((p.portalSection === 'community' && foldHidden.value) || isGliding.value) return
  pullProgress.value = 0
  p.portalSection = 'community'
  if (pushHistory && window.location.hash !== '#community') {
    window.history.pushState({ portalCommunity: true }, '', '/portal#community')
  }

  const el = communitySectionRef.value
  if (instant || !el || foldHidden.value) {
    foldHidden.value = true
    await nextTick()
    window.scrollTo({ top: 0, behavior: 'instant' as globalThis.ScrollBehavior })
    return
  }

  isGliding.value = true
  const anchorY = getAnchorY()
  const targetY = Math.max(0, Math.round(el.getBoundingClientRect().top + window.scrollY - anchorY))

  // Smoothly glide Community section all the way to anchorY right beneath GlobalTopBar
  await animateScrollTo(targetY, 480)

  // Seamless 0px-jump swap: hide the off-screen portal fold and reset scrollY to 0 in the same frame
  if (p.portalSection === 'community') {
    foldHidden.value = true
    await nextTick()
    window.scrollTo({ top: 0, behavior: 'instant' as globalThis.ScrollBehavior })
  }
  isGliding.value = false
}

async function exitCommunity(fromPopState = false) {
  if (p.portalSection !== 'community' && !foldHidden.value) return
  if (isGliding.value) return
  isGliding.value = true
  snapGuardUntil = Date.now() + 800
  pullProgress.value = 0
  refreshing.value = false

  const prevScrollY = window.scrollY
  p.portalSection = 'portal'
  if (!fromPopState && window.location.hash === '#community') {
    window.history.replaceState(null, '', '/portal')
  }

  if (foldHidden.value) {
    foldHidden.value = false
    await nextTick()
    const el = communitySectionRef.value
    if (el) {
      const anchorY = getAnchorY()
      const elDocTop = el.getBoundingClientRect().top + window.scrollY
      // Pin Community at its exact on-screen position (capped for snappy return if deep in feed)
      const startY = Math.max(0, Math.round(elDocTop - anchorY + Math.min(prevScrollY, 160)))
      window.scrollTo({ top: startY, behavior: 'instant' as globalThis.ScrollBehavior })
    }
  }

  // Smoothly glide Portal Bento back down into view
  await animateScrollTo(0, 500)
  snapGuardUntil = Date.now() + 450
  isGliding.value = false
}

function triggerRefresh() {
  if (refreshing.value) return
  refreshing.value = true
  pullProgress.value = 100
  refreshLabel.value = '正在刷新社区动态…'
  setTimeout(() => {
    const added = p.refreshPosts()
    refreshing.value = false
    pullProgress.value = 0
    refreshLabel.value = added ? '已为你拉取最新图文动态' : '已是最新动态，浏览量已更新'
    p.notify(refreshLabel.value)
    setTimeout(() => {
      refreshLabel.value = ''
    }, 2200)
  }, 550)
}

function onWindowScroll() {
  if (locked.value || isGliding.value || Date.now() < snapGuardUntil) return
  const el = communitySectionRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  // Magnetic snap threshold: once user scrolls down past the first 70px and Community rises into view
  if (window.scrollY > 70 && rect.top <= Math.min(window.innerHeight * 0.62, 520)) {
    void enterCommunity(true)
  }
}

function onWindowWheel(event: WheelEvent) {
  if (isGliding.value) {
    event.preventDefault()
    return
  }

  if (!locked.value) {
    // Magnetic catch on deliberate downward wheel once user starts approaching Community
    if (event.deltaY > 14 && window.scrollY > 24 && Date.now() >= snapGuardUntil) {
      const el = communitySectionRef.value
      if (el && el.getBoundingClientRect().top <= window.innerHeight * 0.74) {
        event.preventDefault()
        void enterCommunity(true)
      }
    }
    return
  }

  // Locked in Community mode: scrolling UP while at top triggers elastic pull-to-refresh instead of leaving
  if (foldHidden.value && window.scrollY <= 2 && event.deltaY < 0) {
    event.preventDefault()
    if (refreshing.value) return
    pullProgress.value = Math.min(100, pullProgress.value + Math.min(34, Math.abs(event.deltaY) * 0.45))
    if (pullResetTimer) clearTimeout(pullResetTimer)
    if (pullProgress.value >= 100) {
      triggerRefresh()
    } else {
      pullResetTimer = setTimeout(() => {
        if (!refreshing.value) pullProgress.value = 0
      }, 450)
    }
  }
}

function onTouchStart(event: TouchEvent) {
  touchStartY = event.touches[0]?.clientY ?? 0
}

function onTouchMove(event: TouchEvent) {
  if (!locked.value || !foldHidden.value || window.scrollY > 2 || refreshing.value || isGliding.value) return
  const currentY = event.touches[0]?.clientY ?? 0
  const delta = currentY - touchStartY
  if (delta > 8) {
    pullProgress.value = Math.min(100, Math.round(delta * 0.9))
  }
}

function onTouchEnd() {
  if (!locked.value || !foldHidden.value || refreshing.value) return
  if (pullProgress.value >= 75) {
    triggerRefresh()
  } else {
    pullProgress.value = 0
  }
}

function onPopState() {
  if (window.location.hash === '#community') {
    void enterCommunity(false)
  } else if (locked.value) {
    void exitCommunity(true)
  }
}

function onPortalNavigate(event: Event) {
  const detail = (event as CustomEvent<string>).detail
  if (detail === 'community') {
    void enterCommunity(true)
  } else if (detail === 'portal') {
    if (locked.value || foldHidden.value) {
      void exitCommunity(false)
    } else {
      void animateScrollTo(0, 400)
    }
  }
}

onMounted(() => {
  window.addEventListener('scroll', onWindowScroll, { passive: true })
  window.addEventListener('wheel', onWindowWheel, { passive: false })
  window.addEventListener('touchstart', onTouchStart, { passive: true })
  window.addEventListener('touchmove', onTouchMove, { passive: true })
  window.addEventListener('touchend', onTouchEnd, { passive: true })
  window.addEventListener('popstate', onPopState)
  window.addEventListener('portal:navigate', onPortalNavigate)

  if (route.hash === '#community') {
    void enterCommunity(false, true)
  } else {
    p.portalSection = 'portal'
    foldHidden.value = false
  }
})

watch(
  () => route.hash,
  (hash) => {
    if (hash === '#community') {
      void enterCommunity(false)
    } else if (locked.value) {
      void exitCommunity(true)
    }
  },
)

onBeforeUnmount(() => {
  cancelGlide()
  window.removeEventListener('scroll', onWindowScroll)
  window.removeEventListener('wheel', onWindowWheel)
  window.removeEventListener('touchstart', onTouchStart)
  window.removeEventListener('touchmove', onTouchMove)
  window.removeEventListener('touchend', onTouchEnd)
  window.removeEventListener('popstate', onPopState)
  window.removeEventListener('portal:navigate', onPortalNavigate)
  if (pullResetTimer) clearTimeout(pullResetTimer)
  p.portalSection = 'portal'
})
</script>

<template>
  <PortalShell>
    <!-- Portal Top Fold (Stays in layout during the 480ms magnetic glide, then swaps out with 0px jump once off-screen) -->
    <div
      v-if="!foldHidden"
      class="portal-fold stack"
      :class="{ receding: locked }"
    >
      <div class="page-heading line">
        <div>
          <h1>{{ t('portal.welcome', { name: displayUserName }) }}</h1>
          <p>
            {{ t('portal.overview', { cards: activeCardCount, pending: portalPendingCount }) }}
            · {{ sealedCardCount }} {{ t('portal.sealed') }}
          </p>
        </div>
        <div class="portal-actions">
          <button type="button" class="secondary" @click="enterCommunity(true)">
            <Icon name="chatBubble" size="sm" />进入图文社区
          </button>
          <RouterLink class="secondary" to="/reward-cards">
            <Icon name="gift" size="sm" />{{ t('assets.cards') }}
          </RouterLink>
        </div>
      </div>

      <div class="portal-bento-grid">
        <!-- Row 1: Wallet (7) + Real Holographic Reward Card Showcase (5) -->
        <section class="wallet asset span-7">
          <div class="line flex-wrap">
            <h3>{{ t('portal.wallet') }}</h3>
            <div class="portal-actions">
              <button class="secondary" @click="p.dialog = 'ledger'">
                <Icon name="document" size="sm" />{{ t('portal.ledger') }}
              </button>
              <button v-if="isMock" class="secondary" @click="p.gateway()">
                <Icon name="calculator" size="sm" />{{ t('portal.simulator') }}
              </button>
            </div>
          </div>
          <div class="wallet-balances-grid">
            <div class="wb-item is-primary">
              <div class="wb-label"><Icon name="creditCard" size="sm" />{{ t('assets.paid') }}</div>
              <strong>{{ money(displayPaidCents) }}</strong>
              <small>{{ t('portal.paidHint') }}</small>
            </div>
            <div class="wb-item is-secondary">
              <div class="wb-label"><Icon name="gift" size="sm" />{{ t('assets.bonus') }}</div>
              <strong>{{ money(displayBonusCents) }}</strong>
              <small>{{ t('portal.bonusHint') }}</small>
            </div>
          </div>
          <div class="wallet-week-panel">
            <div class="wallet-week-strip">
              <div class="ww-cell">
                <small>近 7 天消耗额度</small>
                <strong>{{ money(weekSpendCents) }}</strong>
              </div>
              <div class="ww-cell">
                <small>近 7 天消耗 Token</small>
                <strong>{{ (weekTokens / 1000000).toFixed(2) }}M <span class="ww-unit">eToken</span></strong>
              </div>
              <div class="ww-cell">
                <small>近 7 天调用 / 抵扣</small>
                <strong>{{ p.week.length }} 次 <span class="ww-unit">· 卡包 {{ weekCardCovered }} 次</span></strong>
              </div>
            </div>
            <div class="wallet-spark" aria-label="近 7 天每日消耗趋势">
              <div
                v-for="bar in usageBars"
                :key="bar.label"
                class="ws-col"
                :title="`${bar.label} · ${bar.count} 次请求 · ${number(bar.tokens)} eToken`"
              >
                <div class="ws-track">
                  <span class="ws-fill" :style="{ height: bar.pct + '%' }" />
                </div>
                <small>{{ bar.label.split('/')[1] }}日</small>
              </div>
            </div>
          </div>
        </section>

        <PortalRewardShowcase class="span-5" />

        <!-- Row 2: Quick API Keys Manager (6) + Market Floor 24h (6) -->
        <PortalQuickKeys class="span-6" />
        <AssetWidget class="span-6" kind="market" expanded />

        <!-- Row 3: Usage 7d (4) + Channels & Self-Pool (4) + Upgraded Friends & Inbox (4) -->
        <section class="surface usage-panel span-4">
          <div class="line">
            <div class="flex items-center gap-2">
              <h3>使用数据</h3>
              <span class="tag">近 7 日</span>
            </div>
            <RouterLink class="link" to="/usage">
              明细<Icon name="chevronRight" size="sm" />
            </RouterLink>
          </div>

          <div class="usage-kpis">
            <div class="kpi-box">
              <small>今日请求</small>
              <strong>{{ todayCalls.length }}</strong>
              <span>消费 {{ money(todayCost) }}</span>
            </div>
            <div class="kpi-box">
              <small>7日 eToken</small>
              <strong>{{ (weekTokens / 1000000).toFixed(2) }}M</strong>
              <span>卡包抵扣 {{ weekCardCovered }} 次</span>
            </div>
          </div>

          <div class="usage-bars" aria-label="近 7 日 eToken 消耗趋势">
            <div
              v-for="bar in usageBars"
              :key="bar.label"
              class="usage-bar-col"
              :title="`${bar.label} · ${bar.count} 次请求 · ${number(bar.tokens)} eToken`"
            >
              <div class="usage-bar-track">
                <span class="usage-bar-fill" :style="{ height: bar.pct + '%' }" />
              </div>
              <small>{{ bar.label.split('/')[1] }}日</small>
            </div>
          </div>
        </section>

        <section class="surface channel-panel span-4">
          <div class="line">
            <div class="flex items-center gap-2">
              <h3>渠道与管理自组</h3>
              <span class="tag">{{ onlineNodesCount }}/{{ portalNodesList.length }} 在线</span>
            </div>
            <RouterLink class="link" to="/community-pool">
              管理<Icon name="chevronRight" size="sm" />
            </RouterLink>
          </div>

          <div class="channel-list">
            <p v-if="!portalNodesList.length" class="py-4 text-center text-xs text-[var(--muted)]">
              暂未绑定自组节点，前往「管理自组」添加
            </p>
            <div v-for="node in portalNodesList" :key="node.id" class="channel-row">
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <span class="node-dot" :class="{ on: node.online }" />
                  <b class="truncate text-sm">{{ node.provider }}</b>
                  <span class="font-mono text-[11px] text-[var(--muted)]">{{ node.mask }}</span>
                </div>
              </div>
              <span class="latency-badge" :class="{ on: node.online }">
                {{ node.online ? (node.latency ? node.latency + ' ms' : '在线') : '离线' }}
              </span>
              <button
                type="button"
                class="node-switch"
                :class="{ on: node.online }"
                @click="toggleNodeOnline(node.id)"
              >
                {{ node.online ? '在线' : '启用' }}
              </button>
            </div>
          </div>

          <div class="channel-footer">
            <div>
              <small class="block text-[11px] text-[var(--muted)]">自组分成 ({{ portalShareRate }}%)</small>
              <strong class="text-sm tabular-nums">{{ money(portalSettledShare) }}</strong>
              <span class="ml-1.5 text-[11px] text-[var(--muted)]">冻结 {{ money(portalFrozenShare) }}</span>
            </div>
            <RouterLink class="secondary mini-link-btn" to="/channel-status">
              渠道状态
            </RouterLink>
          </div>
        </section>

        <section class="surface friends-panel span-4">
          <div class="line">
            <div class="flex items-center gap-2">
              <h3>待办与好友</h3>
              <span v-if="portalPendingCount" class="tag">{{ portalPendingCount }} 待处理</span>
              <span v-else class="tag">{{ onlineFriendsCount }} 在线</span>
            </div>
            <button class="link" @click="p.openFriends()">
              {{ t('portal.allFriends') }}<Icon name="chevronRight" size="sm" />
            </button>
          </div>

          <InboxList v-if="portalPendingCount" />

          <div class="friends-rows" role="list" :aria-label="t('portal.frequent')">
            <p v-if="!portalFriendsList.length" class="py-4 text-center text-xs text-[var(--muted)]">
              还没有好友，点右上角「全部好友」添加
            </p>
            <div
              v-for="friend in portalFriendsList"
              :key="friend.id"
              class="friend-row"
              role="listitem"
            >
              <span class="profile-mark friend-avatar" :class="{ online: friend.online }">
                {{ friend.name[0] }}
              </span>
              <div class="min-w-0 flex-1">
                <b class="block truncate text-sm">{{ friend.name }}</b>
                <small class="block truncate text-[11px] text-[var(--muted)]">
                  {{ friend.online ? '在线' : '离线' }} · {{ friend.emailMask }}
                </small>
              </div>
              <div class="flex items-center gap-1.5">
                <button
                  type="button"
                  class="friend-mini-btn"
                  @click="p.openFriends(friend.id)"
                >
                  私聊
                </button>
                <button
                  type="button"
                  class="friend-mini-btn accent-btn"
                  @click="p.startTransfer(friend.id)"
                >
                  转卡
                </button>
              </div>
            </div>
          </div>

          <button class="primary mt-auto w-full" @click="p.startTransfer()">
            <Icon name="plus" size="sm" />{{ t('portal.newTransfer') }}
          </button>
        </section>

        <!-- Row 4: Wide Console & Market Jumps (6 + 6) -->
        <RouterLink to="/dashboard" class="surface jump span-6">
          <Icon name="grid" size="lg" />
          <div>
            <h2>
              {{ t('portal.console') }}
              <span class="tag">{{
                t('portal.keys', { count: portalActiveKeysCount })
              }}</span>
            </h2>
            <p>API 密钥、奖励卡包、管理自组与渠道监控</p>
          </div>
          <Icon name="arrowRight" />
        </RouterLink>

        <RouterLink to="/market" class="surface jump span-6">
          <Icon name="chart" size="lg" />
          <div>
            <h2>
              {{ t('portal.enterMarket') }}
              <span class="tag">{{ t('portal.stockCount', { count: stock }) }}</span>
            </h2>
            <p>{{ t('portal.marketTools') }}</p>
          </div>
          <Icon name="arrowRight" />
        </RouterLink>
      </div>
    </div>

    <!-- Embedded / Docked Rich Image+Text Community Section -->
    <section
      id="portal-community"
      ref="communitySectionRef"
      class="portal-community-section"
      :class="{ docked: locked }"
      aria-label="社区交流"
    >
      <!-- Constant-Height Morphing Rail (0px layout shift between Snap Cue and Docked Return Bar) -->
      <div class="community-rail" :class="{ docked: locked }">
        <button
          type="button"
          class="rail-layer rail-cue"
          :class="{ active: !locked }"
          :tabindex="locked ? -1 : 0"
          @click="enterCommunity(true)"
        >
          <span>继续下滑自动吸附进入图文社区</span>
          <span class="snap-arrow"><Icon name="arrowDown" size="xs" /></span>
        </button>

        <div class="rail-layer rail-docked" :class="{ active: locked }">
          <button
            type="button"
            class="secondary return-home-btn"
            :tabindex="locked ? 0 : -1"
            @click="exitCommunity(false)"
          >
            <Icon name="arrowLeft" size="sm" />返回大首页
          </button>

          <div class="refresh-status">
            <span v-if="refreshing" class="refresh-pill active">
              <span class="refresh-dot" />{{ refreshLabel }}
            </span>
            <span v-else-if="pullProgress > 0" class="refresh-pill">
              继续上滑刷新社区 ({{ pullProgress }}%)
            </span>
            <span v-else-if="refreshLabel" class="refresh-pill done">
              {{ refreshLabel }}
            </span>
            <button
              v-else
              type="button"
              class="refresh-hint-btn"
              :tabindex="locked ? 0 : -1"
              @click="triggerRefresh"
            >
              <Icon name="refresh" size="xs" />到顶上滑可刷新社区
            </button>
          </div>
        </div>
      </div>

      <!-- Elastic Pull-to-Refresh Stage -->
      <div class="community-stage-wrap">
        <div
          v-if="locked"
          class="elastic-pull-indicator"
          :class="{ visible: pullOffset > 0 || refreshing, spinning: refreshing }"
          :style="{ height: pullOffset + 'px' }"
          aria-hidden="true"
        >
          <div class="pull-ring-badge">
            <svg class="pull-ring-svg" viewBox="0 0 24 24">
              <circle class="pull-ring-track" cx="12" cy="12" r="9" />
              <circle
                class="pull-ring-arc"
                cx="12"
                cy="12"
                r="9"
                :stroke-dasharray="ringCircumference"
                :stroke-dashoffset="ringDashOffset"
              />
            </svg>
            <span class="pull-ring-text">
              {{ refreshing ? '正在拉取最新社区图文…' : pullProgress >= 85 ? '松开立即刷新' : '继续上滑刷新社区' }}
            </span>
          </div>
        </div>

        <div
          class="community-stage-body"
          :class="{ pulling: pullProgress > 0 && !refreshing }"
          :style="{ transform: pullOffset ? `translateY(${pullOffset}px)` : undefined }"
        >
          <CommunityFeed embedded />
        </div>
      </div>
    </section>
  </PortalShell>
</template>

<style scoped>
.portal-fold {
  transition: opacity 0.42s cubic-bezier(0.22, 1, 0.36, 1), transform 0.42s cubic-bezier(0.22, 1, 0.36, 1);
  transform-origin: center bottom;
}

.portal-fold.receding {
  opacity: 0.38;
  transform: scale(0.982);
}

.portal-bento-grid {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  gap: 18px;
}

.span-7 { grid-column: span 7 / span 7; }
.span-5 { grid-column: span 5 / span 5; }
.span-6 { grid-column: span 6 / span 6; }
.span-4 { grid-column: span 4 / span 4; }

/* Side-by-side Wallet Balances (Clean Open Split) + 7-Day Usage Strip */
.wallet-balances-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
  align-items: end;
  padding: 10px 2px 14px;
}

.wb-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.wb-item.is-primary {
  padding-right: 24px;
}

.wb-item.is-secondary {
  padding-left: 24px;
  border-left: 1px solid var(--line);
}

.wb-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--muted);
}

.wb-item strong {
  font-size: 36px;
  line-height: 1.08;
  font-weight: 700;
  letter-spacing: -0.03em;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}

.wb-item.is-secondary strong {
  font-size: 30px;
  font-weight: 600;
}

.wb-item small {
  font-size: 12px;
  color: var(--muted);
}

.wallet-week-panel {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 16px;
  border-radius: var(--inner-radius);
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.wallet-week-strip {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.wallet-spark {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 8px;
  align-items: end;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.ws-col {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}

.ws-col small {
  font-size: 10px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.ws-track {
  width: 100%;
  height: 44px;
  border-radius: 6px;
  background: color-mix(in srgb, var(--surface) 80%, transparent);
  display: flex;
  align-items: flex-end;
  overflow: hidden;
  padding: 2px;
}

.ws-fill {
  width: 100%;
  border-radius: 4px;
  background: linear-gradient(180deg, var(--accent) 0%, color-mix(in srgb, var(--accent) 40%, transparent) 100%);
  transition: height 0.35s cubic-bezier(0.22, 1, 0.36, 1), filter 0.18s ease;
}

.ws-col:hover .ws-fill {
  filter: brightness(1.18);
}

.ww-cell {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.ww-cell + .ww-cell {
  padding-left: 16px;
  border-left: 1px solid var(--line);
}

.ww-cell small {
  font-size: 11px;
  color: var(--muted);
}

.ww-cell strong {
  font-size: 14.5px;
  font-weight: 600;
  color: var(--text);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.ww-unit {
  font-weight: 400;
  font-size: 11.5px;
  color: var(--muted);
}

@media (max-width: 600px) {
  .wallet-balances-grid {
    grid-template-columns: 1fr;
    gap: 16px;
  }
  .wb-item.is-primary {
    padding-right: 0;
  }
  .wb-item.is-secondary {
    padding-left: 0;
    padding-top: 14px;
    border-left: 0;
    border-top: 1px solid var(--line);
  }
  .wallet-week-strip {
    grid-template-columns: 1fr;
    gap: 10px;
  }
  .ww-cell + .ww-cell {
    padding-left: 0;
    padding-top: 10px;
    border-left: 0;
    border-top: 1px solid var(--line);
  }
}

/* Usage 7-Day Panel */
.usage-panel,
.channel-panel,
.friends-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.usage-kpis {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.kpi-box {
  padding: 10px 12px;
  border-radius: var(--inner-radius);
  background: var(--surface-2);
  border: 1px solid var(--line);
  display: grid;
  gap: 2px;
}

.kpi-box small {
  font-size: 11px;
  color: var(--muted);
}

.kpi-box strong {
  font-size: 20px;
  line-height: 1.2;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.kpi-box span {
  font-size: 11px;
  color: var(--accent);
}

.usage-bars {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 8px;
  align-items: end;
  padding-top: 6px;
  margin-top: auto;
}

.usage-bar-col {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 5px;
}

.usage-bar-col small {
  font-size: 10px;
  color: var(--muted);
}

.usage-bar-track {
  width: 100%;
  height: 74px;
  border-radius: 8px;
  background: var(--surface-2);
  display: flex;
  align-items: flex-end;
  overflow: hidden;
  padding: 3px;
}

.usage-bar-fill {
  width: 100%;
  border-radius: 5px;
  background: linear-gradient(180deg, var(--accent) 0%, color-mix(in srgb, var(--accent) 45%, transparent) 100%);
  transition: height 0.45s cubic-bezier(0.22, 1, 0.36, 1), filter 0.2s ease;
}

.usage-bar-col:hover .usage-bar-fill {
  filter: brightness(1.18);
}

/* Channels & Self-Pool Panel */
.channel-list {
  display: grid;
  gap: 8px;
}

.channel-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 9px 11px;
  border-radius: var(--inner-radius);
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.node-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--muted);
  flex: none;
}

.node-dot.on {
  background: var(--green);
  box-shadow: 0 0 8px color-mix(in srgb, var(--green) 60%, transparent);
}

.latency-badge {
  font-size: 11px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  color: var(--muted);
  flex: none;
}

.latency-badge.on {
  color: var(--green);
}

.node-switch {
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11px;
  color: var(--muted);
  background: var(--surface);
  border: 1px solid var(--line);
  flex: none;
  transition: color 0.2s var(--ease), border-color 0.2s var(--ease), background 0.2s var(--ease);
}

.node-switch.on {
  color: var(--accent);
  border-color: var(--line-strong);
  background: var(--tint);
}

.channel-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: auto;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.mini-link-btn {
  min-height: 30px;
  padding: 4px 12px;
  font-size: 12px;
}

/* Upgraded Friends & Inbox Panel */
.friends-rows {
  display: grid;
  gap: 8px;
}

.friend-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: var(--inner-radius);
  background: var(--surface-2);
  border: 1px solid var(--line);
  transition: border-color 0.2s var(--ease);
}

.friend-row:hover {
  border-color: var(--line-strong);
}

.friend-avatar {
  width: 32px;
  height: 32px;
  font-size: 13px;
  flex: none;
}

.friend-mini-btn {
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11px;
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--line);
  transition: color 0.2s var(--ease), border-color 0.2s var(--ease), background 0.2s var(--ease);
}

.friend-mini-btn:hover {
  border-color: var(--line-strong);
}

.friend-mini-btn.accent-btn {
  color: var(--accent);
  border-color: var(--line-strong);
  background: var(--tint);
}

.portal-community-section {
  scroll-margin-top: 72px;
  padding-top: 0;
  min-height: calc(100dvh - 82px);
}

/* Constant-height morphing rail: 0px layout shift during magnetic dock/undock */
.community-rail {
  position: relative;
  height: 46px;
  margin-bottom: 16px;
}

.rail-layer {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  opacity: 0;
  pointer-events: none;
  transform: translateY(6px);
  transition: opacity 0.32s cubic-bezier(0.22, 1, 0.36, 1), transform 0.32s cubic-bezier(0.22, 1, 0.36, 1);
}

.rail-layer.active {
  opacity: 1;
  pointer-events: auto;
  transform: translateY(0);
}

.rail-cue {
  justify-content: center;
  gap: 8px;
  width: 100%;
  border-radius: 999px;
  font-size: 12px;
  color: var(--muted);
  background: var(--surface);
  border: 1px dashed var(--line-strong);
  transition: opacity 0.32s cubic-bezier(0.22, 1, 0.36, 1), transform 0.32s cubic-bezier(0.22, 1, 0.36, 1), color 0.24s var(--ease), border-color 0.24s var(--ease), background 0.24s var(--ease);
}

.rail-cue:hover {
  color: var(--accent);
  border-color: var(--accent);
  background: var(--tint);
}

.rail-docked {
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--line);
}

.snap-arrow {
  display: inline-flex;
  animation: snap-bob 1.8s ease-in-out infinite;
}

.return-home-btn {
  min-height: 34px;
  padding: 6px 14px;
}

.refresh-status {
  display: flex;
  align-items: center;
}

.refresh-pill,
.refresh-hint-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  padding: 5px 12px;
  border-radius: 999px;
  color: var(--muted);
  background: var(--surface);
  border: 1px solid var(--line);
  transition: color 0.2s var(--ease), border-color 0.2s var(--ease), background 0.2s var(--ease);
}

.refresh-pill.active,
.refresh-pill.done {
  color: var(--accent);
  border-color: var(--line-strong);
  background: var(--tint);
}

.refresh-hint-btn:hover {
  color: var(--accent);
  border-color: var(--line-strong);
}

.refresh-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--accent);
  animation: pulse-dot 0.8s ease-in-out infinite alternate;
}

/* Elastic Pull-to-Refresh Physics Stage */
.community-stage-wrap {
  position: relative;
}

.elastic-pull-indicator {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.24s ease, height 0.38s cubic-bezier(0.22, 1, 0.36, 1);
}

.elastic-pull-indicator.visible {
  opacity: 1;
}

.pull-ring-badge {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 14px;
  border-radius: 999px;
  background: var(--surface);
  border: 1px solid var(--line-strong);
  box-shadow: var(--shadow);
}

.pull-ring-svg {
  width: 18px;
  height: 18px;
  transform: rotate(-90deg);
}

.elastic-pull-indicator.spinning .pull-ring-svg {
  animation: spin-ring 0.85s linear infinite;
}

.pull-ring-track {
  fill: none;
  stroke: var(--line);
  stroke-width: 2.4;
}

.pull-ring-arc {
  fill: none;
  stroke: var(--accent);
  stroke-width: 2.4;
  stroke-linecap: round;
  transition: stroke-dashoffset 0.12s linear;
}

.pull-ring-text {
  font-size: 12px;
  color: var(--accent);
  font-weight: 500;
}

.community-stage-body {
  transition: transform 0.42s cubic-bezier(0.22, 1, 0.36, 1);
  will-change: transform;
}

.community-stage-body.pulling {
  transition: transform 0.08s linear;
}

@keyframes snap-bob {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(3px); }
}

@keyframes spin-ring {
  from { transform: rotate(-90deg); }
  to { transform: rotate(270deg); }
}

@keyframes pulse-dot {
  from { opacity: 0.35; transform: scale(0.8); }
  to { opacity: 1; transform: scale(1.15); }
}

@media (max-width: 1120px) {
  .span-7,
  .span-5,
  .span-6 {
    grid-column: span 6 / span 6;
  }
  .span-4 {
    grid-column: span 6 / span 6;
  }
}

@media (max-width: 820px) {
  .portal-bento-grid {
    gap: 12px;
  }
  .span-7,
  .span-5,
  .span-6,
  .span-4 {
    grid-column: span 12 / span 12;
  }
}
</style>
