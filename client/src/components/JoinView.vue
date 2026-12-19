<script setup lang="ts">
import { ref } from 'vue';
import { joinHost, joinPlayer, joinScreen, savedName, state } from '../socket';
import { prepareScreen } from '../playback';
import { unlock } from '../sound';

const mode = ref<'choose' | 'player' | 'host' | 'screen'>(
  location.pathname === '/join' ? 'player' : 'choose',
);
const name = ref(savedName());
const hostKey = ref('');
const screenKey = ref('');

function submitPlayer() {
  if (name.value.trim()) joinPlayer(name.value.trim());
}
function submitHost() {
  if (hostKey.value.trim()) joinHost(hostKey.value.trim());
}
function submitScreen() {
  if (!screenKey.value.trim()) return;
  unlock();
  prepareScreen();
  joinScreen(screenKey.value.trim());
}
</script>

<template>
  <div class="wrap">
    <div class="hero panel">
      <div class="tag">Интеллектуальная игра</div>
      <h1 class="title-glow">СВОЯ ИГРА</h1>

      <!-- Выбор роли -->
      <div v-if="mode === 'choose'" class="choose">
        <button class="role" @click="mode = 'player'">
          <span class="emoji">🎮</span>
          <span class="role-name">Я игрок</span>
          <span class="role-sub">Присоединиться с кнопкой</span>
        </button>
        <button class="role host" @click="mode = 'host'">
          <span class="emoji">🎤</span>
          <span class="role-name">Я ведущий</span>
          <span class="role-sub">Управлять игрой</span>
        </button>
        <button class="role screen" @click="mode = 'screen'">
          <span class="emoji">🖥️</span>
          <span class="role-name">Я экран</span>
          <span class="role-sub">Табло с музыкой и видео</span>
        </button>
      </div>

      <!-- Игрок -->
      <form v-else-if="mode === 'player'" class="form" @submit.prevent="submitPlayer">
        <label>Ваше имя</label>
        <input v-model="name" maxlength="20" placeholder="Например, Аня" autofocus />
        <button class="btn btn-gold big" type="submit" :disabled="!name.trim()">
          Войти в игру
        </button>
        <button class="link" type="button" @click="mode = 'choose'">← назад</button>
      </form>

      <!-- Ведущий -->
      <form v-else-if="mode === 'host'" class="form" @submit.prevent="submitHost">
        <label>Ключ ведущего</label>
        <input v-model="hostKey" type="password" placeholder="по умолчанию: host" autofocus />
        <button class="btn btn-gold big" type="submit" :disabled="!hostKey.trim()">
          Начать вести
        </button>
        <button class="link" type="button" @click="mode = 'choose'">← назад</button>
      </form>

      <!-- Экран (табло) -->
      <form v-else class="form" @submit.prevent="submitScreen">
        <label>Ключ ведущего</label>
        <input v-model="screenKey" type="password" placeholder="по умолчанию: host" autofocus />
        <button class="btn btn-gold big" type="submit" :disabled="!screenKey.trim()">
          Включить табло
        </button>
        <button class="link" type="button" @click="mode = 'choose'">← назад</button>
      </form>

      <p v-if="state.error" class="err">{{ state.error }}</p>
    </div>
  </div>
</template>

<style scoped>
.wrap {
  min-height: 100vh;
  min-height: 100dvh;
  display: grid;
  place-items: center;
  padding: max(clamp(12px, 4vw, 24px), env(safe-area-inset-top))
    max(clamp(12px, 4vw, 24px), env(safe-area-inset-right))
    max(clamp(12px, 4vw, 24px), env(safe-area-inset-bottom))
    max(clamp(12px, 4vw, 24px), env(safe-area-inset-left));
}
.hero {
  width: min(440px, 100%);
  max-width: 100%;
  padding: clamp(26px, 6vw, 42px) clamp(18px, 5vw, 34px);
  text-align: center;
  box-shadow: var(--shadow);
  animation: heroin 0.6s cubic-bezier(0.2, 0.8, 0.2, 1) both;
}
@keyframes heroin {
  from {
    opacity: 0;
    transform: translateY(18px) scale(0.98);
  }
  to {
    opacity: 1;
    transform: translateY(0) scale(1);
  }
}
h1 {
  font-size: clamp(30px, 8vw, 46px);
  line-height: 1.05;
  letter-spacing: 0;
  margin: 8px 0 26px;
  max-width: 100%;
  overflow-wrap: break-word;
}
.choose {
  display: grid;
  gap: 14px;
}
.role {
  position: relative;
  overflow: hidden;
  display: grid;
  gap: 3px;
  padding: 22px;
  border-radius: 18px;
  background: var(--panel-strong);
  border: 1px solid var(--border);
  box-shadow: var(--ring);
  transition:
    transform 0.16s cubic-bezier(0.2, 0.8, 0.2, 1),
    box-shadow 0.2s,
    border-color 0.2s;
}
.role:hover {
  transform: translateY(-4px) scale(1.02);
  border-color: var(--gold);
  box-shadow: 0 18px 40px rgba(246, 201, 69, 0.25);
}
.role.host:hover {
  border-color: var(--blue);
  box-shadow: 0 18px 40px rgba(110, 168, 255, 0.28);
}
.role.screen:hover {
  border-color: var(--cyan);
  box-shadow: 0 18px 40px rgba(95, 224, 208, 0.28);
}
.emoji {
  font-size: 38px;
  filter: drop-shadow(0 4px 12px rgba(0, 0, 0, 0.4));
}
.role-name {
  font-family: var(--font-display);
  font-size: 21px;
  font-weight: 800;
}
.role-sub {
  font-size: 13px;
  color: var(--text-dim);
}
.form {
  display: grid;
  gap: 12px;
  text-align: left;
}
label {
  font-size: 13px;
  color: var(--text-dim);
  letter-spacing: 0.5px;
}
input {
  padding: 14px 16px;
  border-radius: 12px;
  background: rgba(0, 0, 0, 0.25);
  border: 1px solid var(--border);
  color: var(--text);
  font-size: 17px;
  outline: none;
}
input:focus {
  border-color: var(--gold);
}
.big {
  padding: 15px;
  font-size: 17px;
  margin-top: 4px;
}
.link {
  background: none;
  border: none;
  color: var(--text-dim);
  font-size: 14px;
  padding: 4px;
}
.err {
  margin-top: 14px;
  color: var(--red);
  font-weight: 600;
}
</style>
