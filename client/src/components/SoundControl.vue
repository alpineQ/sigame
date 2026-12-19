<script setup lang="ts">
import { computed } from 'vue';
import type { SoundSettings } from '@sigame/shared';
import { state, hostAction } from '../socket';
const sound = computed(() => state.game?.sound);
function change(patch: Partial<SoundSettings>) {
  if (sound.value) hostAction({ a: 'sound', sound: { ...sound.value, ...patch } });
}
</script>

<template>
  <div v-if="sound" class="sound">
    <select
      class="music"
      aria-label="Фоновая музыка"
      :value="sound.music"
      @change="
        change({ music: ($event.target as HTMLSelectElement).value as SoundSettings['music'] })
      "
    >
      <option value="auto">Авто · {{ state.game?.winterMusic ? 'Зима' : 'Классика' }}</option>
      <option value="winter">❄ Зимняя</option>
      <option value="classic">♫ Обычная</option>
      <option value="off">Без музыки</option>
    </select>
    <button
      class="btn snd-btn"
      :title="sound.muted ? 'Включить звук' : 'Выключить звук'"
      @click="change({ muted: !sound.muted })"
    >
      {{ sound.muted ? '🔇' : '🔊' }}
    </button>
    <input
      class="vol"
      type="range"
      min="0"
      max="100"
      step="5"
      :value="sound.volume"
      :disabled="sound.muted"
      @input="change({ volume: Number(($event.target as HTMLInputElement).value) })"
    />
  </div>
</template>

<style scoped>
.sound {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.music {
  max-width: 100%;
  font: 600 14px var(--font);
  padding: 9px;
  border-radius: 12px;
  border: 1px solid var(--border-str);
  color: var(--text);
  background: var(--bg-2);
  cursor: pointer;
}
.snd-btn {
  font-size: 18px;
  line-height: 1;
  padding: 8px 12px;
}
.vol {
  width: 90px;
  accent-color: var(--gold);
  cursor: pointer;
}
.vol:disabled {
  opacity: 0.4;
  cursor: default;
}
</style>
