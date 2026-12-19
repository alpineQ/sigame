// Диспетчер звука для экрана ведущего.
//
// Сервер шлёт полные снапшоты GameState; на каждое обновление мы сравниваем
// прошлый снапшот с новым и по переходам выводим эффекты и подбираем фоновую музыку.
// Это работает независимо от того, кто инициировал изменение (ведущий/игрок/таймер).

import { watch } from 'vue';
import type { GameState } from '@sigame/shared';
import { state } from './socket';
import { audio, playMusic, playSfx, setMusicMode, setMuted, setVolume, stopMusic } from './sound';

type QResolve = 'right' | 'wrong' | 'timeup' | null;

// Не занимать второй медиаканал телевизора фоном или звуковыми эффектами.
function playingMedia(g: GameState) {
  return g.playback && !['ended', 'buzzed', 'error'].includes(g.playback.status);
}

function qid(g: GameState): string | null {
  const c = g.current;
  return c ? `${c.r}-${c.th}-${c.q}` : null;
}

function scoreOf(g: GameState, id: string): number | undefined {
  return g.players.find((p) => p.id === id)?.score;
}

/** Итог по изменению счёта между снапшотами: кто-то прибавил / потерял очки. */
function scoreDelta(prev: GameState, next: GameState): { up: boolean; down: boolean } {
  let up = false;
  let down = false;
  for (const p of next.players) {
    const was = scoreOf(prev, p.id);
    if (was === undefined) continue;
    if (p.score > was) up = true;
    else if (p.score < was) down = true;
  }
  return { up, down };
}

function react(prev: GameState, g: GameState): void {
  if (playingMedia(g)) {
    stopMusic(true);
    return;
  }
  // --- Смена раунда ---
  if (g.roundIndex !== prev.roundIndex) {
    playSfx('round');
  }

  const id = qid(g);
  const wasId = qid(prev);
  const sameQuestion = id !== null && id === wasId;

  // --- Открыт новый вопрос ---
  if (id !== null && id !== wasId) {
    playSfx('question');
  }

  if (sameQuestion && g.current && prev.current) {
    // Кнопка открылась — «можно жать».
    if (g.current.buzzOpen && !prev.current.buzzOpen) playSfx('ready');
    // Игрок нажал кнопку.
    if (g.current.buzzedBy && !prev.current.buzzedBy) playSfx('buzzer');
  }

  // --- Верно / неверно (по изменению счёта) ---
  const { up, down } = scoreDelta(prev, g);
  let resolve: QResolve = null;
  if (up) resolve = 'right';
  else if (down) resolve = 'wrong';

  // --- Время вышло / вопрос закрыт без ответа ---
  // Вопрос перешёл в фазу «ответ» без изменения счёта и без нажатия — это таймаут
  // (или ведущий раскрыл ответ, никого не засчитав).
  if (
    sameQuestion &&
    g.current?.phase === 'answer' &&
    prev.current &&
    prev.current.phase !== 'answer' &&
    !up &&
    !down
  ) {
    resolve = 'timeup';
  }

  if (resolve === 'right') playSfx('correct');
  else if (resolve === 'wrong') playSfx('wrong');
  else if (resolve === 'timeup') playSfx('timeup');

  // --- Финал: раскрыты итоги → аплодисменты ---
  if (g.final?.phase === 'done' && prev.final?.phase !== 'done' && !g.final.answerVideo) {
    playSfx('applause');
  }

  updateMusic(g);
}

/** Подобрать фоновую музыку под текущий экран. */
function updateMusic(g: GameState): void {
  if (playingMedia(g)) {
    stopMusic(true);
    return;
  }
  if (audio.musicMode === 'off') {
    stopMusic();
    return;
  }
  const winter = audio.musicMode === 'winter' || (audio.musicMode === 'auto' && g.winterMusic);
  const lobby = winter ? 'snowfall' : 'lobby';
  // Итоги финала — глушим музыку, чтобы звучали аплодисменты.
  if (g.final && (g.final.phase === 'done' || (g.final.phase === 'question' && g.final.video))) {
    stopMusic();
    return;
  }
  if (g.final) {
    playMusic(winter ? 'midnight' : 'final', 1);
    return;
  }
  // Обычный ход: спокойный фон на табло.
  // Во время вопроса приглушаем; если у вопроса есть своё аудио/видео —
  // глушим фон полностью, чтобы он не мешал медиа пака.
  if (!g.current) {
    playMusic(lobby, 1);
    return;
  }
  const hasOwnMedia = !!(
    g.current.audio ||
    g.current.video ||
    g.current.answerAudio ||
    g.current.answerVideo
  );
  playMusic(lobby, hasOwnMedia ? 0 : 0.4);
}

/** Звук воспроизводится на табло, настройки приходят с пульта ведущего. */
export function useSoundDirector(): void {
  watch(
    () => audio.musicMode,
    () => {
      if (state.game) updateMusic(state.game);
    },
  );
  watch(
    () => state.game,
    (g, prev) => {
      if (!g) {
        stopMusic();
        return;
      }
      if (g.sound) {
        if (audio.volume !== g.sound.volume / 100) setVolume(g.sound.volume / 100);
        if (audio.muted !== g.sound.muted) setMuted(g.sound.muted);
        if (audio.musicMode !== g.sound.music) setMusicMode(g.sound.music);
      }
      if (!prev) {
        updateMusic(g); // первый снапшот — просто завести музыку, без эффектов
        return;
      }
      react(prev, g);
    },
    { immediate: true },
  );
}
