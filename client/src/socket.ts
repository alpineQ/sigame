import { computed, reactive, ref } from 'vue';
import type {
  ClientMessage,
  GameState,
  HostAction,
  Point,
  Role,
  ServerMessage,
  WelcomePayload,
} from '@sigame/shared';

const STORAGE_ID = 'sigame.playerId';
const STORAGE_NAME = 'sigame.playerName';

// Единый реактивный слой соединения — общий на всё приложение.
export const state = reactive({
  connected: false,
  me: null as WelcomePayload | null,
  game: null as GameState | null,
  error: '' as string,
  lastBuzzOk: null as boolean | null,
});

export const joinUrl = computed(() => {
  const url = new URL('/join', location.origin);
  if (/^(localhost|127\..*|0\.0\.0\.0|\[::1?\])$/i.test(url.hostname)) {
    if (!state.me?.lanIP) return '';
    url.hostname = state.me.lanIP;
  }
  return url.href;
});

let ws: WebSocket | null = null;
// Что переотправить после (пере)подключения.
let rejoin: ClientMessage | null = null;
let reconnectTimer: number | null = null;

export const pendingRole = ref<Role | null>(null);

function wsUrl(): string {
  const proto = location.protocol === 'https:' ? 'wss' : 'ws';
  return `${proto}://${location.host}/ws`;
}

function open() {
  ws = new WebSocket(wsUrl());

  ws.onopen = () => {
    state.connected = true;
    if (rejoin) send(rejoin);
  };

  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data) as ServerMessage;
    switch (msg.t) {
      case 'welcome':
        state.me = msg.you;
        state.error = '';
        if (msg.you.role === 'player') {
          localStorage.setItem(STORAGE_ID, msg.you.id);
          localStorage.setItem(STORAGE_NAME, msg.you.name);
          // Держим rejoin в актуальном состоянии: при первом входе он был
          // сформирован ещё без id, поэтому авто-переподключение по устаревшему
          // rejoin заводило бы второго игрока. Предъявляем выданный id.
          rejoin = { t: 'joinPlayer', name: msg.you.name, playerId: msg.you.id };
        }
        break;
      case 'state':
        state.game = msg.state;
        break;
      case 'buzzResult':
        state.lastBuzzOk = msg.ok;
        break;
      case 'error':
        state.error = msg.message;
        // Ошибка ключа (ведущий/экран) — сбрасываем ожидание роли.
        if ((pendingRole.value === 'host' || pendingRole.value === 'screen') && !state.me) {
          pendingRole.value = null;
        }
        break;
    }
  };

  ws.onclose = () => {
    state.connected = false;
    scheduleReconnect();
  };

  ws.onerror = () => ws?.close();
}

function scheduleReconnect() {
  if (reconnectTimer !== null) return;
  reconnectTimer = window.setTimeout(() => {
    reconnectTimer = null;
    open();
  }, 1000);
}

export function reportPlayback(mediaId: string, event: 'playing' | 'ended' | 'error') {
  send({ t: 'mediaEvent', mediaId, event });
}

function send(msg: ClientMessage) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(msg));
  }
}

export function ensureConnected() {
  if (!ws) open();
}

export function joinHost(hostKey: string) {
  pendingRole.value = 'host';
  rejoin = { t: 'joinHost', hostKey };
  ensureConnected();
  send(rejoin);
}

export function joinScreen(hostKey: string) {
  pendingRole.value = 'screen';
  rejoin = { t: 'joinScreen', hostKey };
  ensureConnected();
  send(rejoin);
}

export function joinPlayer(name: string) {
  pendingRole.value = 'player';
  const playerId = localStorage.getItem(STORAGE_ID) ?? undefined;
  rejoin = { t: 'joinPlayer', name, playerId };
  ensureConnected();
  send(rejoin);
}

export function buzz() {
  state.lastBuzzOk = null;
  send({ t: 'buzz' });
}

export function wager(amount: number) {
  send({ t: 'wager', amount });
}

export function finalAnswer(text: string) {
  send({ t: 'finalAnswer', text });
}

export function roundAnswer(text: string) {
  send({ t: 'roundAnswer', text });
}

export function interactiveAnswer(submissionId: string, answer: Point | { choice: string }) {
  send({ t: 'interactiveAnswer', submissionId, ...answer });
}

export function hostAction(action: HostAction) {
  send({ t: 'host', action });
}

export function savedName(): string {
  return localStorage.getItem(STORAGE_NAME) ?? '';
}

export function resetIdentity() {
  localStorage.removeItem(STORAGE_ID);
  localStorage.removeItem(STORAGE_NAME);
  state.me = null;
  pendingRole.value = null;
  rejoin = null;
}
