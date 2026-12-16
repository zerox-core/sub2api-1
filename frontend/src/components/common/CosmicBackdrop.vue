<template>
  <div
    class="cosmic-backdrop pointer-events-none fixed inset-0 z-0 overflow-hidden select-none"
    :class="[`variant-${variant}`]"
    aria-hidden="true"
  >
    <!-- Dark Mode: Obsidian Deep Space + Warm Champagne-Amber Nebula (Zero Blue-Purple) -->
    <div class="cosmic-dark-layer absolute inset-0 hidden dark:block">
      <div class="cosmic-nebula-1" />
      <div class="cosmic-nebula-2" />
      <div class="cosmic-nebula-3" />

      <div class="cosmic-grid-dark" />

      <template v-if="variant !== 'console'">
        <div class="stars-layer stars-sm" />
        <div class="stars-layer stars-md" />
        <div class="stars-layer stars-lg" />

        <div class="star-flare" style="top: 11%; left: 16%; --delay: 0s; --size: 16px;" />
        <div class="star-flare" style="top: 22%; left: 82%; --delay: 1.5s; --size: 20px;" />
        <div class="star-flare" style="top: 44%; left: 74%; --delay: 3.1s; --size: 14px;" />
        <div class="star-flare" style="top: 72%; left: 26%; --delay: 2.2s; --size: 18px;" />
        <div class="star-flare" style="top: 84%; left: 88%; --delay: 0.9s; --size: 15px;" />

        <div v-if="variant === 'portal'" class="shooting-star shooting-star-1" />
        <div v-if="variant === 'portal'" class="shooting-star shooting-star-2" />
      </template>

      <div class="cosmic-vignette-dark" />
    </div>

    <!-- Light Mode: Daylight Alabaster + Crisp Architectural Grid + Warm Solar Halo -->
    <div class="cosmic-light-layer absolute inset-0 block dark:hidden">
      <div class="daylight-halo-1" />
      <div class="daylight-halo-2" />
      <div class="cosmic-grid-light" />
      <svg
        v-if="variant === 'portal'"
        class="daylight-orbits"
        viewBox="0 0 1440 900"
        fill="none"
        preserveAspectRatio="xMidYMid slice"
      >
        <circle cx="1220" cy="140" r="340" stroke="currentColor" stroke-width="0.8" stroke-dasharray="3 7" />
        <circle cx="1220" cy="140" r="520" stroke="currentColor" stroke-width="0.6" />
        <circle cx="160" cy="780" r="280" stroke="currentColor" stroke-width="0.7" stroke-dasharray="2 8" />
      </svg>
    </div>
  </div>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    variant?: 'portal' | 'market' | 'console'
  }>(),
  {
    variant: 'portal',
  },
)
</script>

<style scoped>
.cosmic-backdrop {
  background: var(--bg);
}

/* ===== DARK MODE: OBSIDIAN COSMIC ===== */
.cosmic-nebula-1 {
  position: absolute;
  left: -12%;
  top: -18%;
  width: 660px;
  height: 660px;
  border-radius: 9999px;
  background: radial-gradient(circle, rgba(245, 199, 107, 0.055) 0%, transparent 70%);
  filter: blur(80px);
}
.cosmic-nebula-2 {
  position: absolute;
  right: -10%;
  top: 22%;
  width: 580px;
  height: 580px;
  border-radius: 9999px;
  background: radial-gradient(circle, rgba(234, 152, 62, 0.038) 0%, transparent 72%);
  filter: blur(90px);
}
.cosmic-nebula-3 {
  position: absolute;
  bottom: -16%;
  left: 32%;
  width: 520px;
  height: 520px;
  border-radius: 9999px;
  background: radial-gradient(circle, rgba(217, 160, 74, 0.028) 0%, transparent 70%);
  filter: blur(80px);
}

.variant-console .cosmic-nebula-1 {
  opacity: 0.45;
}
.variant-console .cosmic-nebula-2,
.variant-console .cosmic-nebula-3 {
  opacity: 0.3;
}
.variant-market .stars-layer,
.variant-market .star-flare {
  opacity: 0.55;
}

.cosmic-grid-dark {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.022) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.022) 1px, transparent 1px);
  background-size: 60px 60px;
  mask-image: radial-gradient(ellipse 85% 75% at 50% 25%, black 25%, transparent 100%);
  -webkit-mask-image: radial-gradient(ellipse 85% 75% at 50% 25%, black 25%, transparent 100%);
}

.cosmic-vignette-dark {
  position: absolute;
  inset: 0;
  background: radial-gradient(ellipse at center, transparent 48%, rgba(7, 8, 12, 0.68) 100%);
}

.stars-layer {
  position: absolute;
  top: 0;
  left: 0;
  background: transparent;
  border-radius: 50%;
}

.stars-sm {
  width: 1px;
  height: 1px;
  box-shadow:
    3vw 8vh rgba(255, 255, 255, 0.4),
    12vw 16vh rgba(255, 255, 255, 0.35),
    23vw 5vh rgba(255, 255, 255, 0.48),
    35vw 19vh rgba(255, 255, 255, 0.25),
    46vw 11vh rgba(255, 255, 255, 0.42),
    59vw 22vh rgba(255, 255, 255, 0.32),
    72vw 9vh rgba(255, 255, 255, 0.5),
    84vw 18vh rgba(255, 255, 255, 0.3),
    93vw 6vh rgba(255, 255, 255, 0.45),
    8vw 36vh rgba(255, 255, 255, 0.3),
    19vw 49vh rgba(255, 255, 255, 0.4),
    31vw 39vh rgba(255, 255, 255, 0.22),
    44vw 53vh rgba(255, 255, 255, 0.38),
    58vw 42vh rgba(255, 255, 255, 0.28),
    69vw 56vh rgba(255, 255, 255, 0.42),
    81vw 45vh rgba(255, 255, 255, 0.35),
    91vw 58vh rgba(255, 255, 255, 0.26),
    14vw 74vh rgba(255, 255, 255, 0.38),
    28vw 82vh rgba(255, 255, 255, 0.28),
    47vw 76vh rgba(255, 255, 255, 0.44),
    63vw 86vh rgba(255, 255, 255, 0.32),
    78vw 72vh rgba(255, 255, 255, 0.4),
    89vw 89vh rgba(255, 255, 255, 0.3);
  animation: twinkle-subtle 7s ease-in-out infinite alternate;
}

.stars-md {
  width: 1.5px;
  height: 1.5px;
  box-shadow:
    16vw 14vh rgba(255, 255, 255, 0.65),
    39vw 9vh rgba(255, 255, 255, 0.55),
    66vw 17vh rgba(255, 255, 255, 0.72),
    88vw 27vh rgba(255, 255, 255, 0.52),
    11vw 52vh rgba(255, 255, 255, 0.6),
    33vw 62vh rgba(255, 255, 255, 0.48),
    55vw 36vh rgba(255, 255, 255, 0.68),
    75vw 50vh rgba(255, 255, 255, 0.58),
    22vw 86vh rgba(255, 255, 255, 0.62),
    51vw 88vh rgba(255, 255, 255, 0.54),
    83vw 78vh rgba(255, 255, 255, 0.66);
  animation: twinkle-mid 5.5s ease-in-out infinite alternate-reverse;
}

.stars-lg {
  width: 2.2px;
  height: 2.2px;
  box-shadow:
    20vw 25vh rgba(255, 248, 231, 0.85),
    52vw 14vh rgba(255, 255, 255, 0.8),
    79vw 32vh rgba(255, 245, 220, 0.82),
    12vw 69vh rgba(255, 255, 255, 0.75),
    68vw 76vh rgba(255, 248, 231, 0.78);
  animation: twinkle-bright 4.5s ease-in-out infinite alternate;
}

.star-flare {
  position: absolute;
  width: var(--size, 16px);
  height: var(--size, 16px);
  transform: translate(-50%, -50%);
  animation: flare-pulse 4.5s ease-in-out infinite;
  animation-delay: var(--delay, 0s);
}
.star-flare::before,
.star-flare::after {
  content: '';
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  border-radius: 9999px;
}
.star-flare::before {
  width: 100%;
  height: 1.2px;
  background: linear-gradient(90deg, transparent, rgba(255, 250, 235, 0.85), transparent);
}
.star-flare::after {
  width: 1.2px;
  height: 100%;
  background: linear-gradient(180deg, transparent, rgba(255, 250, 235, 0.85), transparent);
}

.shooting-star {
  position: absolute;
  width: 110px;
  height: 1px;
  background: linear-gradient(90deg, rgba(245, 199, 107, 0.85), rgba(255, 255, 255, 0.45), transparent);
  opacity: 0;
  transform: rotate(-32deg);
  filter: drop-shadow(0 0 4px rgba(245, 199, 107, 0.55));
}
.shooting-star-1 {
  top: 16%;
  right: 14%;
  animation: shoot 12s cubic-bezier(0.25, 0.1, 0.25, 1) 2.5s infinite;
}
.shooting-star-2 {
  top: 46%;
  right: 34%;
  animation: shoot 16s cubic-bezier(0.25, 0.1, 0.25, 1) 8s infinite;
}

/* ===== LIGHT MODE: DAYLIGHT ALABASTER ===== */
.daylight-halo-1 {
  position: absolute;
  right: -8%;
  top: -14%;
  width: 680px;
  height: 680px;
  border-radius: 9999px;
  background: radial-gradient(circle, rgba(217, 155, 43, 0.085) 0%, rgba(245, 199, 107, 0.025) 45%, transparent 70%);
  filter: blur(48px);
}
.daylight-halo-2 {
  position: absolute;
  left: -10%;
  bottom: -14%;
  width: 600px;
  height: 600px;
  border-radius: 9999px;
  background: radial-gradient(circle, rgba(148, 163, 184, 0.10) 0%, transparent 70%);
  filter: blur(56px);
}
.variant-console .daylight-halo-1 {
  opacity: 0.5;
}
.cosmic-grid-light {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(17, 19, 24, 0.032) 1px, transparent 1px),
    linear-gradient(90deg, rgba(17, 19, 24, 0.032) 1px, transparent 1px);
  background-size: 60px 60px;
  mask-image: radial-gradient(ellipse 88% 75% at 50% 20%, black 20%, transparent 100%);
  -webkit-mask-image: radial-gradient(ellipse 88% 75% at 50% 20%, black 20%, transparent 100%);
}
.daylight-orbits {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  color: rgba(184, 122, 20, 0.12);
}

@keyframes twinkle-subtle {
  0% { opacity: 0.45; }
  100% { opacity: 0.9; }
}
@keyframes twinkle-mid {
  0% { opacity: 0.35; }
  100% { opacity: 0.85; }
}
@keyframes twinkle-bright {
  0% { opacity: 0.55; }
  100% { opacity: 1; }
}
@keyframes flare-pulse {
  0%, 100% { opacity: 0.2; transform: translate(-50%, -50%) scale(0.75); }
  50% { opacity: 0.85; transform: translate(-50%, -50%) scale(1.1); }
}
@keyframes shoot {
  0% { opacity: 0; transform: translate(0, 0) rotate(-32deg); }
  2% { opacity: 0.85; }
  7% { opacity: 0; transform: translate(-340px, 210px) rotate(-32deg); }
  100% { opacity: 0; transform: translate(-340px, 210px) rotate(-32deg); }
}
@media (prefers-reduced-motion: reduce) {
  .stars-layer,
  .star-flare,
  .shooting-star {
    animation: none;
  }
  .shooting-star {
    display: none;
  }
}
</style>
