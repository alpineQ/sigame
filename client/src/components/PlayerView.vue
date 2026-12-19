<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { buzz, roundAnswer, state } from '../socket';
import GameBoard from './GameBoard.vue';
import ThemeIntro from './ThemeIntro.vue';
import FinalView from './FinalView.vue';
import CountdownTimer from './CountdownTimer.vue';
import InteractiveQuestion from './InteractiveQuestion.vue';
import QuestionGallery from './QuestionGallery.vue';

const game = computed(() => state.game);
const me = computed(() => game.value?.players.find((p) => p.id === state.me?.id) ?? null);
const current = computed(() => game.value?.current ?? null);

const iAmAnswering = computed(() => current.value?.buzzedBy?.id === state.me?.id);
const canBuzz = computed(
  () => !!current.value && current.value.buzzOpen && !current.value.buzzedBy && !me.value?.locked,
);

const MOD_LABEL: Record<string, string> = {
  catInBag: '🎒 Кот в мешке',
  allPlay: '👥 Отвечают все',
  stake: '🔨 Аукцион',
  noRisk: '🛡 Без риска',
  approxAnswers: '🎯 Приблизительные ответы',
  plusMinus: '➕➖ Плюс на минус',
  askPoints: '🎁 Попроси очки',
  gift: '🎒 Подарок',
  swapScore: '🔄 Обмен счётом',
  immunity: '🛡 Иммунитет',
};
const MOD_HINT: Record<string, string> = {
  plusMinus: 'Счёт выбранного игрока меняется на противоположный.',
  askPoints: 'Назовите ведущему, сколько очков хотите. Он решит — дать или нет.',
  gift: 'Номинал клетки просто уходит выбранному игроку. Вопроса не будет.',
  swapScore: 'Двое игроков меняются счётом местами.',
  immunity: 'Игрок получает щит: ближайший неверный ответ не оштрафуют.',
  approxAnswers: 'Ответите верно — до конца раунда сможете отвечать приблизительно.',
  stake:
    'Торгуйтесь вслух! Ведущий отдаст вопрос тому, кто поставит больше. Верно — +ставка, неверно — −ставка.',
};
// Клеточные бонусы: вопроса не будет, только эффект.
const pureEffect = computed(() =>
  ['plusMinus', 'askPoints', 'gift', 'swapScore', 'immunity'].includes(
    current.value?.modifier ?? '',
  ),
);

// «Отвечают все» — ввод ответа игроком
const apAnswer = ref('');
const apSent = computed(() => {
  const meView = current.value?.answerers?.find((a) => a.id === state.me?.id);
  return !!meView?.answerSubmitted;
});
function submitAllAnswer() {
  if (apAnswer.value.trim()) roundAnswer(apAnswer.value.trim());
}
// сбрасываем поле при смене вопроса
watch(
  () => (current.value ? `${current.value.r}-${current.value.th}-${current.value.q}` : null),
  () => {
    apAnswer.value = '';
  },
);

function media(f?: string) {
  return f ? `/media/${encodeURIComponent(f)}` : '';
}
</script>

<template>
  <div v-if="game" class="player">
    <header class="bar panel">
      <div>
        <div class="tag">Игрок</div>
        <div class="pname">{{ state.me?.name }}</div>
      </div>
      <div v-if="game.started && !game.intro" class="pscore">
        <div class="tag">Счёт</div>
        <div class="val">{{ me?.score ?? 0 }}</div>
      </div>
    </header>

    <main v-if="!game.started" class="lobby panel">
      Вы подключились! Ждём, пока ведущий начнёт игру.
    </main>
    <ThemeIntro v-else-if="game.intro" :slide="game.intro" />

    <!-- Финал -->
    <main v-else-if="game.final" class="finalwrap">
      <FinalView :final="game.final" :is-host="false" />
    </main>

    <!-- Идёт вопрос -->
    <main v-else-if="current" class="stage">
      <div class="qmeta">
        <div class="qmeta-left">
          <span class="qtheme">{{ current.theme }}</span>
          <span v-if="current.modifier" class="qmod">{{ MOD_LABEL[current.modifier] }}</span>
        </div>
        <CountdownTimer v-if="current.timer" :timer="current.timer" />
        <span class="qprice">{{ current.price }}</span>
      </div>

      <InteractiveQuestion
        v-if="current.submissionId"
        :key="current.submissionId"
        :current="current"
        :player-id="me?.id"
      />
      <template v-else>
        <div class="qcontent panel">
          <QuestionGallery
            v-if="current.images && current.images.length > 1"
            :images="current.images"
          />
          <img v-else-if="current.image" :src="media(current.image)" class="qmedia" alt="" />
          <p v-if="current.text" class="qtext">{{ current.text }}</p>
          <p v-if="!current.text && !current.image" class="qtext dim">Смотрите на экран ведущего</p>
        </div>

        <div
          v-if="current.phase === 'answer' && (current.answer || current.answerImage)"
          class="answer"
        >
          <img
            v-for="(id, i) in current.answerImages"
            :key="i"
            :src="media(id)"
            class="amedia"
            alt=""
          />
          <div v-if="current.answer">
            Ответ: <b>{{ current.answer }}</b>
          </div>
        </div>

        <!-- «Отвечают все»: ввод ответа -->
        <div v-if="current.modifier === 'allPlay'" class="allplay-box">
          <template v-if="current.phase === 'allAnswering'">
            <input
              v-model="apAnswer"
              class="ap-input"
              placeholder="Ваш ответ…"
              :disabled="apSent"
              @keyup.enter="submitAllAnswer"
            />
            <button class="btn btn-gold" :disabled="apSent" @click="submitAllAnswer">
              {{ apSent ? 'Ответ отправлен ✓' : 'Ответить' }}
            </button>
          </template>
          <p v-else-if="current.phase === 'shown'" class="wtext">Приготовьтесь — отвечают все!</p>
          <p v-else-if="current.phase !== 'answer'" class="wtext">Ждём ведущего…</p>
        </div>

        <!-- Эффект-модификаторы: игрок ничего не жмёт -->
        <div v-else-if="pureEffect" class="effect-box">
          <div class="effect-title">{{ MOD_LABEL[current.modifier!] }}</div>
          <p class="effect-hint">{{ MOD_HINT[current.modifier!] }}</p>
        </div>

        <!-- Аукцион: идёт торг, ведущий разыгрывает -->
        <div
          v-else-if="current.modifier === 'stake' && current.phase === 'shown'"
          class="effect-box"
        >
          <div class="effect-title">🔨 Аукцион</div>
          <p class="effect-hint">{{ MOD_HINT.stake }}</p>
        </div>

        <!-- Кнопка (обычный вопрос / кот в мешке / без риска / победитель аукциона) -->
        <div v-else class="buzzwrap">
          <button
            class="buzz"
            :class="{ ready: canBuzz, mine: iAmAnswering }"
            :disabled="!canBuzz"
            @click="buzz"
          >
            <template v-if="iAmAnswering">ВЫ ОТВЕЧАЕТЕ!</template>
            <template v-else-if="current.buzzedBy">{{ current.buzzedBy.name }}</template>
            <template v-else-if="me?.locked">УЖЕ ОТВЕТИЛИ</template>
            <template v-else-if="canBuzz">ЖМИ!</template>
            <template v-else-if="current.modifier === 'plusMinus'">➕➖ Плюс на минус</template>
            <template v-else>ЖДИТЕ…</template>
          </button>
        </div>
      </template>
    </main>

    <!-- Ожидание: показываем табло -->
    <main v-else class="waiting">
      <div class="wtext">Ждём, пока ведущий выберет вопрос…</div>
      <GameBoard :board="game.board" :interactive="false" />
    </main>
  </div>

  <div v-else class="loading">Подключение…</div>
</template>

<style scoped>
.lobby {
  margin: auto;
  padding: 28px;
  text-align: center;
  font-size: 20px;
  line-height: 1.5;
}
.player {
  min-height: 100vh;
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: max(16px, env(safe-area-inset-top)) max(16px, env(safe-area-inset-right))
    calc(16px + env(safe-area-inset-bottom)) max(16px, env(safe-area-inset-left));
}
.bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 12px 18px;
}
.pname {
  font-size: 22px;
  font-weight: 800;
}
.pscore {
  text-align: right;
}
.pscore .val {
  font-size: 28px;
  font-weight: 800;
  color: var(--gold);
}
.stage {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.finalwrap {
  flex: 1;
}
.qmeta {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.qmeta-left {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.qtheme {
  color: var(--blue);
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.5px;
}
.qmod {
  font-size: 13px;
  font-weight: 700;
  color: #201500;
  background: linear-gradient(180deg, var(--gold), var(--gold-deep));
  padding: 2px 10px;
  border-radius: 999px;
  align-self: flex-start;
}
.allplay-box {
  display: flex;
  flex-direction: column;
  gap: 12px;
  align-items: center;
  padding: 16px 0;
}
.ap-input {
  padding: 14px 16px;
  border-radius: 12px;
  background: rgba(0, 0, 0, 0.25);
  border: 1px solid var(--border);
  color: var(--text);
  font-size: 18px;
  width: 100%;
  max-width: 340px;
  outline: none;
}
.ap-input:focus {
  border-color: var(--gold);
}
.wtext {
  color: var(--text-dim);
  text-align: center;
}
.effect-box {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  gap: 14px;
  padding: 24px;
  text-align: center;
}
.effect-title {
  font-size: clamp(26px, 8vw, 40px);
  font-weight: 900;
  color: var(--gold);
}
.effect-hint {
  font-size: 17px;
  color: var(--text-dim);
  max-width: 320px;
  line-height: 1.4;
}
.qprice {
  color: var(--gold);
  font-size: 26px;
  font-weight: 800;
}
.qcontent {
  padding: 20px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
}
.qmedia {
  max-width: 100%;
  max-height: 34vh;
  border-radius: 12px;
}
.qtext {
  font-size: clamp(18px, 5vw, 24px);
  font-weight: 600;
  text-align: center;
  line-height: 1.35;
}
.qtext.dim {
  color: var(--text-dim);
}
.answer {
  text-align: center;
  padding: 12px;
  border-radius: 12px;
  background: rgba(52, 211, 153, 0.14);
  color: var(--green);
  font-size: 20px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}
.amedia {
  max-width: 100%;
  max-height: 34vh;
  border-radius: 12px;
}
.buzzwrap {
  flex: 1;
  display: grid;
  place-items: center;
  padding: 10px 0 20px;
}
.buzz {
  position: relative;
  width: min(80vw, 350px);
  aspect-ratio: 1;
  border-radius: 50%;
  font-family: var(--font-display);
  font-size: clamp(28px, 8vw, 44px);
  font-weight: 900;
  letter-spacing: 1px;
  color: #fff;
  background:
    radial-gradient(circle at 50% 30%, rgba(255, 255, 255, 0.25), transparent 45%),
    radial-gradient(circle at 50% 40%, #5a6480, #262f4c);
  border: 7px solid rgba(255, 255, 255, 0.14);
  box-shadow:
    0 20px 50px rgba(0, 0, 0, 0.55),
    inset 0 -14px 34px rgba(0, 0, 0, 0.45),
    inset 0 8px 20px rgba(255, 255, 255, 0.12);
  transition:
    transform 0.1s ease,
    box-shadow 0.2s ease,
    filter 0.2s;
  text-shadow: 0 3px 12px rgba(0, 0, 0, 0.5);
}
.buzz.ready {
  background:
    radial-gradient(circle at 50% 28%, rgba(255, 255, 255, 0.4), transparent 45%),
    radial-gradient(circle at 50% 42%, #ff6d86, #cc1739);
  border-color: rgba(255, 255, 255, 0.4);
  box-shadow:
    0 0 0 0 rgba(255, 93, 120, 0.6),
    0 22px 60px rgba(207, 30, 63, 0.65),
    inset 0 -14px 34px rgba(0, 0, 0, 0.35),
    inset 0 8px 22px rgba(255, 255, 255, 0.25);
  animation: pulse 1.15s infinite;
}
.buzz.ready:active {
  transform: scale(0.92);
}
.buzz.mine {
  background:
    radial-gradient(circle at 50% 28%, rgba(255, 255, 255, 0.4), transparent 45%),
    radial-gradient(circle at 50% 42%, #5df0b6, #109d6c);
  border-color: rgba(255, 255, 255, 0.45);
  animation: none;
  box-shadow:
    0 22px 60px rgba(16, 157, 108, 0.6),
    inset 0 -14px 34px rgba(0, 0, 0, 0.3),
    inset 0 8px 22px rgba(255, 255, 255, 0.3);
}
@keyframes pulse {
  0% {
    box-shadow:
      0 0 0 0 rgba(255, 93, 120, 0.55),
      0 22px 60px rgba(207, 30, 63, 0.65),
      inset 0 -14px 34px rgba(0, 0, 0, 0.35);
  }
  70% {
    box-shadow:
      0 0 0 30px rgba(255, 93, 120, 0),
      0 22px 60px rgba(207, 30, 63, 0.65),
      inset 0 -14px 34px rgba(0, 0, 0, 0.35);
  }
  100% {
    box-shadow:
      0 0 0 0 rgba(255, 93, 120, 0),
      0 22px 60px rgba(207, 30, 63, 0.65),
      inset 0 -14px 34px rgba(0, 0, 0, 0.35);
  }
}
.waiting {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.wtext {
  text-align: center;
  color: var(--text-dim);
  font-size: 16px;
}
.loading {
  display: grid;
  place-items: center;
  min-height: 100vh;
  min-height: 100dvh;
  color: var(--text-dim);
}
</style>
