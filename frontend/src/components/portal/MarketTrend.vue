<script setup lang="ts">
import { ref, watch } from 'vue'
import { useResizeObserver } from '@vueuse/core'
const props = defineProps<{ prices: number[] }>()
const canvas = ref<HTMLCanvasElement>()
function render() {
  const el = canvas.value
  const ctx = el?.getContext('2d')
  if (!el || !ctx) return
  const { clientWidth: w, clientHeight: h } = el
  const ratio = window.devicePixelRatio || 1
  el.width = Math.round(w * ratio)
  el.height = Math.round(h * ratio)
  ctx.scale(ratio, ratio)
  const min = Math.min(...props.prices)
  const range = Math.max(...props.prices) - min || 1
  const color = getComputedStyle(el).getPropertyValue('--series').trim()
  const dx = w / Math.max(1, props.prices.length - 1)
  const y = (v: number) => h - 10 - ((h - 20) * (v - min)) / range
  ctx.beginPath()
  ctx.moveTo(0, y(props.prices[0]))
  for (let i = 1; i < props.prices.length - 1; i++) {
    const current = y(props.prices[i])
    const next = y(props.prices[i + 1])
    ctx.quadraticCurveTo(dx * i, current, dx * (i + 0.5), (current + next) / 2)
  }
  ctx.lineTo(w, y(props.prices[props.prices.length - 1]))
  ctx.lineWidth = 2
  ctx.strokeStyle = color
  ctx.stroke()
  ctx.lineTo(w, h)
  ctx.lineTo(0, h)
  const gradient = ctx.createLinearGradient(0, 0, 0, h)
  gradient.addColorStop(0, color + '30')
  gradient.addColorStop(1, color + '00')
  ctx.fillStyle = gradient
  ctx.fill()
}
useResizeObserver(canvas, render)
watch(() => props.prices, render, { flush: 'post' })
</script>
<template><canvas ref="canvas" class="block h-36 w-full" aria-hidden="true" /></template>
