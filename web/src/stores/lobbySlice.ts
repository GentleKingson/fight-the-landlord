import type { StateCreator } from 'zustand';
import type { AppState, MessageHandler, LobbySlice } from './types';
import {
  MsgType,
  type IncomingPayloadMap,
  type PlayerInfo,
  type RoomListItem,
  type StatsResultPayload
} from '../protocol/types';
import { INITIAL_TABLE } from './tableState';
import { turnTiming } from '../transport/clock';

export const MATCH_MODE_STORAGE_KEY = 'ddz_match_mode';

export const createLobbySlice: StateCreator<AppState, [], [], LobbySlice> = (set, get) => ({
  phase: 'connecting',
  roomRequest: null,
  defaultTier: '',
  practiceTier: '',
  matchMode: loadMatchMode(),
  cancellingMatch: false,
  botFill: null,
  botChoicePending: false,
  roomCode: '',
  ownerId: '',
  players: [],
  onlineCount: 0,
  lobbyPanel: 'home',
  roomCodeInput: '',
  stats: null,
  leaderboard: { total: [], daily: [], weekly: [] },
  roomList: [],

  setLobbyPanel: (lobbyPanel) => {
    set({ lobbyPanel });
  },
  setRoomCodeInput: (roomCodeInput) => {
    set({ roomCodeInput });
  },
  leaveLocalRoom: (nextPhase = 'lobby') => {
    set({
      roomCode: '',
      ownerId: '',
      roomRequest: null,
      players: [],
      phase: nextPhase,
      ...(nextPhase === 'matching' ? { error: '' } : {}),
      ...INITIAL_TABLE,
      selectedCards: new Set(),
      tableMessage: '',
      ...(!['pending', 'unknown'].includes(get().submission)
        ? ({ submission: 'idle', submissionMessage: '' } as const)
        : {})
    });
  }
});

export const handleLobbyMessage: MessageHandler = (message, state, set) => {
  switch (message.type) {
    case MsgType.OnlineCount:
      set({ onlineCount: (message.payload as { count: number }).count });
      break;
    case MsgType.RoomCreated: {
      const payload = message.payload as IncomingPayloadMap['room_created'];
      set({
        ...INITIAL_TABLE,
        roomRequest: null,
        roomCode: payload.room_code,
        ownerId: payload.owner_id || payload.player.id,
        players: [normalizeLobbyPlayer(payload.player)],
        phase: 'waiting',
        lobbyPanel: 'home'
      });
      break;
    }
    case MsgType.RoomJoined: {
      const payload = message.payload as IncomingPayloadMap['room_joined'];
      set({
        ...INITIAL_TABLE,
        roomRequest: null,
        roomCode: payload.room_code,
        ownerId: payload.owner_id ?? '',
        players: normalizeLobbyPlayers(payload.players ?? []),
        phase: 'waiting',
        lobbyPanel: 'home'
      });
      break;
    }
    case MsgType.PlayerJoined: {
      const payload = message.payload as IncomingPayloadMap['player_joined'];
      set({ players: mergePlayer(state.players, normalizeLobbyPlayer(payload.player)) });
      break;
    }
    case MsgType.PlayerLeft: {
      const payload = message.payload as IncomingPayloadMap['player_left'];
      if (state.phase === 'game_over' && state.endSnapshot) break;
      if (payload.player_id === state.playerId) {
        state.leaveLocalRoom();
      } else {
        const remaining = state.players.filter((player) => player.id !== payload.player_id);
        const nextOwnerId = payload.owner_id
          ? payload.owner_id
          : state.ownerId === payload.player_id
            ? (remaining.find((player) => !player.is_bot)?.id ?? '')
            : state.ownerId;
        const ownerChanged = Boolean(nextOwnerId && nextOwnerId !== state.ownerId);
        const resetPendingReady =
          nextOwnerId === state.playerId &&
          (state.roomRequest === MsgType.Ready || state.roomRequest === MsgType.CancelReady);
        set({
          ownerId: nextOwnerId,
          ...(resetPendingReady ? { roomRequest: null } : {}),
          players: ownerChanged
            ? remaining.map((player) => (player.id === nextOwnerId ? { ...player, ready: false } : player))
            : remaining
        });
      }
      break;
    }
    case MsgType.PlayerReady: {
      const payload = message.payload as IncomingPayloadMap['player_ready'];
      const confirmed =
        payload.player_id === state.playerId &&
        state.roomRequest === (payload.ready ? MsgType.Ready : MsgType.CancelReady);
      set({
        ...(confirmed ? { roomRequest: null } : {}),
        players: state.players.map((player) =>
          player.id === payload.player_id ? { ...player, ready: payload.ready } : player
        )
      });
      break;
    }
    case MsgType.BotFillStatus: {
      if (state.phase !== 'matching' || state.matchMode !== 'online') break;
      const { server_time, deadline } = message.payload as IncomingPayloadMap['bot_fill_status'];
      const timing = turnTiming({ server_time, turn_deadline: deadline });
      set({
        botFill: deadline ? timing.timerStart + timing.timeout * 1000 : 'humans_only',
        botChoicePending: false
      });
      break;
    }
    case MsgType.MatchCanceled:
      if (state.phase === 'matching') {
        set({ phase: 'lobby', cancellingMatch: false });
      }
      break;
    case MsgType.MatchFound:
      set({ phase: 'waiting', cancellingMatch: false });
      break;
    case MsgType.StatsResult:
      set({ stats: message.payload as StatsResultPayload });
      break;
    case MsgType.LeaderboardResult: {
      const { type, entries } = message.payload as IncomingPayloadMap['leaderboard_result'];
      if (type !== 'total' && type !== 'daily' && type !== 'weekly') break;
      set({ leaderboard: { ...state.leaderboard, [type]: entries ?? [] } });
      break;
    }
    case MsgType.RoomListResult:
      set({ roomList: (message.payload as { rooms: RoomListItem[] }).rooms ?? [] });
      break;
    case MsgType.PlayerOffline:
    case MsgType.PlayerOnline: {
      const payload = message.payload as { player_id: string };
      set({
        players: state.players.map((player) =>
          player.id === payload.player_id
            ? { ...player, online: message.type === MsgType.PlayerOnline }
            : player
        )
      });
      break;
    }
    default:
      return false;
  }
  return true;
};

/** Loads the persisted match mode preference from sessionStorage. */
export function loadMatchMode(): 'practice' | 'online' {
  try {
    return sessionStorage.getItem(MATCH_MODE_STORAGE_KEY) === 'practice' ? 'practice' : 'online';
  } catch {
    // Storage may be disabled in restricted browsing contexts.
    return 'online';
  }
}

function mergePlayer(players: PlayerInfo[], next: PlayerInfo): PlayerInfo[] {
  return players.some((player) => player.id === next.id)
    ? players.map((player) => (player.id === next.id ? next : player))
    : [...players, next].sort((a, b) => a.seat - b.seat);
}

function normalizeLobbyPlayer(player: PlayerInfo): PlayerInfo {
  return { ...player, online: player.online ?? true };
}

function normalizeLobbyPlayers(players: PlayerInfo[]): PlayerInfo[] {
  return players.map((player) => normalizeLobbyPlayer(player)).sort((a, b) => a.seat - b.seat);
}
