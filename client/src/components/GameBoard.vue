<script setup lang="ts">
import type { BoardTheme } from '@sigame/shared';

defineProps<{
  board: BoardTheme[];
  interactive: boolean;
}>();

const emit = defineEmits<{ pick: [th: number, q: number] }>();
</script>

<template>
  <div class="board">
    <div v-for="(theme, th) in board" :key="th" class="row">
      <div class="theme">{{ theme.name }}</div>
      <div class="cells">
        <button
          v-for="(cell, q) in theme.cells"
          :key="q"
          class="cell"
          :class="{ taken: cell.taken, clickable: interactive && !cell.taken }"
          :disabled="!interactive || cell.taken"
          @click="emit('pick', th, q)"
        >
          <span v-if="!cell.taken">{{ cell.price }}</span>
          <span v-else class="dot">•</span>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.board {
  display: grid;
  gap: 12px;
}
.row {
  display: grid;
  grid-template-columns: minmax(130px, 220px) 1fr;
  gap: 12px;
  align-items: stretch;
  animation: rowin 0.5s cubic-bezier(0.2, 0.8, 0.2, 1) both;
}
.row:nth-child(2) {
  animation-delay: 0.06s;
}
.row:nth-child(3) {
  animation-delay: 0.12s;
}
.row:nth-child(4) {
  animation-delay: 0.18s;
}
.row:nth-child(5) {
  animation-delay: 0.24s;
}
@keyframes rowin {
  from {
    opacity: 0;
    transform: translateY(14px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
.theme {
  display: flex;
  align-items: center;
  padding: 0 20px;
  font-weight: 800;
  font-size: clamp(13px, 1.5vw, 19px);
  border-radius: 16px;
  background: linear-gradient(135deg, rgba(110, 168, 255, 0.28), rgba(167, 139, 255, 0.1));
  border: 1px solid var(--border-str);
  box-shadow: var(--ring);
  text-transform: uppercase;
  letter-spacing: 0.6px;
  line-height: 1.15;
}
.cells {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: 1fr;
  gap: 12px;
}
.cell {
  position: relative;
  overflow: hidden;
  min-height: clamp(58px, 8.5vh, 96px);
  border-radius: 16px;
  font-family: var(--font-display);
  font-size: clamp(20px, 3vw, 40px);
  font-weight: 800;
  color: var(--gold-2);
  background:
    radial-gradient(120% 140% at 50% -30%, rgba(110, 168, 255, 0.35), transparent 60%),
    linear-gradient(180deg, #1a2c5e, #0c1636);
  border: 1px solid var(--border-str);
  box-shadow:
    var(--ring),
    0 8px 22px rgba(0, 0, 0, 0.35);
  text-shadow:
    0 2px 10px rgba(0, 0, 0, 0.55),
    0 0 18px rgba(246, 201, 69, 0.25);
  transition:
    transform 0.16s cubic-bezier(0.2, 0.8, 0.2, 1),
    box-shadow 0.2s,
    border-color 0.2s;
}
/* золотой блик, пробегающий при наведении */
.cell::after {
  content: '';
  position: absolute;
  inset: 0;
  background: linear-gradient(
    115deg,
    transparent 30%,
    rgba(255, 255, 255, 0.35) 50%,
    transparent 70%
  );
  transform: translateX(-120%);
  transition: transform 0.6s ease;
}
.cell.clickable:hover {
  transform: translateY(-5px) scale(1.04);
  border-color: var(--gold);
  color: #fff;
  box-shadow:
    0 20px 44px rgba(246, 201, 69, 0.4),
    0 0 0 1px rgba(246, 201, 69, 0.5);
}
.cell.clickable:hover::after {
  transform: translateX(120%);
}
.cell.clickable:active {
  transform: translateY(-1px) scale(1.01);
}
.cell.taken {
  color: var(--text-dim);
  background: rgba(255, 255, 255, 0.02);
  border-color: var(--border);
  box-shadow: none;
  opacity: 0.35;
  text-shadow: none;
}
.dot {
  color: var(--text-dim);
  font-size: 22px;
}

/* ---------- Мобильный: тема сверху, ячейки — рядом под ней ---------- */
@media (max-width: 560px) {
  .board {
    gap: 10px;
  }
  .row {
    grid-template-columns: 1fr;
    gap: 8px;
  }
  .theme {
    padding: 8px 14px;
    min-height: 0;
    font-size: 13px;
    border-radius: 12px;
  }
  .cells {
    gap: 8px;
  }
  .cell {
    min-height: clamp(46px, 13vw, 74px);
    font-size: clamp(15px, 5vw, 26px);
    border-radius: 12px;
  }
}
</style>
