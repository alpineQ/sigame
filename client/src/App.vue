<script setup lang="ts">
import { computed } from 'vue';
import { state } from './socket';
import JoinView from './components/JoinView.vue';
import HostView from './components/HostView.vue';
import PlayerView from './components/PlayerView.vue';
import ScreenView from './components/ScreenView.vue';

const role = computed(() => state.me?.role ?? null);
</script>

<template>
  <JoinView v-if="!role" />
  <HostView v-else-if="role === 'host'" />
  <ScreenView v-else-if="role === 'screen'" />
  <PlayerView v-else />

  <div v-if="!state.connected && state.me" class="reconnect">Переподключение…</div>
</template>

<style scoped>
.reconnect {
  position: fixed;
  bottom: 16px;
  left: 50%;
  transform: translateX(-50%);
  padding: 8px 18px;
  border-radius: 999px;
  background: rgba(240, 80, 107, 0.9);
  color: #fff;
  font-weight: 600;
  font-size: 14px;
  z-index: 100;
}
</style>
