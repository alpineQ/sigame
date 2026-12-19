<script setup lang="ts">
import type { PublicPlayer } from '@sigame/shared';

defineProps<{
  players: PublicPlayer[];
  controls: boolean;
  lobby?: boolean;
  activeId?: string | null;
  meId?: string | null;
}>();

const emit = defineEmits<{
  adjust: [playerId: string, delta: number];
  kick: [playerId: string];
}>();
</script>

<template>
  <div class="scores">
    <div v-if="!players.length" class="empty">Пока никто не подключился…</div>
    <div
      v-for="p in players"
      :key="p.id"
      class="card"
      :class="{ off: !p.connected, active: p.id === activeId, me: p.id === meId, locked: p.locked }"
    >
      <div class="top">
        <span class="name">{{ p.name }}</span>
        <span v-if="p.approx" class="badge approx" title="Может отвечать приблизительно">🎯</span>
        <span
          v-if="p.immunity"
          class="badge approx"
          title="Иммунитет: следующий неверный ответ без штрафа"
          >🛡</span
        >
        <span v-if="!p.connected" class="badge">offline</span>
        <span v-else-if="p.locked" class="badge lock">✗</span>
      </div>
      <div v-if="!lobby" class="score">{{ p.score }}</div>
      <div v-if="controls" class="ctrls">
        <template v-if="!lobby">
          <button class="mini" @click="emit('adjust', p.id, -100)">−100</button>
          <button class="mini" @click="emit('adjust', p.id, 100)">+100</button>
        </template>
        <button class="mini kickbtn" title="Удалить" @click="emit('kick', p.id)">✕</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.scores {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}
.empty {
  color: var(--text-dim);
  padding: 14px;
}
.card {
  position: relative;
  min-width: 140px;
  flex: 1;
  padding: 15px 18px;
  border-radius: 18px;
  background: var(--panel-strong);
  border: 1px solid var(--border);
  box-shadow:
    var(--ring),
    0 8px 24px rgba(0, 0, 0, 0.3);
  transition:
    border-color 0.25s,
    box-shadow 0.25s,
    transform 0.25s;
}
.card::before {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: 18px;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.06), transparent 40%);
  pointer-events: none;
}
.card.active {
  border-color: var(--gold);
  box-shadow:
    0 0 0 2px rgba(246, 201, 69, 0.6),
    0 16px 40px rgba(246, 201, 69, 0.35);
  transform: translateY(-4px) scale(1.02);
}
.card.me {
  outline: 2px dashed rgba(110, 168, 255, 0.6);
}
.card.off {
  opacity: 0.45;
}
.card.locked .score {
  color: var(--red);
}
.top {
  display: flex;
  align-items: center;
  gap: 8px;
}
.name {
  font-weight: 700;
  font-size: 16px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.badge {
  font-size: 10px;
  padding: 2px 6px;
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.1);
  color: var(--text-dim);
  text-transform: uppercase;
}
.badge.lock {
  background: rgba(240, 80, 107, 0.25);
  color: var(--red);
}
.score {
  font-size: 32px;
  font-weight: 800;
  color: var(--gold-2);
  margin-top: 2px;
  text-shadow: 0 2px 14px rgba(246, 201, 69, 0.35);
}
.badge.approx {
  background: rgba(95, 224, 208, 0.22);
}
.ctrls {
  display: flex;
  gap: 6px;
  margin-top: 10px;
}
.mini {
  flex: 1;
  padding: 6px 0;
  font-size: 12px;
  font-weight: 700;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.08);
  border: 1px solid var(--border);
  color: var(--text);
}
.mini:hover {
  background: rgba(255, 255, 255, 0.18);
}
.kickbtn {
  flex: 0 0 30px;
  color: var(--red);
}
</style>
