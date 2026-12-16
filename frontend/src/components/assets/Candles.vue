<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { money, stamp, type Trade } from '@/mock/store'
const props = defineProps<{ tape: Trade[] }>()
const periods = { '15m': 15, '1h': 60, '4h': 240, '1d': 1440 }
const period = ref<keyof typeof periods>('1h')
const ma = ref(true)
const canvas = ref<HTMLCanvasElement>()
const bars = computed(() => {
  const span = periods[period.value] * 60000
  const rows: { time: number; o: number; h: number; l: number; c: number; v: number }[] = []
  for (const { price, qty, time } of props.tape) {
    const at = Math.floor(time / span) * span
    const last = rows[rows.length - 1]
    if (!last || last.time !== at) {
      const o = last?.c ?? price
      rows.push({ time: at, o, h: Math.max(o, price), l: Math.min(o, price), c: price, v: qty })
    } else {
      last.h = Math.max(last.h, price)
      last.l = Math.min(last.l, price)
      last.c = price
      last.v += qty
    }
  }
  return rows.slice(-54)
})
const index = ref(-1)
const focus = computed(() => bars.value[index.value] ?? bars.value[bars.value.length - 1])
let point: { x: number; y: number } | undefined
let frame = 0
function request() {
  if (!frame) frame = requestAnimationFrame(draw)
}
function draw() {
  frame = 0
  const el = canvas.value
  const ctx = el?.getContext('2d')
  if (!el || !ctx || !el.clientWidth) return
  const ratio = window.devicePixelRatio || 1
  const w = el.clientWidth,
    h = el.clientHeight
  if (el.width !== Math.round(w * ratio) || el.height !== Math.round(h * ratio)) {
    el.width = Math.round(w * ratio)
    el.height = Math.round(h * ratio)
  }
  ctx.setTransform(ratio, 0, 0, ratio, 0, 0)
  ctx.clearRect(0, 0, w, h)
  const data = bars.value
  const plot = w - 54,
    step = plot / data.length
  const low = Math.min(...data.map((b) => b.l)),
    high = Math.max(...data.map((b) => b.h))
  const maxV = Math.max(...data.map((b) => b.v))
  const x = (i: number) => (i + 0.5) * step
  const y = (price: number) => 12 + ((high - price) / (high - low || 1)) * (h - 100)
  const line = (x1: number, y1: number, x2: number, y2: number, color: string) => {
    ctx.strokeStyle = color
    ctx.beginPath()
    ctx.moveTo(x1, y1)
    ctx.lineTo(x2, y2)
    ctx.stroke()
  }
  ctx.font = '11px Consolas, monospace'
  ctx.fillStyle = '#899894'
  for (let i = 0; i <= 4; i++) {
    const value = high - ((high - low) * i) / 4
    line(0, y(value), plot, y(value), '#86949236')
    ctx.fillText(money(value), plot + 6, y(value) + 4)
  }
  let last = 0
  data.forEach((b, i) => {
    const color = b.c >= b.o ? '#19b393' : '#eb776d'
    const width = Math.max(2, step * 0.68)
    line(x(i), y(b.h), x(i), y(b.l), color)
    ctx.fillStyle = color
    ctx.fillRect(
      x(i) - width / 2,
      Math.min(y(b.o), y(b.c)),
      width,
      Math.max(1, Math.abs(y(b.o) - y(b.c))),
    )
    ctx.fillStyle = color + '70'
    ctx.fillRect(x(i) - width / 2, h - 24, width, (-48 * b.v) / maxV)
    if (ma.value && i >= 4) {
      const avg = y(data.slice(i - 4, i + 1).reduce((n, v) => n + v.c, 0) / 5)
      if (i > 4) line(x(i - 1), last, x(i), avg, '#d6a14c')
      last = avg
    }
    if (i % (w < 440 ? 18 : 12) === 0) {
      ctx.fillStyle = '#899894'
      const label = stamp(b.time)
      ctx.fillText(period.value === '15m' ? label.slice(-8, -3) : label.slice(0, 5), i * step, h - 5)
    }
  })
  index.value = point ? Math.min(data.length - 1, Math.max(0, Math.floor(point.x / step))) : -1
  if (point) {
    ctx.setLineDash([4, 4])
    line(x(index.value), 0, x(index.value), h - 20, '#879894')
    line(0, point.y, plot, point.y, '#879894')
    ctx.setLineDash([])
  }
}
function move(e: PointerEvent) {
  point = { x: e.offsetX, y: e.offsetY }
  request()
}
function leave() {
  point = undefined
  request()
}
const observer = new ResizeObserver(request)
watch([bars, ma], request)
onMounted(() => {
  observer.observe(canvas.value!)
  window.addEventListener('resize', request)
  request()
})
onUnmounted(() => {
  observer.disconnect()
  window.removeEventListener('resize', request)
  cancelAnimationFrame(frame)
})
</script>
<template>
  <div class="line flex-wrap">
    <div class="segments">
      <button
        v-for="(_, key) in periods"
        :key="key"
        :aria-pressed="period === key"
        @click="period = key"
      >
        {{ key }}
      </button>
    </div>
    <label class="line">MA5<input v-model="ma" role="switch" type="checkbox" /></label>
  </div>
  <div class="my-3 flex flex-wrap gap-x-3 text-xs font-mono">
    <span>{{ stamp(focus.time) }}</span><span v-for="k in ['o', 'h', 'l', 'c'] as const" :key="k"
      >{{ k.toUpperCase() }} {{ money(focus[k]) }}</span
    ><span>V {{ focus.v }}</span>
  </div>
  <div class="relative">
    <canvas
      ref="canvas"
      class="w-full h-80 cursor-crosshair touch-pan-y"
      aria-label="蜡烛图与成交量"
      @pointermove="move"
      @pointerdown="move"
      @pointerleave="leave"
    />
    <div
      v-if="index >= 0 && focus"
      class="pointer-events-none absolute top-2 rounded bg-gray-950/90 p-3 font-mono text-xs text-white"
      :class="index > bars.length / 2 ? 'left-1' : 'right-1'"
    >
      {{ stamp(focus.time) }}
      <div v-for="field in ['o', 'h', 'l', 'c'] as const" :key="field">
        {{ field.toUpperCase() }} {{ money(focus[field]) }}
      </div>
      V {{ focus.v }}
    </div>
  </div>
</template>
