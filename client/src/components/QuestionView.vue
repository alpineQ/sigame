<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { CurrentQuestion, PublicPlayer } from '@sigame/shared';
import CountdownTimer from './CountdownTimer.vue';
import InteractiveQuestion from './InteractiveQuestion.vue';
import QuestionGallery from './QuestionGallery.vue';

const props = withDefaults(
  defineProps<{
    current: CurrentQuestion;
    isHost: boolean;
    players: PublicPlayer[];
    /** Проигрывать/показывать медиа (картинки, видео, аудио). Ведущему — false. */
    showMedia?: boolean;
    /** Показывать бейдж модификатора. На табло — false (сюрприз). */
    showModifier?: boolean;
    /** Раскрывать попап на весь экран (роль «Экран»/табло). */
    fullscreen?: boolean;
  }>(),
  { showMedia: true, showModifier: true, fullscreen: false },
);

const hasQMedia = computed(
  () => !!(props.current.image || props.current.video || props.current.audio),
);
const hasAMedia = computed(
  () => !!(props.current.answerImage || props.current.answerVideo || props.current.answerAudio),
);

const emit = defineEmits<{
  openBuzzer: [];
  accept: [double?: boolean];
  reject: [];
  reveal: [];
  close: [];
  resetBuzzer: [];
  assign: [playerId: string];
  openAllPlay: [];
  startAllJudging: [];
  judgeAllPlay: [playerId: string, correct: boolean, double?: boolean];
  flipScore: [playerId: string];
  grantPoints: [playerId: string, amount: number];
  grantGift: [playerId: string];
  swapScores: [aId: string, bId: string];
  grantImmunity: [playerId: string];
  resolveAuction: [playerId: string, amount: number];
}>();

const media = (f?: string) => (f ? `/media/${encodeURIComponent(f)}` : '');
const revealed = computed(() => props.current.phase === 'answer');
const answerImages = computed(() => {
  const images = props.current.answerImages ?? [];
  // На табло исходная картинка уже занимает левую половину экрана.
  return props.fullscreen && images.length > 1 && images[0] === props.current.image
    ? images.slice(1)
    : images;
});
const mod = computed(() => props.current.modifier ?? null);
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
const grantAmount = ref(0);

// Модификаторы, где ведущему достаточно ткнуть в одного игрока.
const SINGLE_PICK: Record<string, string> = {
  catInBag: 'Отдать вопрос игроку:',
  plusMinus: 'Перевернуть счёт игроку:',
  gift: 'Кому уходит номинал клетки:',
  immunity: 'Кому выдать иммунитет:',
};
const singlePickTag = computed(() => (mod.value ? (SINGLE_PICK[mod.value] ?? null) : null));

function singlePick(id: string) {
  switch (mod.value) {
    case 'catInBag':
      return emit('assign', id);
    case 'plusMinus':
      return emit('flipScore', id);
    case 'gift':
      return emit('grantGift', id);
    case 'immunity':
      return emit('grantImmunity', id);
  }
}

// Обмен счётом — единственный модификатор, которому нужны двое.
const swapA = ref('');
const swapB = ref('');
const canSwap = computed(() => !!swapA.value && !!swapB.value && swapA.value !== swapB.value);

// Аукцион: сумма выигравшей ставки (по умолчанию — номинал).
const bid = ref(0);
watch(
  () => props.current.phase === 'shown' && mod.value === 'stake',
  (on) => {
    if (on) bid.value = props.current.price;
  },
  { immediate: true },
);

// Сколько начисляется/списывается при судействе: ставка аукциона или номинал;
// «без риска» за неверный ответ не штрафует.
const winVal = computed(() => props.current.stake || props.current.price);
const loseVal = computed(() => (mod.value === 'noRisk' ? 0 : winVal.value));
</script>

<template>
  <div class="q-overlay" :class="{ fullscreen }">
    <div class="q-card panel">
      <header class="q-head">
        <div class="q-head-left">
          <span class="q-theme">{{ current.theme }}</span>
          <span v-if="mod && showModifier" class="q-mod">{{ MOD_LABEL[mod] }}</span>
        </div>
        <CountdownTimer v-if="current.timer" :timer="current.timer" />
        <span class="q-price">{{ current.price }}</span>
      </header>

      <div v-if="isHost && current.comments" class="host-answer">
        <span class="tag">Подсказка ведущему</span>
        <span class="ha-text">{{ current.comments }}</span>
      </div>
      <InteractiveQuestion
        v-if="current.submissionId"
        :key="current.submissionId"
        :current="current"
        :screen="fullscreen"
        :host="isHost"
      />
      <div
        v-else
        class="q-mid"
        :class="{ split: fullscreen && revealed && (current.image || current.text) }"
      >
        <div class="q-body">
          <template v-if="showMedia">
            <QuestionGallery
              v-if="current.images && current.images.length > 1"
              :images="current.images"
            />
            <img v-else-if="current.image" :src="media(current.image)" class="q-media" alt="" />
            <video
              v-if="current.video"
              :src="media(current.video)"
              class="q-media"
              controls
              autoplay
            />
            <audio
              v-if="current.audio"
              :src="media(current.audio)"
              controls
              autoplay
              class="q-audio"
            />
          </template>
          <div v-else-if="hasQMedia" class="q-onscreen">🖥️ Медиа — на экране</div>
          <p v-if="current.text" class="q-text">{{ current.text }}</p>
        </div>

        <!-- Статус -->
        <div class="q-status">
          <div v-if="current.buzzedBy" class="buzzed">
            <span class="ping">🔔</span> Отвечает: <b>{{ current.buzzedBy.name }}</b>
          </div>
          <div v-else-if="current.buzzOpen" class="open">Кнопка открыта — жмите!</div>
          <div v-else-if="current.phase === 'allAnswering'" class="open">
            Отвечают все — игроки пишут…
          </div>
          <div v-else-if="!revealed && !mod" class="closed">Кнопка закрыта</div>
        </div>

        <!-- Ответ заранее — только ведущему, до раскрытия -->
        <div v-if="isHost && !revealed && current.answer" class="host-answer">
          <span class="tag">👁️ Ответ — видите только вы</span>
          <span class="ha-text">{{ current.answer }}</span>
        </div>

        <!-- «Отвечают все»: список ответов -->
        <div v-if="mod === 'allPlay' && current.answerers" class="allplay">
          <div v-for="a in current.answerers" :key="a.id" class="ap-row">
            <span class="ap-name">{{ a.name }}</span>
            <template v-if="current.phase === 'allAnswering'">
              <span :class="a.answerSubmitted ? 'done-b' : 'pending-b'">
                {{ a.answerSubmitted ? 'ответил ✓' : 'пишет…' }}
              </span>
            </template>
            <template v-else>
              <span class="ap-ans">«{{ a.answer || '—' }}»</span>
              <span v-if="isHost && current.phase === 'allJudging'" class="jbtns">
                <button
                  class="btn btn-green sm"
                  :class="{ picked: a.result === 'right' && a.multiplier !== 2 }"
                  @click="emit('judgeAllPlay', a.id, true)"
                >
                  ✓ +{{ current.price }}
                </button>
                <button
                  class="btn btn-gold sm"
                  :class="{ picked: a.result === 'right' && a.multiplier === 2 }"
                  @click="emit('judgeAllPlay', a.id, true, true)"
                >
                  ×2 +{{ current.price * 2 }}
                </button>
                <button
                  class="btn btn-red sm"
                  :class="{ picked: a.result === 'wrong' }"
                  @click="emit('judgeAllPlay', a.id, false)"
                >
                  ✗ −{{ current.price }}
                </button>
              </span>
              <span v-else class="ap-res">{{
                a.result === 'right' ? '✓' : a.result === 'wrong' ? '✗' : ''
              }}</span>
            </template>
          </div>
        </div>

        <!-- Ответ для всех, после раскрытия -->
        <transition name="fade">
          <div v-if="revealed && (current.answer || hasAMedia)" class="q-answer">
            <span class="tag">Ответ</span>
            <template v-if="showMedia">
              <img
                v-for="(id, i) in answerImages"
                :key="i"
                :src="media(id)"
                class="a-media"
                alt=""
              />
              <video
                v-if="current.answerVideo"
                :src="media(current.answerVideo)"
                class="a-media"
                controls
                autoplay
              />
              <audio
                v-if="current.answerAudio"
                :src="media(current.answerAudio)"
                controls
                autoplay
                class="q-audio"
              />
            </template>
            <div v-else-if="hasAMedia" class="q-onscreen">🖥️ Медиа ответа — на экране</div>
            <p v-if="current.answer">{{ current.answer }}</p>
          </div>
        </transition>
      </div>

      <!-- Панель ведущего -->
      <footer v-if="isHost" class="q-controls">
        <!-- выбор одного игрока: кот в мешке / плюс на минус / подарок / иммунитет -->
        <div v-if="singlePickTag && current.phase === 'shown'" class="pick">
          <span class="tag">{{ singlePickTag }}</span>
          <div class="pbtns">
            <button v-for="p in players" :key="p.id" class="btn" @click="singlePick(p.id)">
              {{ p.name }}
            </button>
            <span v-if="!players.length" class="closed">Нет игроков</span>
          </div>
        </div>

        <!-- обмен счётом: нужны двое -->
        <div v-if="mod === 'swapScore' && current.phase === 'shown'" class="pick">
          <span class="tag">Кто с кем меняется счётом:</span>
          <div class="pbtns">
            <select v-model="swapA" class="grant-input">
              <option value="">— первый —</option>
              <option v-for="p in players" :key="p.id" :value="p.id">
                {{ p.name }} ({{ p.score }})
              </option>
            </select>
            <select v-model="swapB" class="grant-input">
              <option value="">— второй —</option>
              <option v-for="p in players" :key="p.id" :value="p.id">
                {{ p.name }} ({{ p.score }})
              </option>
            </select>
            <button class="btn" :disabled="!canSwap" @click="emit('swapScores', swapA, swapB)">
              Поменять
            </button>
          </div>
        </div>

        <!-- попроси баллов: сумма + кому выдать -->
        <div v-if="mod === 'askPoints' && current.phase === 'shown'" class="pick">
          <span class="tag"
            >Игрок просит баллы — введите сумму и выдайте (или «Закрыть» = отказ):</span
          >
          <input v-model.number="grantAmount" type="number" class="grant-input" placeholder="0" />
          <div class="pbtns">
            <button
              v-for="p in players"
              :key="p.id"
              class="btn btn-green"
              @click="emit('grantPoints', p.id, grantAmount)"
            >
              Дать {{ grantAmount || 0 }} → {{ p.name }}
            </button>
            <span v-if="!players.length" class="closed">Нет игроков</span>
          </div>
        </div>

        <!-- аукцион: ведущий вводит выигравшую ставку и выбирает игрока -->
        <div v-if="mod === 'stake' && current.phase === 'shown'" class="pick">
          <span class="tag"
            >Аукцион — введите выигравшую ставку и выберите игрока (номинал
            {{ current.price }}):</span
          >
          <input
            v-model.number="bid"
            type="number"
            class="grant-input"
            :placeholder="String(current.price)"
          />
          <div class="pbtns">
            <button
              v-for="p in players"
              :key="p.id"
              class="btn btn-gold"
              @click="emit('resolveAuction', p.id, bid)"
            >
              Ставка {{ bid || 0 }} → {{ p.name }}
            </button>
            <span v-if="!players.length" class="closed">Нет игроков</span>
          </div>
        </div>

        <!-- обычный вопрос / без риска: открыть кнопку -->
        <button
          v-if="(!mod || mod === 'noRisk') && !current.buzzOpen && !current.buzzedBy && !revealed"
          class="btn btn-gold"
          @click="emit('openBuzzer')"
        >
          🔔 Открыть кнопку
        </button>

        <!-- отвечают все -->
        <button
          v-if="mod === 'allPlay' && current.phase === 'shown'"
          class="btn btn-gold"
          @click="emit('openAllPlay')"
        >
          👥 Открыть для всех
        </button>
        <button
          v-if="mod === 'allPlay' && current.phase === 'allAnswering'"
          class="btn btn-gold"
          @click="emit('startAllJudging')"
        >
          {{ current.submissionId ? 'Завершить и проверить' : 'К судейству →' }}
        </button>

        <!-- судейство одиночного ответа (буллит / кот в мешке / аукцион) -->
        <template v-if="current.buzzedBy && current.phase === 'answering'">
          <button class="btn btn-green" @click="emit('accept')">✓ Верно (+{{ winVal }})</button>
          <button class="btn btn-gold" @click="emit('accept', true)">×2 (+{{ winVal * 2 }})</button>
          <button class="btn btn-red" @click="emit('reject')">✗ Неверно (−{{ loseVal }})</button>
        </template>

        <button
          v-if="!current.submissionId && !revealed && current.phase !== 'shown'"
          class="btn"
          @click="emit('reveal')"
        >
          Показать ответ
        </button>
        <button
          v-if="(!mod || mod === 'noRisk') && !revealed && (current.buzzOpen || current.buzzedBy)"
          class="btn"
          @click="emit('resetBuzzer')"
        >
          Сброс кнопки
        </button>
        <button v-if="!current.submissionId || revealed" class="btn" @click="emit('close')">
          Закрыть вопрос →
        </button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.q-overlay {
  position: fixed;
  inset: 0;
  z-index: 50;
  display: grid;
  place-items: center;
  padding: 24px;
  background: rgba(4, 8, 20, 0.72);
  backdrop-filter: blur(6px);
}
.q-card {
  width: min(940px, 100%);
  max-height: 92vh;
  max-height: 92dvh;
  overflow: auto;
  padding: 30px 34px 26px;
  box-shadow:
    var(--shadow),
    0 0 0 1px rgba(246, 201, 69, 0.12);
  display: flex;
  flex-direction: column;
  gap: 18px;
  animation: qin 0.4s cubic-bezier(0.2, 0.8, 0.2, 1) both;
}
@keyframes qin {
  from {
    opacity: 0;
    transform: translateY(20px) scale(0.96);
  }
  to {
    opacity: 1;
    transform: translateY(0) scale(1);
  }
}

/* ---------- Полноэкранный режим (роль «Экран»/табло) ---------- */
.q-overlay.fullscreen {
  padding: 0;
  background: radial-gradient(120% 120% at 50% 0%, rgba(26, 44, 94, 0.55), rgba(4, 8, 20, 0.96));
}
.q-overlay.fullscreen .q-card {
  width: 100%;
  max-width: 100%;
  height: 100vh;
  height: 100dvh;
  max-height: none;
  border-radius: 0;
  border: none;
  padding: clamp(24px, 4vw, 60px);
  gap: clamp(16px, 3vh, 34px);
}
/* тело вопроса растягивается и центрирует медиа/текст */
.q-overlay.fullscreen .q-body {
  flex: 1;
  justify-content: center;
}
.q-overlay.fullscreen .q-media {
  max-height: 66vh;
}
.q-overlay.fullscreen .q-text {
  font-size: clamp(30px, 4.2vw, 56px);
}
.q-overlay.fullscreen .q-theme {
  font-size: clamp(18px, 2vw, 28px);
}
.q-overlay.fullscreen .q-price {
  font-size: clamp(44px, 5vw, 68px);
}
.q-overlay.fullscreen .q-status {
  font-size: clamp(20px, 2.4vw, 30px);
}
.q-overlay.fullscreen .buzzed {
  font-size: clamp(26px, 3vw, 40px);
}
.q-overlay.fullscreen .q-answer {
  padding: clamp(18px, 3vh, 32px);
}
.q-overlay.fullscreen .q-answer p {
  font-size: clamp(30px, 4vw, 52px);
}
.q-overlay.fullscreen .a-media {
  max-height: 52vh;
}

/* Средний блок: по умолчанию колонка (как было), на табло растягивается. */
.q-mid {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.q-overlay.fullscreen .q-mid {
  flex: 1;
  min-height: 0;
}
/* На табло после раскрытия — вопрос слева, ответ справа (в две колонки). */
.q-mid.split {
  flex-direction: row;
  align-items: stretch;
  gap: clamp(20px, 3vw, 48px);
}
.q-mid.split > .q-body {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.q-mid.split > .q-status {
  display: none;
}
.q-mid.split > .q-answer {
  flex: 1;
  min-width: 0;
  min-height: 0;
  margin: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  gap: 14px;
  align-self: stretch;
}
/* Картинка забирает остаток высоты колонки и ужимается по object-fit.
   Фиксированная max-height тут не годится: вместе с текстом вопроса или
   подписью ответа она перерастала колонку, и та уходила в скролл. */
.q-mid.split .q-media,
.q-mid.split .a-media {
  flex: 1 1 auto;
  min-height: 0;
  max-height: none;
  width: 100%;
  object-fit: contain;
  margin: 0;
}
/* Текст и подпись всегда видны целиком — ужимается только картинка. */
.q-mid.split .q-text,
.q-mid.split .q-answer p {
  flex: 0 0 auto;
}
.q-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}
.q-head-left {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.q-theme {
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 1px;
  color: var(--blue);
}
.q-mod {
  font-size: 14px;
  font-weight: 700;
  color: #201500;
  background: linear-gradient(180deg, var(--gold), var(--gold-deep));
  padding: 3px 10px;
  border-radius: 999px;
  align-self: flex-start;
}
.q-price {
  font-size: 38px;
  font-weight: 800;
  color: var(--gold-2);
  text-shadow: 0 2px 18px rgba(246, 201, 69, 0.45);
}
.q-body {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 18px;
  padding: 10px 0;
}
.q-text {
  font-size: clamp(22px, 3.2vw, 34px);
  font-weight: 600;
  line-height: 1.35;
  text-align: center;
  /* Переводы строк осмысленные: движок склеивает ими текстовые блоки вопроса,
     а темы-угадайки перечисляют ими варианты ответа. */
  white-space: pre-wrap;
}
.q-media {
  max-width: 100%;
  max-height: 46vh;
  border-radius: 14px;
  border: 1px solid var(--border);
}
.q-audio {
  width: 100%;
}
.q-onscreen {
  padding: 10px 18px;
  border-radius: 12px;
  background: rgba(110, 168, 255, 0.12);
  border: 1px dashed rgba(110, 168, 255, 0.5);
  color: var(--blue);
  font-weight: 700;
  font-size: 15px;
}
.q-status {
  text-align: center;
  min-height: 28px;
  font-size: 18px;
}
.open {
  color: var(--green);
  font-weight: 700;
}
.closed {
  color: var(--text-dim);
}
.buzzed {
  color: var(--gold);
  font-size: 22px;
  font-weight: 700;
}
.ping {
  animation: ring 0.6s ease-in-out infinite;
  display: inline-block;
}
@keyframes ring {
  0%,
  100% {
    transform: rotate(0);
  }
  25% {
    transform: rotate(18deg);
  }
  75% {
    transform: rotate(-18deg);
  }
}
.host-answer {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 12px 16px;
  border-radius: 12px;
  background: rgba(245, 197, 66, 0.1);
  border: 1px dashed rgba(245, 197, 66, 0.55);
}
.host-answer .ha-text {
  font-size: clamp(18px, 2.4vw, 24px);
  font-weight: 700;
  color: var(--gold);
  text-align: center;
  white-space: pre-wrap;
}
.allplay {
  display: grid;
  gap: 8px;
}
.ap-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-radius: 12px;
  background: var(--panel-strong);
  flex-wrap: wrap;
}
.ap-name {
  font-weight: 700;
  min-width: 90px;
}
.ap-ans {
  color: var(--gold);
  flex: 1;
}
.ap-res {
  font-size: 20px;
}
.done-b {
  color: var(--green);
  font-weight: 700;
}
.pending-b {
  color: var(--text-dim);
}
.q-answer {
  text-align: center;
  padding: 18px;
  border-radius: 14px;
  background: rgba(52, 211, 153, 0.12);
  border: 1px solid rgba(52, 211, 153, 0.4);
}
.q-answer p {
  font-size: clamp(22px, 3vw, 30px);
  font-weight: 700;
  color: var(--green);
  margin-top: 6px;
  /* Правильный ответ и текст раскрытия приходят одной строкой через \n. */
  white-space: pre-wrap;
}
.a-media {
  max-width: 100%;
  max-height: 32vh;
  border-radius: 12px;
  margin: 8px auto 0;
  display: block;
}
.q-controls {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  justify-content: center;
  align-items: center;
  border-top: 1px solid var(--border);
  padding-top: 18px;
}
.pick {
  display: flex;
  flex-direction: column;
  gap: 8px;
  align-items: center;
  width: 100%;
}
.pbtns {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  justify-content: center;
}
.grant-input {
  padding: 10px 14px;
  border-radius: 10px;
  background: rgba(0, 0, 0, 0.25);
  border: 1px solid var(--border);
  color: var(--text);
  font-size: 18px;
  text-align: center;
  width: 140px;
  outline: none;
}
.grant-input:focus {
  border-color: var(--gold);
}
.sm {
  padding: 8px 14px;
  font-size: 14px;
}
.picked {
  outline: 3px solid #fff;
}
.fade-enter-active {
  transition: opacity 0.3s ease;
}
.fade-enter-from {
  opacity: 0;
}

/* ---------- Мобильный: оверлей вопроса компактнее, учитываем safe-area ---------- */
@media (max-width: 560px) {
  .q-overlay {
    padding: max(12px, env(safe-area-inset-top)) 12px calc(12px + env(safe-area-inset-bottom));
  }
  .q-card {
    padding: 20px 18px 20px;
    gap: 14px;
  }
  .q-price {
    font-size: 30px;
  }
  .q-controls {
    padding-top: 14px;
  }
}
</style>
