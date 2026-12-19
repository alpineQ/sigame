<script setup lang="ts">
import { computed } from 'vue';
import { QrcodeSvg } from 'qrcode.vue';
import { joinUrl, state } from '../socket';
import ThemeIntro from './ThemeIntro.vue';
import GameBoard from './GameBoard.vue';
import ScoreBoard from './ScoreBoard.vue';
import QuestionView from './QuestionView.vue';
import FinalView from './FinalView.vue';
import MediaVideo from './MediaVideo.vue';
import { useSoundDirector } from '../soundDirector';

// Табло — единственная роль, которая выводит звук, музыку и медиа.
useSoundDirector();

const game = computed(() => state.game);
const connected = computed(() => game.value?.players.filter((p) => p.connected) ?? []);
const roundName = computed(() => game.value?.rounds[game.value.roundIndex]?.name ?? '');
</script>

<template>
  <div v-if="game && !game.started" class="screen invite">
    <template v-if="joinUrl">
      <QrcodeSvg
        class="join-qr"
        :value="joinUrl"
        :size="512"
        :margin="4"
        level="M"
        role="img"
        aria-label="QR-код для входа игрока"
      />
      <span class="url">{{ joinUrl }}</span>
    </template>
    <span v-else>Для подключения игроков нужна локальная сеть</span>
    <ul v-if="connected.length" class="roster" aria-label="Подключились">
      <li v-for="player in connected" :key="player.id" class="name">{{ player.name }}</li>
    </ul>
  </div>
  <div v-else-if="game?.intro" class="screen">
    <ThemeIntro :slide="game.intro" />
  </div>
  <div v-else-if="game" class="screen">
    <header class="bar panel">
      <div class="left">
        <span class="tag">Табло · {{ game.packName }}</span>
        <span class="round">{{ roundName }}</span>
      </div>
      <div v-if="joinUrl" class="right">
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

    <MediaVideo
      v-if="game.playback && !['ended', 'error'].includes(game.playback.status)"
      :key="game.playback.id"
      :media="game.playback"
    />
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
.invite {
  height: 100vh;
  height: 100dvh;
  min-height: 0;
  padding: 4vh 4vw;
  justify-content: center;
  align-items: center;
  gap: 2.5vh;
  text-align: center;
}
.join-qr {
  display: block;
  min-height: 0;
  width: 78vmin;
  height: 78vmin;
}
.invite .url {
  font-size: min(4.5vh, 5vw);
  overflow-wrap: anywhere;
  max-width: 100%;
}
.roster {
  list-style: none;
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 1.2vh;
  font-size: min(3.5vh, 5vw);
  font-weight: 700;
}
.name {
  padding: 0.6vh 0.8em;
  border: 1px solid var(--border);
  border-radius: 2em;
  background: var(--panel-strong);
  overflow-wrap: anywhere;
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
