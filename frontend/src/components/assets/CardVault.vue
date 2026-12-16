<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import TransferRow from '@/components/portal/TransferRow.vue'
import { VueDraggable } from 'vue-draggable-plus'
import { useRoute } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import ETokenGuide from '@/components/rewards/ETokenGuide.vue'
import { usePreviewStore, models, series, number, money, cents, type Card } from '@/mock/store'
import Sheet from '@/components/assets/AssetSheet.vue'
const p = usePreviewStore()
const { t } = useI18n()
const tab = ref(useRoute().query.tab === 'pending' ? 1 : 0)
const grouped = ref(false)
const model = ref(1)
const hovered = ref(0)
const pinned = ref(0)
const selection = ref<Card>()
const price = ref(0)
const tabs = computed(() => [
  { name: '生效中', cards: p.active },
  {
    name: '封存金库',
    cards: p.cards.filter((c) => ['pending_claim', 'sealed', 'listed'].includes(c.status)),
  },
  {
    name: '核销历史',
    cards: p.cards.filter((c) => ['spent', 'gifted', 'sold'].includes(c.status)),
  },
  {
    name: '待确认转让',
    cards: p.transfers.filter((tr) => tr.state === 'pending').flatMap((tr) => tr.cards),
  },
])
const groups = computed(() =>
  models.map((_, i) => p.active.filter((c) => series[c.sku].models.includes(i))),
)
function move(index: number, to: number) {
  const next = [...p.active]
  next.splice(to, 0, ...next.splice(index, 1))
  p.active = next
}
function open(card: Card) {
  selection.value = card
  price.value = (p.book(card.sku)[0]?.price ?? series[card.sku].floor) / 100
}
function confirm() {
  if (!selection.value || !p.manage([selection.value.id], 'list', [cents(price.value)])) return
  p.notify('挂单已发布至交易市场')
  selection.value = undefined
}
</script>
<template>
  <div class="asset-ui stack">
    <div class="tabs">
      <button v-for="(t, i) in tabs" :key="t.name" :aria-pressed="tab === i" @click="tab = i">
        {{ t.name }} · {{ t.cards.length }}
      </button>
    </div>
    <template v-if="tab === 0">
      <section class="surface">
        <div class="line flex-wrap">
          <h3>模型扣费顺位</h3>
          <select v-model="model" aria-label="透视模型">
            <option v-for="(m, i) in models" :key="m" :value="i">{{ m }}</option>
          </select>
        </div>
        <div class="chain">
          <span
            v-for="(c, i) in p.active"
            :key="c.id"
            :class="{ hit: groups[model].includes(c), first: groups[model][0] === c }"
            >#{{ i + 1 }} ·
            {{
              groups[model][0] === c ? '首扣' : groups[model].includes(c) ? '续扣' : '跳过'
            }}</span
          >
        </div>
        <p>
          {{
            groups[model].length
              ? '按全局顺位抵扣，卡内 eToken 不足时顺延。'
              : '无匹配卡片，直接使用余额。'
          }}
          赠送余额优先于付费余额。
        </p>
      </section>
      <div class="line">
        <h3>生效中卡包</h3>
        <div class="segments">
          <button :aria-pressed="!grouped" @click="grouped = false">全局顺位</button
          ><button :aria-pressed="grouped" @click="grouped = true">按模型分类</button>
        </div>
      </div>
      <template v-if="grouped">
        <div v-for="(group, i) in groups" :key="i">
          <h3 class="mb-3">{{ models[i] }} <small class="inline">· 只读</small></h3>
          <div class="replicas">
            <button
              v-for="c in group"
              :key="c.id"
              class="replica"
              :data-sku="c.sku"
              :aria-pressed="pinned === c.id"
              :class="{ linked: (hovered || pinned) === c.id }"
              @mouseenter="hovered = c.id"
              @mouseleave="hovered = 0"
              @click="pinned = pinned === c.id ? 0 : c.id"
            >
              <span class="line"
                ><b class="rank">#{{ p.active.indexOf(c) + 1 }}</b
                ><span v-if="c.sku === 3" class="tag">多模型共享</span></span
              >
              <b class="series-name">{{ series[c.sku].name }}</b>
              <small>{{ number(c.left) }} eToken · {{ c.id }}</small>
            </button>
            <p v-if="!group.length">无匹配卡片</p>
          </div>
        </div>
      </template>
      <VueDraggable v-else v-model="p.active" handle=".grip" :animation="200" class="tickets">
        <div v-for="(c, i) in p.active" :key="c.id">
          <div class="ticket grip" :data-sku="c.sku">
            <div class="line">
              <b class="series-name">{{ series[c.sku].name }}</b><span class="rank ml-auto"
                >#{{ i + 1 }}</span
              ><Icon name="arrowsUpDown" />
            </div>
            <div class="flex items-center gap-2">
              <span class="ticket-provider">{{ series[c.sku].displayLabel }}</span>
              <span v-if="c.sku === 3" class="tag">多模型共享</span>
            </div>
            <strong class="flex items-baseline gap-1.5"
              >{{ number(c.left) }} <span>eToken</span><ETokenGuide
            /></strong>
            <div class="meter">
              <i :style="{ transform: 'scaleX(' + c.left / series[c.sku].units + ')' }" />
            </div>
            <div class="line">
              <small>{{ t('portal.valid') }}</small>
              <span class="ticket-serial">{{ c.code }}</span>
            </div>
          </div>
          <div class="line pt-2">
            <button class="link" :disabled="!i" @click="move(i, 0)">置顶</button>
            <div class="flex gap-2">
              <button class="tool" title="上移" :disabled="!i" @click="move(i, i - 1)">
                <Icon name="arrowUp" size="sm" /></button
              ><button
                class="tool"
                title="下移"
                :disabled="i === p.active.length - 1"
                @click="move(i, i + 1)"
              >
                <Icon name="arrowDown" size="sm" />
              </button>
            </div>
          </div>
        </div>
      </VueDraggable>
    </template>
    <template v-else-if="tab === 3">
      <TransferRow v-for="tr in p.transfers" :key="tr.id" :item="tr" />
    </template>
    <div v-else class="tickets">
      <div v-for="c in tabs[tab].cards" :key="c.id">
        <div class="ticket" :data-sku="c.sku">
          <div class="line">
            <b class="series-name">{{ series[c.sku].name }}</b><span class="tag">{{
              c.status === 'pending_claim'
                ? '待领取'
                : c.status === 'listed'
                  ? '在售'
                  : c.status === 'spent'
                    ? '已核销'
                    : c.status === 'gifted'
                      ? '已转赠'
                      : c.status === 'sold'
                        ? '已售出'
                        : '封存'
            }}</span>
          </div>
          <div class="flex items-center gap-2">
            <span class="ticket-provider">{{ series[c.sku].displayLabel }}</span>
          </div>
          <strong class="flex items-baseline gap-1.5"
            >{{ c.sku === 2 ? t('portal.resetValue') : number(c.left) }}
            <span v-if="c.sku !== 2">eToken</span><ETokenGuide v-if="c.sku !== 2"
          /></strong>
          <div v-if="c.sku !== 2" class="meter">
            <i :style="{ transform: 'scaleX(' + c.left / series[c.sku].units + ')' }" />
          </div>
          <div class="line">
            <small><template v-if="tab === 1">{{
              t(c.sku === 2 ? 'portal.resetValid' : 'portal.valid')
            }}</template><template v-else>{{ series[c.sku].code }}</template></small>
            <span class="ticket-serial">{{ c.code }}</span>
          </div>
        </div>
        <div class="flex flex-wrap gap-2 pt-3 items-center">
          <button v-if="c.status === 'pending_claim'" class="primary" @click="p.unpack(c)">
            领取到封存库
          </button>
          <template v-if="c.status === 'sealed'"
            ><button class="primary" @click="p.unpack(c)">
              {{ c.sku === 2 ? '预览返还' : '激活' }}</button
            ><button class="secondary" @click="open(c)">挂单出售</button>
            <button class="secondary" @click="p.startTransfer(undefined, c.id)">转卡</button>
          </template>
          <template v-if="c.status === 'listed'">
            <RouterLink class="link" :to="'/console/market?sku=' + c.sku + '&listing=' + c.id"
              >{{ money(c.price) }} · 查看挂单</RouterLink
            >
            <button class="secondary" @click="p.manage([c.id], 'remove')">撤单</button>
          </template>
          <p v-if="c.status === 'spent'">{{ c.note }}</p>
        </div>
      </div>
    </div>
    <p v-if="!tabs[tab].cards.length && tab !== 3">暂无卡片</p>
    <Sheet
      v-if="selection"
      can-back
      @back="selection = undefined"
      title="挂单出售"
      @close="selection = undefined"
    >
      <form @submit.prevent="confirm">
        <b>{{ series[selection.sku].code }} / {{ selection.id }}</b>
        <label
          >出售单价 ($)<input
            v-model.number="price"
            type="number"
            min="0.01"
            step="0.01"
            max="100000"
            required
        /></label>
        <button class="primary">确认挂单</button>
      </form>
    </Sheet>
  </div>
</template>
