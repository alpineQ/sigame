<script setup lang="ts">
import { audio, setVolume, toggleMuted } from '../sound';
</script>

<template>
  <div class="sound">
    <button
      class="btn snd-btn"
      :title="audio.muted ? 'Включить звук' : 'Выключить звук'"
      @click="toggleMuted"
    >
      {{ audio.muted ? '🔇' : '🔊' }}
    </button>
    <input
      class="vol"
      type="range"
      min="0"
      max="1"
      step="0.05"
      :value="audio.volume"
      :disabled="audio.muted"
      @input="setVolume(Number(($event.target as HTMLInputElement).value))"
    />
  </div>
</template>

<style scoped>
.sound {
  display: flex;
  align-items: center;
  gap: 8px;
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
