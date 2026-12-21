import type { StateCreator } from 'zustand';
import type { AppState, MessageHandler, ConnectionSlice } from './types';
import { MsgType, type IncomingPayloadMap } from '../protocol/types';
import { observeClock, turnTiming } from '../transport/clock';
import { INITIAL_TABLE, restoreSnapshot } from './tableState';

export const createConnectionSlice: StateCreator<AppState, [], [], ConnectionSlice> = (set, get) => ({
  submission: 'idle',
  submissionMessage: '',
  connected: false,
  syncing: false,
  probing: false,
  sessionReplaced: false,
  playerId: '',
  playerName: '',
  latency: 0,
  error: '',
  maintenance: false,

  setConnected: (connected) => {
    set({
      connected,
      ...(!connected
        ? { syncing: false, probing: false, latency: 0, cancellingMatch: false, roomRequest: null }
        : {}),
      ...(!connected && get().phase === 'matching' ? { phase: 'lobby' as const } : {})
    });
  },
  setError: (error) => {
    set({ error });
  }
});

export const handleConnectionMessage: MessageHandler = (message, state, set) => {
  switch (message.type) {
    case MsgType.Connected: {
      const payload = message.payload as IncomingPayloadMap['connected'];
      const samePlayer = Boolean(state.playerId) && state.playerId === payload.player_id;
      const keepResult = state.phase === 'game_over' && Boolean(state.endSnapshot) && samePlayer;
      const keepActiveView =
        samePlayer && (['waiting', 'dealing', 'bidding', 'playing'].includes(state.phase) || keepResult);
      set({
        ...(!keepActiveView
          ? { ...INITIAL_TABLE, players: [], roomCode: '', ownerId: '', selectedCards: new Set<string>() }
          : {}),
        connected: true,
        defaultTier: payload.default_tier ?? '',
        practiceTier: payload.default_tier
          ? (samePlayer && state.practiceTier) || savedTier(payload.player_id)
          : '',
        ...(!['pending', 'unknown'].includes(state.submission)
          ? ({ submission: 'idle', submissionMessage: '' } as const)
          : {}),
        cancellingMatch: false,
        roomRequest: null,
        error: '',
        phase: keepActiveView ? state.phase : 'lobby',
        playerId: payload.player_id,
        playerName: payload.player_name
      });
      break;
    }
    case MsgType.Reconnected: {
      const payload = message.payload as IncomingPayloadMap['reconnected'];
      const snapshot = state.endSnapshot;
      const samePlayer = state.playerId === payload.player_id;
      const sameEndedRound =
        snapshot &&
        payload.game_state?.phase === 'ended' &&
        snapshot.roomCode === payload.room_code &&
        (!payload.game_state.deal_id || !snapshot.roundId || snapshot.roundId === payload.game_state.deal_id);
      // The server may already have expired the room; a local snapshot remains readable.
      if (
        state.phase === 'game_over' &&
        snapshot &&
        samePlayer &&
        (sameEndedRound || (!payload.game_state && !payload.room_code))
      ) {
        set({ connected: true, playerName: payload.player_name });
        break;
      }
      if (payload.game_state) {
        const restoredTier = payload.casual ? 'casual' : payload.practice_tier;
        const game = payload.game_state;
        const sameOwnTurn =
          samePlayer &&
          !!state.playerId &&
          !!state.roomCode &&
          state.roomCode === payload.room_code &&
          !!state.roundId &&
          state.roundId === game.deal_id &&
          state.phase === 'playing' &&
          game.phase === 'playing' &&
          state.currentTurn === state.playerId &&
          game.current_turn === state.playerId &&
          !!state.turnToken &&
          state.turnToken === game.turn_token;
        set({
          connected: true,
          ownerId: '',
          playerId: payload.player_id,
          playerName: payload.player_name,
          roomCode: payload.room_code ?? '',
          ...restoreSnapshot(game, sameOwnTurn ? state.selectedCards : undefined),
          ...(restoredTier
            ? { matchMode: 'practice' as const, practiceTier: restoredTier }
            : state.defaultTier
              ? { matchMode: 'online' as const }
              : {})
        });
      } else {
        const keepWaitingPlayers = Boolean(
          samePlayer && payload.room_code && state.roomCode === payload.room_code
        );
        set({
          ...INITIAL_TABLE,
          connected: true,
          players: keepWaitingPlayers ? state.players : [],
          selectedCards: new Set(),
          ownerId: payload.room_code ? state.ownerId : '',
          playerId: payload.player_id,
          playerName: payload.player_name,
          roomCode: payload.room_code ?? '',
          phase: payload.room_code ? 'waiting' : 'lobby'
        });
      }
      break;
    }
    case MsgType.Pong: {
      const payload = message.payload as IncomingPayloadMap['pong'];
      const latency = observeClock(payload.client_timestamp, payload.server_timestamp);
      set({
        probing: false,
        latency,
        ...(state.serverDeadline && ['bidding', 'playing'].includes(state.phase)
          ? turnTiming({ turn_deadline: state.serverDeadline, server_time: state.serverTimestamp })
          : {})
      });
      break;
    }
    case MsgType.Error: {
      const payload = message.payload as IncomingPayloadMap['error'];
      if (payload.request_type === MsgType.GetStats || payload.request_type === MsgType.GetLeaderboard) break;
      if (payload.request_type === MsgType.HumansOnly || payload.request_type === MsgType.FillBots) {
        set({ error: payload.message, botChoicePending: false });
        break;
      }
      set({
        error: payload.message || '未知错误',
        roomRequest: payload.request_type === state.roomRequest ? null : state.roomRequest,
        cancellingMatch: false,
        phase: state.phase === 'matching' && !state.cancellingMatch ? 'lobby' : state.phase
      });
      break;
    }
    case MsgType.Maintenance:
    case MsgType.MaintenanceStatus:
    case MsgType.MaintenancePull:
    case MsgType.MaintenancePush:
      set({ maintenance: Boolean((message.payload as { maintenance: boolean }).maintenance) });
      break;
    default:
      return false;
  }
  return true;
};

export function isReady(state: AppState) {
  return state.connected && !state.syncing;
}

function savedTier(player: string) {
  try {
    const saved = localStorage.getItem('ddz_practice_' + player);
    if (saved && /^L[0-6]$/.test(saved)) return saved;
  } catch {
    // Storage is optional in private browsing.
  }
  return 'casual';
}
