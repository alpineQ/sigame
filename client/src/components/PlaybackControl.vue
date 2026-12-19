<script setup lang="ts">
import { computed } from 'vue';
import type { HostAction, PlaybackMode } from '@sigame/shared';
import { hostAction, state } from '../socket';
import SoundControl from './SoundControl.vue';

const media = computed(() => state.game?.playback);
const labels = {
  loading: 'Ожидание табло',
  playing: 'Воспроизведение',
  paused: 'Пауза',
  buzzed: 'Пауза на ответ',
  ended: 'Завершено',
  error: 'Ошибка на табло',
};
const active = computed(
  () => media.value?.status === 'playing' || media.value?.status === 'loading',
);
function command(command: Extract<HostAction, { a: 'media' }>['command'], index?: number) {
  if (media.value) hostAction({ a: 'media', command, mediaId: media.value.id, index });
}
</script>

<template>
  <div v-if="media" class="remote">
    <strong
      >{{ media.video ? 'Видео' : 'Аудио' }} ·
      {{ state.game?.screenConnected ? labels[media.status] : 'Табло не подключено' }}</strong
    >
    <div class="buttons">
      <button v-if="active" class="btn" @click="command('pause')">Пауза</button>
      <button
        v-else-if="media.status === 'paused' || media.status === 'buzzed'"
        class="btn btn-gold"
        @click="command('resume')"
      >
        Продолжить
      </button>
      <button class="btn" @click="command('replay')">Сначала</button>
      <button v-if="media.status !== 'ended'" class="btn" @click="command('skip')">
        Завершить показ
      </button>
      <select
        v-if="media.video && media.file.endsWith('.mp4')"
        aria-label="Режим видео"
        :value="media.mode"
        @change="command(($event.target as HTMLSelectElement).value as PlaybackMode)"
      >
        <option value="auto">Авто</option>
        <option value="tv">Режим ТВ</option>
        <option value="mp4">MP4</option>
        <option value="webm">WebM</option>
      </select>
    </div>
    <div v-if="media.count > 1" class="buttons">
      <button
        v-for="i in media.count"
        :key="i"
        class="btn"
        :class="{ 'btn-gold': i - 1 === media.index }"
        @click="command('clip', i - 1)"
      >
        Фрагмент {{ i }}
      </button>
    </div>
    <span v-if="media.status === 'error'"
      >Повторите показ или завершите его, чтобы продолжить игру.</span
    >
    <details>
      <summary>Звук на табло</summary>
      <SoundControl />
    </details>
  </div>
</template>

<style scoped>
summary {
  cursor: pointer;
  color: var(--text-dim);
  padding: 5px 0;
}
.remote {
  display: grid;
  gap: 10px;
  text-align: left;
  padding: 12px;
  background: rgba(0, 0, 0, 0.25);
  border-radius: 12px;
}
.buttons {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.buttons .btn,
select {
  min-height: 44px;
  font-size: 15px;
  padding: 8px 14px;
}
select {
  background: var(--bg-2);
  color: var(--text);
  border-radius: 10px;
  border: 1px solid var(--border-str);
}
</style>
