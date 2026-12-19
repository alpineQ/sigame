<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref } from 'vue';

// На ТВ можно показать ролик без аппаратного видеослоя. В одном JPEG
// лежит секунда видео (3 × 5 кадров), часы воспроизведения даёт MP3.
import { soundtrack } from '../playback';

const props = defineProps<{ file: string }>();
const emit = defineEmits<{ ready: []; unavailable: [] }>();
const base = '/tv/' + encodeURIComponent(props.file) + '/';
const canvas = ref<HTMLCanvasElement>();

const sheets = new Map<number, HTMLImageElement>();
let ready = false;
let frames = 0;
let lastFrame = -1;
let timer = 0;
let disposed = false;

function preload(index: number) {
  if (index * 15 >= frames || sheets.has(index)) return;
  const image = new Image();
  sheets.set(index, image);
  image.onerror = () => {
    if (!disposed && sheets.has(index)) emit('unavailable');
  };
  image.src = base + index + '.jpg';
}

function render() {
  if (disposed || !canvas.value) return;
  const frame = Math.min(frames - 1, Math.floor((ready ? soundtrack.currentTime : 0) * 15));
  const index = Math.floor(frame / 15);
  for (const n of sheets.keys()) {
    if (n < index || n > index + 2) sheets.delete(n);
  }
  preload(index);
  preload(index + 1);
  preload(index + 2);
  const sheet = sheets.get(index);
  if (frame !== lastFrame && sheet?.complete && sheet.naturalWidth) {
    const x = (frame % 3) * 640;
    const y = Math.floor((frame % 15) / 3) * 360;
    canvas.value.getContext('2d')!.drawImage(sheet, x, y, 640, 360, 0, 0, 640, 360);
    lastFrame = frame;
    if (!ready) {
      ready = true;
      emit('ready');
    }
  }
  timer = requestAnimationFrame(render);
}

onMounted(async () => {
  try {
    const response = await fetch(base + 'frames.json');
    if (!response.ok) throw Error();
    frames = (await response.json()).frames;
    if (!Number.isInteger(frames) || frames < 1) throw Error();
    if (disposed) return;
    render();
  } catch {
    if (!disposed) emit('unavailable');
  }
});

onBeforeUnmount(() => {
  disposed = true;
  cancelAnimationFrame(timer);
  sheets.clear();
});
</script>

<template>
  <canvas ref="canvas" width="640" height="360" />
</template>
