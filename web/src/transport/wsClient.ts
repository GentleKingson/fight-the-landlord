import { resetClock } from './clock';
import { decodeMessage, encodeMessage } from '../protocol/codec';
import { MsgType, type IncomingMessage, type IncomingPayloadMap, type MessageType, type OutgoingPayload } from '../protocol/types';
import { isReady, useAppStore } from '../stores/appStore';
import type { Phase } from '../stores/types';

type Listener = (message: IncomingMessage) => void;

interface PendingAction {
  token: string;
  player: string;
  request?: string;
}

const PENDING_ACTION_STORAGE_KEY = 'ddz_pending_action';
const SYNC_TIMEOUT_MS = 10_000;
const PENDING_ACTION_TIMEOUT_MS = 10_000;
const LOBBY = { interval: 5000, timeout: 15_000 };
const TABLE = { interval: 2000, timeout: 8000 };
function heartbeatPolicy(phase: Phase) {
  return phase === 'dealing' || phase === 'bidding' || phase === 'playing' ? TABLE : LOBBY;
}

const MAX_RECONNECT_DELAY_MS = 15_000;
const SESSION_REPLACED_CLOSE_CODE = 4001;
const ABNORMAL_CLOSE_CODE = 1006;
const GAME_ACTIONS = new Set<string>([MsgType.Bid, MsgType.PlayCards, MsgType.Pass]);
// Only explicit rejections from internal/protocol/errors.go can unlock a live turn.
const TURN_REJECTIONS = new Set([1001, 1002, 3002, 3003, 3004, 3005]);
const READY_GATED_LOBBY_ACTIONS = new Set<string>([
  MsgType.CreateRoom,
  MsgType.JoinRoom,
  MsgType.LeaveRoom,
  MsgType.QuickMatch,
  MsgType.HumansOnly,
  MsgType.FillBots,
  MsgType.CancelMatch,
  MsgType.PracticeMatch,
  MsgType.Ready,
  MsgType.CancelReady,
  MsgType.StartGame
]);

/** Manages the game WebSocket connection, heartbeat, reconnects, and idempotent turn submissions. */
export class GameSocket {
  private socket: WebSocket | null = null;
  private pending: PendingAction | null = null;
  private lastPong = 0;
  private attempts = 0;
  private connectionTimer?: number;
  private actionTimers: number[] = [];
  private unsubscribePhase?: () => void;
  private readonly offline = (): void => {
    if (this.intentionalClose) return;
    this.recover();
    window.clearTimeout(this.reconnectTimer);
    useAppStore.getState().setError('网络已断开，等待网络恢复');
  };
  private readonly wake = (): void => {
    if (document.hidden || this.intentionalClose || !navigator.onLine) return;
    if (this.socket?.readyState === WebSocket.OPEN && this.connectionTimer === undefined &&
        performance.now() - this.lastPong >= heartbeatPolicy(useAppStore.getState().phase).timeout) {
      this.recover();
    }
    if (!this.socket) {
      this.connect();
    } else if (this.socket.readyState === WebSocket.OPEN) {
      this.send(MsgType.Ping, { timestamp: Date.now() });
    }
  };
  private heartbeat: number | null = null;
  private reconnectTimer?: number;
  private intentionalClose = false;
  private readonly listeners = new Set<Listener>();

  constructor(private readonly url: string) {}

  connect(): void {
    if (this.socket) return;
    this.intentionalClose = false;
    window.clearTimeout(this.reconnectTimer);
    window.addEventListener('online', this.wake);
    window.addEventListener('offline', this.offline);
    window.addEventListener('pageshow', this.wake);
    document.addEventListener('visibilitychange', this.wake);
    resetClock();
    // Storage only restores a fresh page. A reconnect must retain the in-memory
    // submission even when storage was unavailable or its write failed.
    if (!this.pending) {
      try {
        const stored: unknown = JSON.parse(sessionStorage.getItem(PENDING_ACTION_STORAGE_KEY) || 'null');
        if (stored && typeof stored === 'object' &&
          'token' in stored && typeof stored.token === 'string' && stored.token &&
          'player' in stored && typeof stored.player === 'string' && stored.player) {
          this.pending = { token: stored.token, player: stored.player };
        }
      } catch {
        // Optional reload recovery when sessionStorage is unavailable or malformed.
      }
    }
    if (this.pending) {
      useAppStore.setState({ submission: 'unknown', submissionMessage: '正在核对上次操作，请勿重复提交' });
    }
    useAppStore.setState({ error: this.attempts ? '正在重新连接服务器…' : '', sessionReplaced: false });

    // Authentication and recovery use the cookie-authenticated handshake.
    // Remove credentials left by older clients; never reuse JS-stored identity.
    try {
      sessionStorage.removeItem('ddz_next_reconnect');
    } catch {
      // Storage may be disabled; cookie authentication still works.
    }
    const socket = new WebSocket(this.url);
    this.socket = socket;
    socket.binaryType = 'arraybuffer';
    const policy = heartbeatPolicy(useAppStore.getState().phase);
    this.connectionTimer = window.setTimeout(() => this.recover(), policy.timeout);

    socket.onopen = () => {
      if (this.socket !== socket) return;
      window.clearTimeout(this.connectionTimer);
      this.connectionTimer = undefined;
      this.lastPong = performance.now();
      useAppStore.setState({ connected: true, syncing: true, error: '' });
      // Only a returning session has a prior game or a receipt to reconcile.
      if (this.pending || useAppStore.getState().playerId) {
        this.connectionTimer = window.setTimeout(() => this.recover(), SYNC_TIMEOUT_MS);
      }
      this.startHeartbeat(policy);
      this.unsubscribePhase = useAppStore.subscribe((state, previous) => {
        if (state.phase === previous.phase) return;
        const next = heartbeatPolicy(state.phase);
        if (next !== heartbeatPolicy(previous.phase)) this.startHeartbeat(next);
        if (state.phase === 'lobby' && isReady(state)) this.send(MsgType.GetOnlineCount);
      });
      this.send(MsgType.Ping, { timestamp: Date.now() });
      if (policy === LOBBY) this.send(MsgType.GetOnlineCount);
      this.send(MsgType.GetMaintenanceStatus);
    };

    socket.onmessage = (event) => {
      if (this.socket !== socket) return;
      let message: IncomingMessage;
      try {
        // socket.binaryType is configured as 'arraybuffer' above.
        message = decodeMessage(event.data as ArrayBuffer);
      } catch {
        useAppStore.getState().setError('收到无效的服务器消息');
        if (useAppStore.getState().syncing) this.recover();
        return;
      }
      if (message.type === MsgType.Pong) this.lastPong = performance.now();
      // The server sends connected (identity) before reconnected (final recovery
      // result). Only the latter can resolve a pending action or unlock sending.
      if (message.type === MsgType.Reconnected && this.pending) {
        const payload = message.payload as { player_id?: string; game_state?: { last_action_token?: string } };
        if (payload.player_id && payload.player_id !== this.pending.player) {
          this.finish(null);
          useAppStore.setState({ submissionMessage: '' });
        } else if (payload.game_state) {
          this.finish(payload.player_id === this.pending.player && payload.game_state.last_action_token === this.pending.token);
        } else {
          this.finish(null);
        }
      }
      const acknowledgement = message.payload as { action_token?: string; player_id?: string };
      if (
        this.pending &&
        acknowledgement.action_token === this.pending.token &&
        acknowledgement.player_id === this.pending.player
      ) {
        this.finish(true);
      }
      if (message.type === MsgType.Error && this.pending && isReady(useAppStore.getState())) {
        const { request_type, code } = message.payload as IncomingPayloadMap['error'];
        if (request_type === this.pending.request) {
          // A failed SQLite acknowledgement can still represent a committed move.
          if (TURN_REJECTIONS.has(code)) this.finish(false, '');
          else this.recover();
        }
      }
      useAppStore.getState().handleMessage(message);
      if (message.type === MsgType.Reconnected) {
        window.clearTimeout(this.connectionTimer);
        this.connectionTimer = undefined;
        this.lastPong = performance.now();
        this.attempts = 0;
        useAppStore.setState({ syncing: false, probing: false });
        if (policy === TABLE && useAppStore.getState().phase === 'lobby') this.send(MsgType.GetOnlineCount);
      }
      for (const listener of this.listeners) {
        listener(message);
      }
    };

    socket.onerror = () => {
      if (this.socket !== socket) return;
      useAppStore.getState().setError('连接失败');
    };

    socket.onclose = (event) => {
      if (this.socket !== socket) return;
      this.stopTimers();
      this.markUnknown();
      this.socket = null;
      useAppStore.getState().setConnected(false);
      if ([SESSION_REPLACED_CLOSE_CODE, 4002, 4003].includes(event.code)) {
        this.intentionalClose = true;
        useAppStore.setState({ sessionReplaced: true });
        window.dispatchEvent(new CustomEvent('ddz-paused', { detail: event.code }));
        return;
      }
      if (!this.intentionalClose) {
        useAppStore.getState().setError('与服务器断开，正在重连');
        const attempt = this.attempts++;
        const delay = attempt === 0 ? Math.random() * 500
          : Math.min(MAX_RECONNECT_DELAY_MS, 1000 * 2 ** (attempt - 1)) * (0.8 + Math.random() * 0.4);
        this.reconnectTimer = window.setTimeout(() => this.connect(), Math.min(MAX_RECONNECT_DELAY_MS, delay));
      }
    };
  }

  close(): void {
    this.intentionalClose = true;
    window.removeEventListener('online', this.wake);
    window.removeEventListener('offline', this.offline);
    window.removeEventListener('pageshow', this.wake);
    document.removeEventListener('visibilitychange', this.wake);
    this.stopTimers();
    this.markUnknown();
    window.clearTimeout(this.reconnectTimer);
    const socket = this.socket;
    this.socket = null;
    socket?.close();
    useAppStore.getState().setConnected(false);
  }

  send(type: MessageType | string, payload?: OutgoingPayload): boolean {
    const action = GAME_ACTIONS.has(type);
    const requiresReady = action || READY_GATED_LOBBY_ACTIONS.has(type);
    const state = useAppStore.getState();
    if (action && this.pending) return false;
    if (this.socket?.readyState !== WebSocket.OPEN || (requiresReady && !isReady(state))) {
      if (action) {
        useAppStore.setState({ submission: 'rejected', submissionMessage: '操作未发送：连接尚未恢复，请稍后重新操作' });
      }
      return false;
    }
    if (action) {
      const token = type === 'bid' ? state.bidToken : state.turnToken;
      if (!token || state.turnPaused || state.currentTurn !== state.playerId) {
        useAppStore.setState({ submission: 'rejected', submissionMessage: '操作未发送：回合已变化，请按当前状态操作' });
        return false;
      }
      this.pending = { token, player: state.playerId, request: type };
      try {
        sessionStorage.setItem(PENDING_ACTION_STORAGE_KEY, JSON.stringify(this.pending));
      } catch {
        // Optional reload recovery when sessionStorage is unavailable.
      }
      useAppStore.setState({ submission: 'pending', submissionMessage: '' });
      this.actionTimers = [
        window.setTimeout(() => useAppStore.setState({ submissionMessage: '操作已提交，等待服务器确认…' }), 300),
        window.setTimeout(() => useAppStore.setState({ submissionMessage: '网络较慢，正在确认操作…' }), 1500),
        window.setTimeout(() => this.send(MsgType.Ping, { timestamp: Date.now() }), 3000),
        window.setTimeout(() => this.recover(), PENDING_ACTION_TIMEOUT_MS)
      ];
    }
    try {
      this.socket.send(encodeMessage(type, payload));
      return true;
    } catch {
      this.recover();
      return false;
    }
  }

  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  private finish(accepted: boolean | null, rejection = '服务器未接受上次操作，请按恢复后的回合状态操作'): void {
    this.clearActionTimers();
    this.pending = null;
    try {
      sessionStorage.removeItem(PENDING_ACTION_STORAGE_KEY);
    } catch {
      // Optional storage cleanup.
    }
    if (accepted === null) {
      useAppStore.setState({ submission: 'idle', submissionMessage: '对局已不可恢复，无法核对上次操作结果；不会自动重发' });
      return;
    }
    useAppStore.setState({
      submission: accepted ? 'confirmed' : 'rejected',
      submissionMessage: accepted ? '' : rejection
    });
  }

  private markUnknown(): void {
    if (this.pending) {
      useAppStore.setState({ submission: 'unknown', submissionMessage: '连接中断，操作结果待核对；重连后自动确认，不会自动重发' });
    }
  }

  private recover(): void {
    const socket = this.socket;
    if (!socket) return;
    // Detach immediately: a half-open TCP close can otherwise stall indefinitely.
    socket.onclose?.({ code: ABNORMAL_CLOSE_CODE } as CloseEvent);
    socket.close();
  }

  private startHeartbeat(policy: typeof LOBBY): void {
    if (this.heartbeat !== null) window.clearInterval(this.heartbeat);
    let beats = 0;
    this.heartbeat = window.setInterval(() => {
      const elapsed = performance.now() - this.lastPong;
      if (elapsed >= policy.timeout && this.connectionTimer === undefined) {
        this.recover();
        return;
      }
      if (elapsed >= 2 * policy.interval) useAppStore.setState({ probing: true });
      this.send(MsgType.Ping, { timestamp: Date.now() });
      if (policy === LOBBY && ++beats % 2 === 0 && !useAppStore.getState().probing && !this.socket?.bufferedAmount) {
        this.send(MsgType.GetOnlineCount);
      }
    }, policy.interval);
  }

  private clearActionTimers(): void {
    for (const timer of this.actionTimers) window.clearTimeout(timer);
    this.actionTimers = [];
  }

  private stopTimers(): void {
    this.unsubscribePhase?.();
    this.clearActionTimers();
    window.clearTimeout(this.connectionTimer);
    if (this.heartbeat !== null) window.clearInterval(this.heartbeat);
    this.heartbeat = null;
  }
}

/** Creates a GameSocket targeting the current page host's `/ws` endpoint. */
export function createGameSocket(): GameSocket {
  const url = `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/ws?account`;
  return new GameSocket(url);
}
