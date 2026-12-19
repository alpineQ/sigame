<script setup lang="ts">
import { computed, ref } from 'vue';
import type { CurrentQuestion, Point } from '@sigame/shared';
import { interactiveAnswer } from '../socket';
import PointMap from './PointMap.vue';
import QuestionGallery from './QuestionGallery.vue';

const props = defineProps<{
  current: CurrentQuestion;
  playerId?: string;
  screen?: boolean;
  host?: boolean;
}>();
const marker = ref<Point>();
const highlight = ref('');
const mine = computed(() => props.current.answerers?.find((a) => a.id === props.playerId));
const revealed = computed(() => props.current.phase === 'answer');
const canSend = computed(() => !!mine.value && !mine.value.answerSubmitted && !revealed.value);
const submitted = computed(
  () => props.current.answerers?.filter((a) => a.answerSubmitted).length ?? 0,
);

function send(answer: Point | { choice: string }) {
  if (canSend.value && props.current.submissionId) {
    interactiveAnswer(props.current.submissionId, answer);
  }
}
</script>

<template>
  <div class="interactive" :class="{ screen }">
    <div class="task">
      <h2>{{ current.text }}</h2>
      <PointMap
        v-if="current.isPoint"
        :key="revealed ? 'results' : 'question'"
        :current="current"
        :marker="mine?.point ?? marker"
        :highlight="highlight"
        :screen="screen"
        :editable="canSend"
        @mark="marker = $event"
      />
      <template v-else>
        <QuestionGallery
          v-if="current.images && current.images.length > 1"
          :images="current.images"
        />
        <img v-else-if="current.image" :src="'/media/' + current.image" alt="" />
        <div v-if="!revealed" class="choices">
          <button
            v-for="option in current.options"
            :key="option.key"
            class="btn"
            :class="{ chosen: mine?.answer === option.text }"
            :disabled="!canSend"
            @click="send({ choice: option.key })"
          >
            <small>{{ option.key }}</small
            >{{ option.text }}
          </button>
        </div>
      </template>
      <template v-if="canSend && current.isPoint">
        <button class="btn btn-gold" :disabled="!marker" @click="marker && send(marker)">
          {{ marker ? 'Подтвердить точку' : 'Коснитесь нужного места' }}
        </button>
      </template>
      <p v-else-if="mine?.answerSubmitted && !revealed" class="right">✓ Ответ принят</p>
    </div>

    <div class="summary">
      <p v-if="!revealed" class="progress">
        Ответили {{ submitted }} из {{ current.answerers?.length ?? 0 }}
      </p>
      <p v-if="current.answer && (host || revealed)" class="right">
        {{ !revealed ? 'Только ведущему · ' : '' }}{{ current.answer }}
      </p>
      <div v-if="revealed || host" class="entries">
        <div
          v-for="(entry, i) in current.answerers"
          :key="entry.id"
          class="entry"
          :class="{ mine: playerId === entry.id, highlighted: highlight === entry.id }"
        >
          <button
            v-if="revealed && entry.point && !screen"
            class="focus-pin"
            :aria-pressed="highlight === entry.id"
            @click="highlight = highlight === entry.id ? '' : entry.id"
          >
            {{ i + 1 }}. {{ entry.name }}
          </button>
          <b v-else>{{ current.isPoint ? i + 1 + '. ' : '' }}{{ entry.name }}</b>
          <span>{{
            entry.answer || (entry.point ? (revealed ? '' : '✓') : revealed ? 'Пропуск' : '…')
          }}</span>
          <strong v-if="entry.result === 'right'" class="right">✓ +{{ current.price }}</strong>
          <strong v-else-if="entry.result === 'wrong'" class="wrong">✗ −{{ current.price }}</strong>
          <strong v-else-if="entry.result === 'shield'">🛡 0</strong>
        </div>
      </div>
      <template v-if="revealed">
        <img
          v-for="(id, i) in current.answerImages"
          :key="i"
          :src="'/media/' + id"
          alt="Ответ из пака"
        />
      </template>
    </div>
  </div>
</template>

<style scoped>
.interactive,
.task,
.summary,
.entries {
  display: grid;
  min-width: 0;
  gap: 12px;
  text-align: center;
}
.interactive {
  align-items: center;
  font-size: 17px;
}
.task,
.summary {
  align-content: center;
}
h2 {
  font: 700 clamp(19px, 4vw, 25px) / 1.32 var(--font);
}
img,
.clip {
  max-width: 100%;
  max-height: 28dvh;
  margin: auto;
  object-fit: contain;
}
.choices {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(126px, 100%), 1fr));
  gap: 12px;
}
.choices .btn {
  font-size: 1.25em;
  padding: 18px 10px;
  overflow-wrap: anywhere;
}
.choices small {
  display: block;
  color: var(--gold);
  margin-bottom: 6px;
}
.choices .chosen,
.screen .choices .btn:disabled {
  opacity: 1;
  cursor: default;
}
.chosen,
.mine {
  outline: 2px solid var(--gold);
  outline-offset: -2px;
}
.progress {
  color: var(--text-dim);
}
.focus-pin {
  background: transparent;
  text-decoration: underline dotted;
  text-underline-offset: 4px;
  font: inherit;
  font-weight: 700;
}
.entry.highlighted {
  background: #604d21;
}
.entry {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: space-between;
  align-items: center;
  background: var(--panel-strong);
  border-radius: 12px;
  padding: 10px 12px;
  overflow-wrap: anywhere;
}
.right {
  color: var(--green);
  font-weight: 700;
}
.wrong {
  color: var(--red);
}
.screen {
  flex: 1;
  font-size: clamp(17px, 1.6vw, 30px);
  gap: 3vw;
}
.screen h2 {
  font-size: clamp(24px, 2.4vw, 48px);
}
.screen .choices {
  grid-template-columns: repeat(2, 1fr);
}
@media (min-width: 800px) {
  .screen {
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
  }
  .screen .summary {
    max-height: 74dvh;
    overflow: auto;
    align-content: start;
  }
}
</style>
