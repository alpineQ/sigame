<script setup lang="ts">
import { computed } from 'vue';
import { state } from '../socket';
import { audio } from '../sound';
import GameBoard from './GameBoard.vue';
import ScoreBoard from './ScoreBoard.vue';
import QuestionView from './QuestionView.vue';
import FinalView from './FinalView.vue';
import SoundControl from './SoundControl.vue';
import { useSoundDirector } from '../soundDirector';

// Табло — единственная роль, которая выводит звук, музыку и медиа.
useSoundDirector();

const game = computed(() => state.game);
const joinUrl = computed(() => `${location.protocol}//${location.host}`);
const roundName = computed(() => game.value?.rounds[game.value.roundIndex]?.name ?? '');
</script>

<template>
  <div v-if="game" class="screen">
    <!-- Разблокировка автозапуска: браузер стартует звук только после жеста -->
    <div v-if="!audio.unlocked" class="unlock" role="button">
      <div class="unlock-card panel">
        <span class="unlock-emoji">🔊</span>
        <span class="unlock-title">Нажмите, чтобы включить звук</span>
        <span class="unlock-sub">Музыка и видео заиграют на этом экране</span>
      </div>
    </div>

    <header class="bar panel">
      <div class="left">
        <span class="tag">Табло · {{ game.packName }}</span>
        <span class="round">{{ roundName }}</span>
      </div>
      <div class="right">
        <SoundControl />
        <div class="joinbox">
          <span class="tag">Игроки заходят на</span>
          <span class="url">{{ joinUrl }}</span>
        </div>
      </div>
    </header>

    <main class="content">
      <FinalView v-if="game.final" :final="game.final" :is-host="false" :screen="true" />
      <GameBoard v-else :board="game.board" :interactive="false" />
    </main>

    <section class="scorewrap">
      <ScoreBoard
        :players="game.players"
        :controls="false"
        :active-id="game.current?.buzzedBy?.id"
      />
    </section>

    <QuestionView
      v-if="game.current"
      :current="game.current"
      :is-host="false"
      :show-media="true"
      :show-modifier="false"
      :fullscreen="true"
      :players="game.players"
    />
  </div>

  <div v-else class="loading">Загрузка табло…</div>
</template>

<style scoped>
.screen {
  min-height: 100vh;
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: max(16px, env(safe-area-inset-top)) clamp(16px, 3vw, 34px)
    calc(20px + env(safe-area-inset-bottom));
}
.bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  padding: 14px 20px;
  flex-wrap: wrap;
}
.left {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.round {
  font-family: var(--font-display);
  font-size: 22px;
  font-weight: 800;
  color: var(--gold);
}
.right {
  display: flex;
  align-items: center;
  gap: 16px;
}
.joinbox {
  text-align: right;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.url {
  font-size: 20px;
  font-weight: 800;
  color: var(--gold);
}
.content {
  flex: 1;
}
.scorewrap {
  padding-top: 4px;
}
.loading {
  display: grid;
  place-items: center;
  min-height: 100vh;
  min-height: 100dvh;
  color: var(--text-dim);
}

/* ---------- Оверлей разблокировки звука ---------- */
.unlock {
  position: fixed;
  inset: 0;
  z-index: 200;
  display: grid;
  place-items: center;
  padding: 24px;
  background: rgba(4, 8, 20, 0.82);
  backdrop-filter: blur(6px);
  cursor: pointer;
}
.unlock-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 40px 48px;
  text-align: center;
  box-shadow: var(--shadow);
  animation: pop 0.4s cubic-bezier(0.2, 0.8, 0.2, 1) both;
}
@keyframes pop {
  from {
    opacity: 0;
    transform: scale(0.94);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}
.unlock-emoji {
  font-size: 52px;
}
.unlock-title {
  font-family: var(--font-display);
  font-size: 24px;
  font-weight: 800;
}
.unlock-sub {
  font-size: 15px;
  color: var(--text-dim);
}

/* ---------- Мобильный ---------- */
@media (max-width: 640px) {
  .bar {
    padding: 12px 14px;
    gap: 12px;
  }
  .left,
  .right {
    width: 100%;
  }
  .right {
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 10px;
  }
  .joinbox {
    text-align: left;
  }
  .url {
    font-size: 16px;
    word-break: break-all;
  }
}
</style>
