<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { Playback } from '@sigame/shared';
import { reportPlayback, state } from '../socket';
import { preferTv, soundtrack } from '../playback';
import TvClip from './TvClip.vue';

const props = defineProps<{ media: Playback }>();
const { id, file, video, mode } = props.media;
const canSwitch = file.endsWith('.mp4');
const formats = !video
  ? ['audio']
  : !canSwitch
    ? ['native']
    : mode !== 'auto'
      ? [mode]
      : preferTv
        ? ['tv', 'mp4', 'webm']
        : ['mp4', 'webm', 'tv'];
const index = ref(0);
const format = computed(() => formats[index.value]);
const native = ref<HTMLVideoElement>();
const paused = computed(() => ['buzzed', 'paused'].includes(props.media.status));
const caption = computed(() => {
  const g = state.game;
  if (g?.current) return g.current.phase === 'answer' ? '' : g.current.text;
  return g?.final?.phase === 'done' ? '' : g?.final?.text;
});
const source = '/media/' + encodeURIComponent(file);
let active: HTMLMediaElement | undefined;
let disposed = false;

function release() {
  if (!active) return;
  const el = active;
  active = undefined;
  el.onended = el.onplaying = el.onerror = null;
  el.pause();
  el.removeAttribute('src');
  el.load();
}

function fallback() {
  if (disposed) return;
  release();
  if (index.value + 1 < formats.length) index.value++;
  else reportPlayback(id, 'error');
}

function sync() {
  const el = active;
  if (!el) return;
  if (paused.value) el.pause();
  else if (el.ended) reportPlayback(id, 'ended');
  else
    void el.play().catch(() => {
      if (active === el && !paused.value) fallback();
    });
}

function volume() {
  const sound = state.game?.sound;
  if (!active || !sound) return;
  active.muted = sound.muted;
  active.volume = sound.volume / 100;
}

function start() {
  if (disposed) return;
  const el = format.value === 'tv' || !video ? soundtrack : native.value;
  if (!el) return;
  active = el;
  el.onended = () => reportPlayback(id, 'ended');
  el.onplaying = () => reportPlayback(id, 'playing');
  el.onerror = fallback;
  volume();
  el.src =
    format.value === 'tv'
      ? '/tv/' + encodeURIComponent(file) + '/sound.mp3'
      : source + (format.value === 'webm' ? '.webm' : '');
  sync();
}
function load() {
  if (format.value !== 'tv') start();
}
onMounted(load);
watch(format, load, { flush: 'post' });
watch(paused, sync);
watch(() => state.game?.sound, volume);
onBeforeUnmount(() => {
  disposed = true;
  release();
});
</script>

<template>
  <div v-if="video" v-show="media.status !== 'buzzed'" class="movie">
    <TvClip v-if="format === 'tv'" :file="file" @ready="start" @unavailable="fallback" />
    <video v-else ref="native" :key="format" playsinline preload="auto" />
    <div v-if="caption" class="caption">{{ caption }}</div>
    <div v-if="media.status === 'paused'" class="pause">Пауза</div>
  </div>
</template>

<style scoped>
.movie {
  position: fixed;
  inset: 0;
  z-index: 100;
  background: #000;
  pointer-events: none;
}
.movie video,
.movie :deep(canvas) {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
}
.caption,
.pause {
  position: absolute;
  left: 0;
  right: 0;
  text-align: center;
  font-size: clamp(20px, 2.4vw, 46px);
  font-weight: 700;
  line-height: 1.2;
  color: white;
  text-shadow: 0 2px 6px black;
}
.caption {
  bottom: 0;
  padding: 5vh 5vw 3vh;
  background: linear-gradient(transparent, rgba(0, 0, 0, 0.8));
}
.pause {
  top: 5vh;
}
</style>
