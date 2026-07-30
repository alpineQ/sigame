// Звуковой движок: короткие эффекты (SFX) + зацикленная фоновая музыка.
//
// Учитывает политику автозапуска браузеров: звук реально начинает играть только
// после первого жеста пользователя (клик/тап/клавиша). До этого желаемая музыка
// запоминается и стартует в момент разблокировки.
//
// Файлы лежат в client/public/sounds/ → раздаются по /sounds/*.mp3 и вшиваются
// в бинарь вместе с client/dist.

import { reactive } from 'vue';

export type Sfx =
  | 'question' //  открыт вопрос
  | 'buzzer' //    игрок нажал кнопку
  | 'ready' //     кнопка открыта — можно жать
  | 'correct' //   верный ответ
  | 'wrong' //     неверный ответ
  | 'timeup' //    время вышло / вопрос закрыт без ответа
  | 'round' //     смена раунда
  | 'applause'; // итоги / победитель

export type Track = 'lobby' | 'final';

const SFX_URL: Record<Sfx, string> = {
  question: '/sounds/question.mp3',
  buzzer: '/sounds/buzzer.mp3',
  ready: '/sounds/ready.mp3',
  correct: '/sounds/correct.mp3',
  wrong: '/sounds/wrong.mp3',
  timeup: '/sounds/timeup.mp3',
  round: '/sounds/round.mp3',
  applause: '/sounds/applause.mp3',
};

const TRACK_URL: Record<Track, string> = {
  lobby: '/sounds/music-lobby.mp3',
  final: '/sounds/music-final.mp3',
};

const LS_MUTED = 'sigame.sound.muted';
const LS_VOL = 'sigame.sound.vol';

function clamp01(n: number): number {
  return Number.isFinite(n) ? Math.min(1, Math.max(0, n)) : 0.7;
}

// Реактивные настройки — их читает UI (кнопка звука, ползунок).
export const audio = reactive({
  muted: localStorage.getItem(LS_MUTED) === '1',
  volume: clamp01(Number(localStorage.getItem(LS_VOL) ?? '0.7')),
  unlocked: false,
});

// ---------- Короткие эффекты ----------
// На каждый эффект держим маленький пул элементов, чтобы частые повторные
// срабатывания (нажатия кнопки) не обрывали предыдущий звук.
const sfxPool: Record<string, HTMLAudioElement[]> = {};

function sfxEl(name: Sfx): HTMLAudioElement {
  const pool = (sfxPool[name] ??= []);
  const free = pool.find((a) => a.paused || a.ended);
  if (free) return free;
  if (pool.length >= 4) return pool[0]; // предел — переиспользуем самый старый
  const el = new Audio(SFX_URL[name]);
  el.preload = 'auto';
  pool.push(el);
  return el;
}

/** Проиграть эффект. gain — множитель громкости (0…1) поверх общей. */
export function playSfx(name: Sfx, gain = 1): void {
  if (audio.muted || !audio.unlocked) return;
  const el = sfxEl(name);
  try {
    el.currentTime = 0;
  } catch {
    /* элемент ещё не готов — не страшно */
  }
  el.volume = clamp01(audio.volume * gain);
  void el.play().catch(() => {});
}

// ---------- Фоновая музыка ----------
// Один активный трек, зацикленный, с плавным появлением/затуханием.
let musicEl: HTMLAudioElement | null = null;
let musicTrack: Track | null = null;
let musicGain = 1; // множитель конкретного трека поверх общей громкости
let desired: { track: Track; gain: number } | null = null; // что хотим играть
let fadeTimer: number | null = null;

function targetMusicVolume(): number {
  return clamp01(audio.volume * musicGain * 0.55); // музыка тише эффектов
}

function fade(el: HTMLAudioElement, to: number, ms: number, onDone?: () => void): void {
  if (fadeTimer !== null) {
    clearInterval(fadeTimer);
    fadeTimer = null;
  }
  const from = el.volume;
  const steps = Math.max(1, Math.round(ms / 40));
  let i = 0;
  fadeTimer = window.setInterval(() => {
    i += 1;
    el.volume = clamp01(from + (to - from) * (i / steps));
    if (i >= steps) {
      if (fadeTimer !== null) clearInterval(fadeTimer);
      fadeTimer = null;
      onDone?.();
    }
  }, 40);
}

/** Включить/сменить фоновый трек. Повторный вызов с тем же треком лишь меняет громкость. */
export function playMusic(track: Track, gain = 1): void {
  desired = { track, gain };

  // Тот же трек — только подстроить громкость (например, «приглушить» под вопрос).
  if (musicTrack === track && musicEl) {
    musicGain = gain;
    if (!audio.muted && audio.unlocked) fade(musicEl, targetMusicVolume(), 400);
    return;
  }

  if (audio.muted || !audio.unlocked) {
    // Стартуем позже — в unlock()/setMuted(false).
    musicTrack = track;
    musicGain = gain;
    return;
  }

  startTrack(track, gain);
}

function startTrack(track: Track, gain: number): void {
  const prev = musicEl;
  const next = new Audio(TRACK_URL[track]);
  next.loop = true;
  next.preload = 'auto';
  next.volume = 0;

  musicEl = next;
  musicTrack = track;
  musicGain = gain;

  void next
    .play()
    .then(() => fade(next, targetMusicVolume(), 700))
    .catch(() => {});

  if (prev) {
    const old = prev;
    // короткое затухание уходящего трека без общего fadeTimer, чтобы не конфликтовать
    const from = old.volume;
    let i = 0;
    const steps = 12;
    const t = window.setInterval(() => {
      i += 1;
      old.volume = clamp01(from * (1 - i / steps));
      if (i >= steps) {
        clearInterval(t);
        old.pause();
      }
    }, 40);
  }
}

/** Остановить фоновую музыку (с затуханием). */
export function stopMusic(): void {
  desired = null;
  musicTrack = null;
  const el = musicEl;
  musicEl = null;
  if (el) fade(el, 0, 400, () => el.pause());
}

// ---------- Разблокировка автозапуска ----------
function unlock(): void {
  if (audio.unlocked) return;
  audio.unlocked = true;
  if (desired && !audio.muted) startTrack(desired.track, desired.gain);
}

if (typeof window !== 'undefined') {
  const onGesture = () => unlock();
  for (const ev of ['pointerdown', 'touchstart', 'keydown'] as const) {
    window.addEventListener(ev, onGesture, { once: true, passive: true });
  }
}

// ---------- Управление из UI ----------
export function setMuted(v: boolean): void {
  audio.muted = v;
  localStorage.setItem(LS_MUTED, v ? '1' : '0');
  if (v) {
    if (musicEl) musicEl.pause();
  } else if (audio.unlocked) {
    if (musicEl)
      void musicEl
        .play()
        .then(() => fade(musicEl!, targetMusicVolume(), 400))
        .catch(() => {});
    else if (desired) startTrack(desired.track, desired.gain);
  }
}

export function toggleMuted(): void {
  setMuted(!audio.muted);
}

export function setVolume(v: number): void {
  audio.volume = clamp01(v);
  localStorage.setItem(LS_VOL, String(audio.volume));
  if (musicEl && !audio.muted) musicEl.volume = targetMusicVolume();
}
