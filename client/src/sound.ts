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

export type Track = 'lobby' | 'final' | 'snowfall' | 'midnight';
export type MusicMode = 'auto' | 'classic' | 'winter' | 'off';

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
  snowfall: '/sounds/snowfall.mp3',
  midnight: '/sounds/midnight.mp3',
};

const LS_MUTED = 'sigame.sound.muted';
const LS_VOL = 'sigame.sound.vol';
const LS_MUSIC = 'sigame.sound.music';

function savedMode(): MusicMode {
  const mode = localStorage.getItem(LS_MUSIC);
  return mode === 'winter' || mode === 'classic' || mode === 'off' ? mode : 'auto';
}

function clamp01(n: number): number {
  return Number.isFinite(n) ? Math.min(1, Math.max(0, n)) : 0.7;
}

// Реактивные настройки — их читает UI (кнопка звука, ползунок).
export const audio = reactive({
  musicMode: savedMode(),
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
// При переключении фона старый трек должен успеть затихнуть независимо от нового.
const fades = new WeakMap<HTMLAudioElement, number>();
function cancelFade(el: HTMLAudioElement): void {
  clearInterval(fades.get(el));
  fades.delete(el);
}

function targetMusicVolume(): number {
  return clamp01(audio.volume * musicGain * 0.55); // музыка тише эффектов
}

function fade(el: HTMLAudioElement, to: number, ms: number, onDone?: () => void): void {
  cancelFade(el);
  const from = el.volume;
  const steps = Math.max(1, Math.round(ms / 40));
  let i = 0;
  const timer = window.setInterval(() => {
    i += 1;
    el.volume = clamp01(from + (to - from) * (i / steps));
    if (i >= steps) {
      cancelFade(el);
      onDone?.();
    }
  }, 40);
  fades.set(el, timer);
}

/** Включить/сменить фоновый трек. Повторный вызов с тем же треком лишь меняет громкость. */
export function playMusic(track: Track, gain = 1): void {
  desired = { track, gain };

  // Тот же трек — только подстроить громкость (например, «приглушить» под вопрос).
  if (musicTrack === track && musicEl) {
    if (musicGain === gain) return;
    musicGain = gain;
    if (!audio.muted && audio.unlocked) fade(musicEl, targetMusicVolume(), 400);
    return;
  }

  if (audio.muted || !audio.unlocked) return;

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

  resume(next, 700);
  if (prev) fade(prev, 0, 480, () => prev.pause());
}

function resume(el: HTMLAudioElement, ms: number) {
  void el
    .play()
    .then(() => {
      if (musicEl === el && !audio.muted) fade(el, targetMusicVolume(), ms);
    })
    .catch(() => {});
}

/** Остановить фоновую музыку (с затуханием). */
export function stopMusic(immediate = false): void {
  desired = null;
  musicTrack = null;
  const el = musicEl;
  musicEl = null;
  if (!el) return;
  if (immediate) {
    cancelFade(el);
    el.pause();
  } else fade(el, 0, 400, () => el.pause());
}

// ---------- Разблокировка автозапуска ----------
export function unlock(): void {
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
    if (musicEl) {
      cancelFade(musicEl);
      musicEl.pause();
      musicEl.volume = 0;
    }
  } else if (audio.unlocked && desired) {
    if (musicEl && desired.track === musicTrack) resume(musicEl, 400);
    else startTrack(desired.track, desired.gain);
  }
}

export function toggleMuted(): void {
  setMuted(!audio.muted);
}

export function setVolume(v: number): void {
  audio.volume = clamp01(v);
  localStorage.setItem(LS_VOL, String(audio.volume));
  if (musicEl && !audio.muted) {
    cancelFade(musicEl);
    musicEl.volume = targetMusicVolume();
  }
}

export function setMusicMode(mode: MusicMode): void {
  audio.musicMode = mode;
  localStorage.setItem(LS_MUSIC, mode);
}
