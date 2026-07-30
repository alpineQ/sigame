// Общий протокол WebSocket между клиентом (Vue) и сервером (Node).
// Импортируется обеими сторонами как `@sigame/shared`.

export type Role = 'host' | 'player' | 'screen';

export type QuestionPhase =
  | 'shown' //        вопрос на экране, кнопка закрыта
  | 'buzzer' //       кнопка открыта, ждём нажатия
  | 'answering' //    кто-то нажал / назначен, ведущий судит
  | 'allAnswering' // «отвечают все» — игроки пишут ответы
  | 'allJudging' //   «отвечают все» — ведущий судит каждого
  | 'answer'; //      ответ раскрыт

/**
 * Модификаторы делятся на два класса.
 *
 * Накладываемые — садятся на обычный вопрос, вопрос задаётся как всегда:
 * catInBag, allPlay, stake, noRisk, approxAnswers.
 *
 * Клеточные — занимают отдельную клетку без вопроса, раздаются только в первом
 * раунде по одному на тему: plusMinus, askPoints, gift, swapScore, immunity.
 */
export type QuestionModifier =
  | 'catInBag'
  | 'allPlay'
  | 'stake' //         аукцион
  | 'noRisk' //        без риска
  | 'approxAnswers' // за верный ответ — право отвечать приблизительно до конца раунда
  | 'plusMinus'
  | 'askPoints'
  | 'gift' //          цена клетки уходит выбранному игроку
  | 'swapScore' //     два игрока меняются счётом
  | 'immunity'; //     следующий неверный ответ игрока не штрафуется

/** Ответ игрока в режиме «отвечают все». */
export interface AnswerEntry {
  id: string;
  name: string;
  answerSubmitted: boolean;
  answer?: string;
  result?: 'right' | 'wrong' | null;
}

// ---------- Публичное состояние игры (сервер -> все клиенты) ----------

export interface PublicPlayer {
  id: string;
  name: string;
  score: number;
  connected: boolean;
  /** Заблокирован на текущем вопросе (уже ответил неверно). */
  locked: boolean;
  /** Имеет право отвечать приблизительно до конца раунда. */
  approx: boolean;
  /** Есть неизрасходованный иммунитет: следующий неверный ответ без штрафа. */
  immunity: boolean;
}

export interface BoardCell {
  price: number;
  taken: boolean;
}

export interface BoardTheme {
  name: string;
  cells: BoardCell[];
}

export interface CurrentQuestion {
  r: number;
  th: number;
  q: number;
  theme: string;
  price: number;
  text?: string;
  image?: string;
  audio?: string;
  video?: string;
  phase: QuestionPhase;
  buzzOpen: boolean;
  buzzedBy?: { id: string; name: string } | null;
  /** Правильный ответ. Ведущему приходит всегда, игрокам — только после раскрытия. */
  answer?: string;
  /** Картинка/медиа ответа (если есть). */
  answerImage?: string;
  /** Аудио ответа (если есть). */
  answerAudio?: string;
  /** Видео ответа (если есть). */
  answerVideo?: string;
  /** Обратный отсчёт. running=false — пауза (кто-то отвечает). null — таймера нет. */
  timer?: { running: boolean; remainingMs: number } | null;
  /** Модификатор вопроса, если задан. */
  modifier?: QuestionModifier | null;
  /** Выигравшая ставка аукциона (когда идёт ответ по модификатору stake). */
  stake?: number;
  /** Ответы игроков в режиме «отвечают все». */
  answerers?: AnswerEntry[];
}

// ---------- Финальный раунд ----------

export type FinalPhase =
  | 'themeSelect' // убираем 2 из 3 тем
  | 'wager' //       игроки делают ставки
  | 'question' //    показан вопрос, игроки отвечают
  | 'judging' //     ведущий судит каждого
  | 'done'; //       итог раскрыт

export interface FinalPlayerView {
  id: string;
  name: string;
  score: number;
  wagerSubmitted: boolean;
  answerSubmitted: boolean;
  /** Заполняется только в фазе done / для ведущего. */
  wager?: number;
  answer?: string;
  result?: 'right' | 'wrong' | null;
}

export interface FinalState {
  phase: FinalPhase;
  themes: { name: string; eliminated: boolean }[];
  activeTheme?: string | null;
  /** Текст/медиа вопроса. answer приходит ведущему всегда, игрокам — в фазе done. */
  text?: string;
  image?: string;
  answer?: string;
  players: FinalPlayerView[];
  /** Максимально допустимая ставка для меня (только для игрока). */
  myMaxWager?: number;
  myWager?: number | null;
}

export interface GameState {
  packName: string;
  roundIndex: number;
  roundName: string;
  rounds: { name: string; final: boolean }[];
  board: BoardTheme[];
  players: PublicPlayer[];
  current: CurrentQuestion | null;
  /** Не null, когда идёт финальный раунд. */
  final: FinalState | null;
}

// ---------- Сообщения клиент -> сервер ----------

export type HostAction =
  | { a: 'pick'; r: number; th: number; q: number }
  | { a: 'openBuzzer' }
  | { a: 'accept' }
  | { a: 'reject' }
  | { a: 'reveal' }
  | { a: 'close' }
  | { a: 'resetBuzzer' }
  | { a: 'adjustScore'; playerId: string; delta: number }
  | { a: 'setScore'; playerId: string; value: number }
  | { a: 'gotoRound'; index: number }
  | { a: 'resetGame' }
  | { a: 'shutdown' } // выключить сервер: процесс завершается
  | { a: 'kick'; playerId: string }
  // --- модификаторы вопросов ---
  | { a: 'assignQuestion'; playerId: string } // кот в мешке
  | { a: 'openAllPlay' } //                     отвечают все → сбор ответов
  | { a: 'startAllJudging' } //                 отвечают все → судейство
  | { a: 'judgeAllPlay'; playerId: string; correct: boolean }
  | { a: 'flipScore'; playerId: string } //     плюс на минус
  | { a: 'grantPoints'; playerId: string; amount: number } // попроси баллов
  | { a: 'grantGift'; playerId: string } //     подарок: цена клетки выбранному игроку
  | { a: 'swapScores'; aId: string; bId: string } // обмен счётом между двумя игроками
  | { a: 'grantImmunity'; playerId: string } // иммунитет на один неверный ответ
  | { a: 'resolveAuction'; playerId: string; amount: number } // аукцион: победитель и ставка
  // --- финал ---
  | { a: 'eliminateTheme'; th: number }
  | { a: 'revealFinalQuestion' }
  | { a: 'toJudging' }
  | { a: 'judgeFinal'; playerId: string; correct: boolean }
  | { a: 'revealFinalAnswer' }
  | { a: 'resetFinal' };

export type ClientMessage =
  | { t: 'joinHost'; hostKey: string }
  | { t: 'joinScreen'; hostKey: string }
  | { t: 'joinPlayer'; name: string; playerId?: string }
  | { t: 'buzz' }
  | { t: 'wager'; amount: number }
  | { t: 'finalAnswer'; text: string }
  | { t: 'roundAnswer'; text: string } // ответ в режиме «отвечают все»
  | { t: 'host'; action: HostAction }
  | { t: 'ping' };

// ---------- Сообщения сервер -> клиент ----------

export interface WelcomePayload {
  id: string;
  role: Role;
  name: string;
}

export type ServerMessage =
  | { t: 'welcome'; you: WelcomePayload }
  | { t: 'state'; state: GameState }
  | { t: 'buzzResult'; ok: boolean }
  | { t: 'error'; message: string };
