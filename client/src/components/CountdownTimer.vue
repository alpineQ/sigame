<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';

const props = defineProps<{
  timer: { running: boolean; remainingMs: number } | null;
}>();

const ms = ref(0);
const maxMs = ref(0);
let intervalId: ReturnType<typeof setInterval> | null = null;
let anchor = 0;
let base = 0;

function stop() {
  if (intervalId) {
    clearInterval(intervalId);
    intervalId = null;
  }
}
function update() {
  const elapsed = Date.now() - anchor;
  ms.value = Math.max(0, base - elapsed);
  if (ms.value <= 0) stop();
}

watch(
  () => props.timer,
  (t) => {
    stop();
    if (!t) {
      ms.value = 0;
      maxMs.value = 0;
      return;
    }
    base = t.remainingMs;
    anchor = Date.now();
    ms.value = t.remainingMs;
    if (t.remainingMs > maxMs.value) maxMs.value = t.remainingMs;
    if (t.running) intervalId = setInterval(update, 100);
  },
  { immediate: true },
);
onUnmounted(stop);

const R = 30;
const C = 2 * Math.PI * R;
const seconds = computed(() => Math.ceil(ms.value / 1000));
const frac = computed(() =>
  maxMs.value > 0 ? Math.min(1, Math.max(0, ms.value / maxMs.value)) : 0,
);
const dashoffset = computed(() => C * (1 - frac.value));
const urgent = computed(() => ms.value <= 5000 && ms.value > 0);
const paused = computed(() => props.timer && !props.timer.running);
</script>

<template>
  <div v-if="timer" class="timer" :class="{ urgent, paused }">
    <svg viewBox="0 0 72 72" class="ring">
      <circle class="track" cx="36" cy="36" :r="R" />
      <circle
        class="prog"
        cx="36"
        cy="36"
        :r="R"
        :stroke-dasharray="C"
        :stroke-dashoffset="dashoffset"
      />
    </svg>
    <div class="mid">
      <span class="sec">{{ seconds }}</span>
      <span class="lbl">{{ paused ? '⏸' : 'сек' }}</span>
    </div>
  </div>
</template>

<style scoped>
.timer {
  position: relative;
  width: 76px;
  height: 76px;
  display: grid;
  place-items: center;
}
.ring {
  position: absolute;
  inset: 0;
  transform: rotate(-90deg);
}
.track {
  fill: rgba(10, 20, 46, 0.7);
  stroke: rgba(255, 255, 255, 0.12);
  stroke-width: 6;
}
.prog {
  fill: none;
  stroke: var(--blue);
  stroke-width: 6;
  stroke-linecap: round;
  transition:
    stroke-dashoffset 0.2s linear,
    stroke 0.3s;
  filter: drop-shadow(0 0 6px rgba(110, 168, 255, 0.7));
}
.mid {
  display: flex;
  flex-direction: column;
  align-items: center;
  line-height: 1;
  z-index: 1;
}
.sec {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 900;
  color: #fff;
}
.lbl {
  font-size: 9px;
  letter-spacing: 1px;
  text-transform: uppercase;
  color: var(--text-dim);
  margin-top: 2px;
}
.timer.paused .prog {
  stroke: var(--text-dim);
  filter: none;
}
.timer.urgent .prog {
  stroke: var(--red);
  filter: drop-shadow(0 0 8px rgba(255, 93, 120, 0.9));
}
.timer.urgent {
  animation: tpulse 0.8s ease-in-out infinite;
}
.timer.urgent .sec {
  color: #ffd7dd;
}
@keyframes tpulse {
  0%,
  100% {
    transform: scale(1);
  }
  50% {
    transform: scale(1.09);
  }
}
</style>
