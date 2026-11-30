import { useCallback, useEffect, useState } from 'react';
import { MsgType, type MessageType } from '../../protocol/types';
import { useAppStore } from '../../stores/appStore';
import type { LeaderboardPeriod } from '../../stores/types';
import type { GameSocket } from '../../transport/wsClient';

const LOBBY_REQUEST_TIMEOUT_MS = 10_000;
const LOBBY_REFRESH_MS = 15_000;
const LEADERBOARD_LIMIT = 30;

/** State and retry handle returned by `useLobbyRequest`. */
export interface LobbyRequestResult {
  status: string;
  retry: () => void;
  requested: boolean;
}

/**
 * Issues a lobby read request (`get_leaderboard`, `get_stats`, `get_room_list`)
 * and tracks loading/error status. These three lobby reads have distinct response
 * types and no request IDs.
 */
export function useLobbyRequest(
  socket: GameSocket,
  request: MessageType,
  response: MessageType,
  immediate = true,
  period?: LeaderboardPeriod
): LobbyRequestResult {
  const isDemo = typeof window !== 'undefined' && new URLSearchParams(window.location.search).has('demo');
  const connected = useAppStore((state) => state.connected);
  const [status, setStatus] = useState(immediate && !isDemo ? '正在加载…' : '');
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (isDemo || (!immediate && attempt === 0)) return;
    if (!connected) {
      setStatus('连接恢复后自动刷新');
      return;
    }
    let pending = false;
    let loaded = false;
    let timer: number | undefined;
    const finish = (message: string) => {
      window.clearTimeout(timer);
      pending = false;
      if (message && loaded) return;
      loaded = !message;
      setStatus(message);
    };
    const unsubscribe = socket.subscribe((message) => {
      if (!pending) return;
      if (message.type === response) {
        if (period && (message.payload as { type?: string })?.type !== period) return;
        finish('');
      }
      if (message.type === MsgType.Error) {
        const error = message.payload as { request_type?: string; message?: string };
        if (error.request_type === request) finish(error.message || '请求失败，请重试');
      }
    });
    const refresh = () => {
      if (pending || document.hidden) return;
      pending = true;
      if (!loaded) setStatus('正在加载…');
      timer = window.setTimeout(() => finish('请求超时，请重试'), LOBBY_REQUEST_TIMEOUT_MS);
      if (socket.send(request, period ? { type: period, offset: 0, limit: LEADERBOARD_LIMIT } : undefined) === false) {
        finish('连接不可用，请连接恢复后重试');
      }
    };
    refresh();
    const interval = immediate ? window.setInterval(refresh, LOBBY_REFRESH_MS) : undefined;
    if (immediate) {
      document.addEventListener('visibilitychange', refresh);
      window.addEventListener('focus', refresh);
    }
    return () => {
      unsubscribe();
      window.clearTimeout(timer);
      window.clearInterval(interval);
      document.removeEventListener('visibilitychange', refresh);
      window.removeEventListener('focus', refresh);
    };
  }, [socket, request, response, attempt, immediate, isDemo, period, connected]);
  const retry = useCallback(() => {
    setAttempt((value) => value + 1);
  }, []);
  return { status, retry, requested: isDemo || immediate || attempt > 0 };
}
