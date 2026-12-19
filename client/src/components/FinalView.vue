<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { FinalState } from '@sigame/shared';
import { finalAnswer, hostAction, state, wager } from '../socket';
import PlaybackControl from './PlaybackControl.vue';

const props = withDefaults(
  defineProps<{ final: FinalState; isHost: boolean; screen?: boolean }>(),
  { screen: false },
);

// Игрок = не ведущий и не табло (только у игрока есть поля ставки/ответа).
const isPlayer = computed(() => !props.isHost && !props.screen);
const meId = computed(() => state.me?.id ?? null);
const media = (f?: string) => (f ? `/media/${encodeURIComponent(f)}` : '');

// --- ставка игрока ---
const wagerInput = ref(0);
watch(
  () => props.final.myMaxWager,
  (max) => {
    if (max != null && wagerInput.value > max) wagerInput.value = max;
  },
  { immediate: true },
);
function submitWager() {
  wager(Math.max(0, Math.min(wagerInput.value || 0, props.final.myMaxWager ?? 0)));
}

// --- ответ игрока ---
const answerInput = ref('');
function submitAnswer() {
  if (answerInput.value.trim()) finalAnswer(answerInput.value.trim());
}

const sortedResults = computed(() => [...props.final.players].sort((a, b) => b.score - a.score));
const winnerScore = computed(() => sortedResults.value[0]?.score ?? 0);
</script>

<template>
  <div class="final">
    <div class="cap">
      <span class="tag">Финальный раунд</span>
      <h2 class="title-glow">ФИНАЛ</h2>
    </div>

    <!-- 1. Выбор темы -->
    <section v-if="final.phase === 'themeSelect'" class="stage panel">
      <p class="hint">Убирайте темы, пока не останется одна.</p>
      <div class="themes">
        <button
          v-for="(t, i) in final.themes"
          :key="i"
          class="theme-card"
          :class="{ gone: t.eliminated }"
          :disabled="!isHost || t.eliminated"
          @click="hostAction({ a: 'eliminateTheme', th: i })"
        >
          <span class="tname">{{ t.name }}</span>
          <span v-if="t.eliminated" class="cross">убрана</span>
          <span v-else-if="isHost" class="rm">убрать ✕</span>
        </button>
      </div>
    </section>

    <!-- 2. Ставки -->
    <section v-else-if="final.phase === 'wager'" class="stage panel">
      <p class="active-theme">
        Тема финала: <b>{{ final.activeTheme }}</b>
      </p>

      <!-- игрок -->
      <div v-if="isPlayer" class="wager-box">
        <p class="hint">Сделайте ставку (0…{{ final.myMaxWager }} баллов):</p>
        <input
          v-model.number="wagerInput"
          type="number"
          min="0"
          :max="final.myMaxWager ?? 0"
          class="num"
        />
        <button class="btn btn-gold" @click="submitWager">
          {{ final.myWager != null ? 'Изменить ставку' : 'Поставить' }}
        </button>
        <p v-if="final.myWager != null" class="ok">Ваша ставка: {{ final.myWager }}</p>
      </div>

      <!-- ведущий / табло -->
      <div v-else class="host-wait">
        <div class="wait-list">
          <div v-for="p in final.players" :key="p.id" class="wait-row">
            <span>{{ p.name }}</span>
            <span :class="p.wagerSubmitted ? 'done-b' : 'pending-b'">
              {{ p.wagerSubmitted ? 'поставил ✓' : 'думает…' }}
            </span>
          </div>
        </div>
        <button
          v-if="isHost"
          class="btn btn-gold"
          @click="hostAction({ a: 'revealFinalQuestion' })"
        >
          Показать вопрос →
        </button>
      </div>
    </section>

    <!-- 3. Вопрос / ответ -->
    <section v-else-if="final.phase === 'question'" class="stage panel">
      <p class="active-theme">{{ final.activeTheme }}</p>
      <img v-if="final.image && !isHost" :src="media(final.image)" class="qmedia" alt="" />
      <PlaybackControl v-if="isHost" />
      <div v-if="(isHost && final.image) || (!screen && final.video)" class="onscreen">
        🖥️ Медиа — на экране
      </div>
      <p class="qtext">{{ final.text }}</p>

      <div v-if="isPlayer" class="answer-box">
        <input
          v-model="answerInput"
          class="txt"
          placeholder="Ваш ответ…"
          @keyup.enter="submitAnswer"
        />
        <button class="btn btn-gold" @click="submitAnswer">Ответить</button>
      </div>

      <div v-else class="host-wait">
        <div class="wait-list">
          <div v-for="p in final.players" :key="p.id" class="wait-row">
            <span>{{ p.name }}</span>
            <span :class="p.answerSubmitted ? 'done-b' : 'pending-b'">
              {{ p.answerSubmitted ? 'ответил ✓' : 'пишет…' }}
            </span>
          </div>
        </div>
        <button v-if="isHost" class="btn btn-gold" @click="hostAction({ a: 'toJudging' })">
          К судейству →
        </button>
      </div>
    </section>

    <!-- 4. Судейство (ведущий) -->
    <section v-else-if="final.phase === 'judging'" class="stage panel">
      <p class="active-theme">{{ final.activeTheme }}</p>
      <p v-if="final.answer" class="answer-reveal">
        Правильный ответ: <b>{{ final.answer }}</b>
      </p>
      <div class="judge-list">
        <div v-for="p in final.players" :key="p.id" class="judge-row">
          <div class="jinfo">
            <span class="jname">{{ p.name }}</span>
            <span class="jans">«{{ p.answer || '—' }}»</span>
            <span class="jwag">ставка {{ p.wager }}</span>
          </div>
          <div v-if="isHost" class="jbtns">
            <button
              class="btn btn-green sm"
              :class="{ picked: p.result === 'right' }"
              @click="hostAction({ a: 'judgeFinal', playerId: p.id, correct: true })"
            >
              ✓ +{{ p.wager }}
            </button>
            <button
              class="btn btn-red sm"
              :class="{ picked: p.result === 'wrong' }"
              @click="hostAction({ a: 'judgeFinal', playerId: p.id, correct: false })"
            >
              ✗ −{{ p.wager }}
            </button>
          </div>
          <span v-else class="jwaitres">{{
            p.result ? (p.result === 'right' ? '✓' : '✗') : '…'
          }}</span>
        </div>
      </div>
      <button v-if="isHost" class="btn btn-gold" @click="hostAction({ a: 'revealFinalAnswer' })">
        Итоги →
      </button>
    </section>

    <!-- 5. Итоги -->
    <section v-else class="stage panel">
      <PlaybackControl v-if="isHost" />
      <img
        v-for="(id, i) in final.answerImages"
        :key="i"
        class="qmedia"
        :src="media(id)"
        alt="Ответ"
      />
      <p class="answer-reveal">
        Ответ: <b>{{ final.answer }}</b>
      </p>
      <div class="results">
        <div
          v-for="(p, i) in sortedResults"
          :key="p.id"
          class="res-row"
          :class="{ winner: p.score === winnerScore && i === 0, mine: p.id === meId }"
        >
          <span class="rplace">{{ i + 1 }}</span>
          <span class="rname">{{ p.name }} <template v-if="i === 0">👑</template></span>
          <span class="rans">«{{ p.answer || '—' }}»</span>
          <span class="rres" :class="p.result === 'right' ? 'g' : 'r'">
            {{ p.result === 'right' ? `+${p.wager}` : `−${p.wager}` }}
          </span>
          <span class="rscore">{{ p.score }}</span>
        </div>
      </div>
      <button v-if="isHost" class="btn" @click="hostAction({ a: 'resetFinal' })">
        Сыграть финал заново
      </button>
    </section>
  </div>
</template>

<style scoped>
.final {
  display: flex;
  flex-direction: column;
  gap: 18px;
  align-items: center;
}
.cap {
  text-align: center;
}
.cap h2 {
  font-size: clamp(34px, 7vw, 52px);
}
.stage {
  width: min(760px, 100%);
  padding: 26px 28px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  align-items: stretch;
}
.hint {
  color: var(--text-dim);
  text-align: center;
}
.active-theme {
  text-align: center;
  font-size: 20px;
}
.themes {
  display: grid;
  gap: 12px;
}
.theme-card {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 20px 22px;
  border-radius: 14px;
  font-size: 20px;
  font-weight: 700;
  background: linear-gradient(135deg, rgba(110, 168, 255, 0.2), rgba(110, 168, 255, 0.05));
  border: 1px solid var(--border);
  color: var(--text);
  transition:
    border-color 0.15s,
    transform 0.12s,
    opacity 0.25s;
}
.theme-card:hover:not(:disabled) {
  border-color: var(--red);
  transform: translateY(-2px);
}
.theme-card.gone {
  opacity: 0.3;
  text-decoration: line-through;
}
.rm {
  font-size: 13px;
  color: var(--red);
}
.cross {
  font-size: 13px;
  color: var(--text-dim);
}
.wager-box,
.answer-box {
  display: flex;
  flex-direction: column;
  gap: 12px;
  align-items: center;
}
.num,
.txt {
  padding: 14px 16px;
  border-radius: 12px;
  background: rgba(0, 0, 0, 0.25);
  border: 1px solid var(--border);
  color: var(--text);
  font-size: 22px;
  text-align: center;
  width: 100%;
  max-width: 320px;
  outline: none;
}
.num:focus,
.txt:focus {
  border-color: var(--gold);
}
.ok {
  color: var(--green);
  font-weight: 700;
}
.host-wait {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.wait-list {
  display: grid;
  gap: 8px;
}
.wait-row {
  display: flex;
  justify-content: space-between;
  padding: 10px 14px;
  border-radius: 10px;
  background: var(--panel-strong);
}
.done-b {
  color: var(--green);
  font-weight: 700;
}
.pending-b {
  color: var(--text-dim);
}
.qmedia {
  max-width: 100%;
  max-height: 40vh;
  border-radius: 12px;
  align-self: center;
}
.onscreen {
  align-self: center;
  padding: 10px 18px;
  border-radius: 12px;
  background: rgba(110, 168, 255, 0.12);
  border: 1px dashed rgba(110, 168, 255, 0.5);
  color: var(--blue);
  font-weight: 700;
  font-size: 15px;
}
.qtext {
  font-size: clamp(20px, 3vw, 28px);
  font-weight: 600;
  text-align: center;
}
.answer-reveal {
  text-align: center;
  font-size: 20px;
  color: var(--green);
}
.judge-list {
  display: grid;
  gap: 10px;
}
.judge-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 12px 16px;
  border-radius: 12px;
  background: var(--panel-strong);
  flex-wrap: wrap;
}
.jinfo {
  display: flex;
  gap: 10px;
  align-items: baseline;
  flex-wrap: wrap;
}
.jname {
  font-weight: 700;
  font-size: 17px;
}
.jans {
  color: var(--gold);
}
.jwag {
  color: var(--text-dim);
  font-size: 14px;
}
.jbtns {
  display: flex;
  gap: 8px;
}
.sm {
  padding: 8px 14px;
  font-size: 14px;
}
.picked {
  outline: 3px solid #fff;
}
.jwaitres {
  font-size: 20px;
}
.results {
  display: grid;
  gap: 8px;
}
.res-row {
  display: grid;
  grid-template-columns: 28px 1.4fr 1.6fr auto auto;
  gap: 12px;
  align-items: center;
  padding: 12px 16px;
  border-radius: 12px;
  background: var(--panel-strong);
}
.res-row.winner {
  border: 1px solid var(--gold);
  box-shadow: 0 0 0 1px rgba(245, 197, 66, 0.4);
}
.res-row.mine {
  outline: 2px dashed rgba(110, 168, 255, 0.5);
}
.rplace {
  color: var(--text-dim);
  font-weight: 800;
}
.rname {
  font-weight: 700;
}
.rans {
  color: var(--gold);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.rres.g {
  color: var(--green);
}
.rres.r {
  color: var(--red);
}
.rscore {
  font-size: 22px;
  font-weight: 800;
  color: var(--gold);
}
</style>
