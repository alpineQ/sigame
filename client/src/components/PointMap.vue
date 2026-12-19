<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue';
import type { CurrentQuestion, Point } from '@sigame/shared';

const props = defineProps<{
  current: CurrentQuestion;
  editable: boolean;
  marker?: Point;
  highlight?: string;
  screen?: boolean;
}>();
const emit = defineEmits<{ mark: [point: Point] }>();
const viewport = ref<HTMLDivElement>();
const image = ref<HTMLImageElement>();
const zoom = ref(1);
const baseWidth = ref(0);
const target = computed(() => props.current.target);
const revealed = computed(() => props.current.phase === 'answer');

function fit() {
  const box = viewport.value;
  const img = image.value;
  if (!box || !img?.naturalWidth) return;
  baseWidth.value = Math.min(
    box.clientWidth,
    (box.clientHeight * img.naturalWidth) / img.naturalHeight,
  );
}
const resize = new ResizeObserver(fit);
onMounted(() => {
  resize.observe(viewport.value!);
  fit();
});
onUnmounted(() => resize.disconnect());

async function scale(delta: number) {
  const box = viewport.value!;
  const rect = image.value!.getBoundingClientRect();
  const bounds = box.getBoundingClientRect();
  const center = props.marker ?? {
    x: (bounds.left + box.clientWidth / 2 - rect.left) / rect.width,
    y: (bounds.top + box.clientHeight / 2 - rect.top) / rect.height,
  };
  zoom.value = Math.max(1, Math.min(5, zoom.value + delta));
  await nextTick();
  box.scrollLeft = center.x * box.scrollWidth - box.clientWidth / 2;
  box.scrollTop = center.y * box.scrollHeight - box.clientHeight / 2;
}

function mark(event: MouseEvent) {
  if (!props.editable) return;
  const rect = image.value!.getBoundingClientRect();
  const clamp = (n: number) => Math.min(1, Math.max(0, n));
  emit('mark', {
    x: clamp((event.clientX - rect.left) / rect.width),
    y: clamp((event.clientY - rect.top) / rect.height),
  });
}

function position(p: Point) {
  return { left: p.x * 100 + '%', top: p.y * 100 + '%' };
}
</script>

<template>
  <div class="map" :class="{ screen }">
    <div ref="viewport" class="viewport">
      <div class="surface" :style="{ width: baseWidth * zoom + 'px' }">
        <img
          ref="image"
          :src="'/media/' + current.image"
          :alt="current.text || 'Изображение вопроса'"
          :class="{ editable }"
          draggable="false"
          @load="fit"
          @click="mark"
        />
        <div
          v-if="target"
          class="zone"
          :style="{
            ...position(target),
            width: (200 * target.radius) / target.aspect + '%',
            height: 200 * target.radius + '%',
          }"
        />
        <template v-if="revealed">
          <template v-for="(entry, i) in current.answerers" :key="entry.id">
            <span
              v-if="entry.point"
              class="pin"
              :class="[entry.result, { highlight: highlight === entry.id }]"
              :style="position(entry.point)"
            >
              {{ i + 1 }}
            </span>
          </template>
        </template>
        <span v-else-if="marker" class="pin" :style="position(marker)">+</span>
      </div>
    </div>
    <div v-if="!screen" class="zoom">
      <button class="btn" :disabled="zoom === 1" aria-label="Отдалить" @click="scale(-1)">−</button>
      <button class="btn" aria-label="Сбросить масштаб" @click="scale(1 - zoom)">
        {{ zoom }}×
      </button>
      <button
        class="btn"
        :disabled="zoom === 5 || !baseWidth"
        aria-label="Приблизить"
        @click="scale(1)"
      >
        +
      </button>
    </div>
  </div>
</template>

<style scoped>
.map {
  min-width: 0;
  width: 100%;
}
.viewport {
  height: clamp(210px, 42dvh, 540px);
  display: flex;
  align-items: flex-start;
  background: #050912;
  border-radius: 14px;
  overflow: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
}
.screen .viewport {
  height: 58dvh;
}
.surface {
  position: relative;
  flex: none;
  margin: auto;
  overflow: hidden;
}
img {
  display: block;
  width: 100%;
  user-select: none;
  -webkit-touch-callout: none;
}
.editable {
  cursor: crosshair;
}
.pin,
.zone {
  position: absolute;
  transform: translate(-50%, -50%);
  pointer-events: none;
  border-radius: 50%;
}
.zone {
  border: 3px solid #00e994;
  background: #00e99440;
  box-shadow: 0 0 0 2px #052924;
}
.pin {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  background: var(--gold);
  border: 2px solid white;
  box-shadow: 0 1px 5px #000b;
  color: #080e21;
  font: 800 16px/1 var(--font);
}
.right {
  background: var(--green);
}
.pin.highlight {
  z-index: 1;
  outline: 3px solid var(--gold);
  box-shadow: 0 0 0 6px #10162b;
}
.wrong,
.shield {
  background: var(--red);
}
.zoom {
  display: flex;
  justify-content: center;
  gap: 8px;
  margin-top: 10px;
}
.zoom .btn {
  padding: 8px 18px;
  font-size: 18px;
}
</style>
