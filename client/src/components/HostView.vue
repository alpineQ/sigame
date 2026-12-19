<script setup lang="ts">
import { computed, ref } from 'vue';
import { hostAction, joinUrl, state } from '../socket';
import ThemeIntro from './ThemeIntro.vue';
import GameBoard from './GameBoard.vue';
import ScoreBoard from './ScoreBoard.vue';
import QuestionView from './QuestionView.vue';
import SoundControl from './SoundControl.vue';
import FinalView from './FinalView.vue';

// Звук и медиа выводит роль «Экран» (табло); пульт ведущего молчит.

const game = computed(() => state.game);
const playing = computed(() => game.value?.started && !game.value.intro);

function pick(th: number, q: number) {
  hostAction({ a: 'pick', r: game.value!.roundIndex, th, q });
}

function resetGame() {
  if (confirm('Начать новую игру? Все сыгранные вопросы и счёт обнулятся.')) {
    hostAction({ a: 'resetGame' });
  }
}

const shuttingDown = ref(false);
function shutdown() {
  if (!confirm('Выключить сервер? Игра закончится, все игроки отключатся.')) return;
  shuttingDown.value = true;
  hostAction({ a: 'shutdown' });
}
</script>

<template>
  <div v-if="game" class="host">
    <header class="bar panel">
      <div class="left">
        <span class="tag">Ведущий · {{ game.packName }}</span>
        <div v-if="playing" class="rounds">
          <button
            v-for="(r, i) in game.rounds"
            :key="i"
            class="round-tab"
            :class="{ active: i === game.roundIndex }"
            @click="hostAction({ a: 'gotoRound', index: i })"
          >
            {{ r.name }}
          </button>
        </div>
      </div>
      <div class="right">
        <SoundControl />
        <button v-if="game.started" class="btn reset-btn" @click="resetGame">🔄 Новая игра</button>
        <button class="btn stop-btn" :disabled="shuttingDown" @click="shutdown">
          {{ shuttingDown ? '⏻ Сервер выключен' : '⏻ Выключить сервер' }}
        </button>
        <div v-if="joinUrl" class="joinbox">
          <span class="tag">Игроки заходят на</span>
          <span class="url">{{ joinUrl }}</span>
        </div>
      </div>
    </header>

    <main class="content" :class="{ lobby: !playing }">
      <div v-if="!game.started" class="start">
        <button class="btn btn-gold start-btn" @click="hostAction({ a: 'startGame' })">
          Начать игру
        </button>
        <p>Сначала покажем темы всех раундов.</p>
      </div>
      <div v-else-if="game.intro" class="start">
        <button class="btn" @click="hostAction({ a: 'skipIntro' })">Пропустить показ тем</button>
        <ThemeIntro :slide="game.intro" />
      </div>
      <FinalView v-else-if="game.final" :final="game.final" :is-host="true" />
      <GameBoard v-else :board="game.board" :interactive="true" @pick="pick" />
    </main>

    <section class="scorewrap">
      <ScoreBoard
        :players="game.players"
        :controls="true"
        :lobby="!playing"
        :active-id="game.current?.buzzedBy?.id"
        @adjust="(id, d) => hostAction({ a: 'adjustScore', playerId: id, delta: d })"
        @kick="(id) => hostAction({ a: 'kick', playerId: id })"
      />
    </section>

    <QuestionView
      v-if="game.current"
      :current="game.current"
      :is-host="true"
      :show-media="false"
      :players="game.players"
      @open-buzzer="hostAction({ a: 'openBuzzer' })"
      @accept="(double) => hostAction({ a: 'accept', double })"
      @reject="hostAction({ a: 'reject' })"
      @reveal="hostAction({ a: 'reveal' })"
      @reset-buzzer="hostAction({ a: 'resetBuzzer' })"
      @close="hostAction({ a: 'close' })"
      @assign="(id) => hostAction({ a: 'assignQuestion', playerId: id })"
      @open-all-play="hostAction({ a: 'openAllPlay' })"
      @start-all-judging="hostAction({ a: 'startAllJudging' })"
      @judge-all-play="
        (id, correct, double) => hostAction({ a: 'judgeAllPlay', playerId: id, correct, double })
      "
      @flip-score="(id) => hostAction({ a: 'flipScore', playerId: id })"
      @grant-points="(id, amount) => hostAction({ a: 'grantPoints', playerId: id, amount })"
      @grant-gift="(id) => hostAction({ a: 'grantGift', playerId: id })"
      @swap-scores="(a, b) => hostAction({ a: 'swapScores', aId: a, bId: b })"
      @grant-immunity="(id) => hostAction({ a: 'grantImmunity', playerId: id })"
      @resolve-auction="(id, amount) => hostAction({ a: 'resolveAuction', playerId: id, amount })"
    />
  </div>

  <div v-else class="loading">Загрузка…</div>
</template>

<style scoped>
.host {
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
  gap: 8px;
}
.rounds {
  display: flex;
  gap: 8px;
}
.round-tab {
  padding: 8px 16px;
  border-radius: 10px;
  font-weight: 700;
  background: var(--panel-strong);
  border: 1px solid var(--border);
  color: var(--text-dim);
}
.round-tab.active {
  background: linear-gradient(180deg, var(--gold), var(--gold-deep));
  color: #201500;
  border: none;
}
.right {
  display: flex;
  align-items: center;
  gap: 16px;
}
.reset-btn {
  white-space: nowrap;
}
.stop-btn {
  white-space: nowrap;
  border-color: rgba(248, 113, 113, 0.5);
  color: #fca5a5;
}
.stop-btn:hover:not(:disabled) {
  background: rgba(248, 113, 113, 0.15);
  border-color: rgba(248, 113, 113, 0.8);
}
.stop-btn:disabled {
  opacity: 0.5;
  cursor: default;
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
.lobby {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.start {
  align-self: center;
  display: grid;
  justify-items: center;
  gap: 18px;
  padding: 18px 0;
  text-align: center;
  color: var(--text-dim);
}
.start-btn {
  padding: 18px 32px;
  font: 800 clamp(18px, 3vw, 32px) var(--font-display);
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

/* ---------- Мобильный: шапка переносится, ничего не уезжает ---------- */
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
  .rounds {
    flex-wrap: wrap;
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
