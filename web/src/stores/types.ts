import type { StoreApi } from 'zustand';
import type {
  CardInfo,
  IncomingMessage,
  LeaderboardEntry,
  PlayerInfo,
  RoomListItem,
  StatsResultPayload
} from '../protocol/types';
import type { EndSnapshot, EndView } from './endGame';
export type Phase =
  'connecting' | 'lobby' | 'matching' | 'waiting' | 'dealing' | 'bidding' | 'playing' | 'game_over';
export type LobbyPanel = 'home' | 'leaderboard' | 'stats' | 'rules';
export type LeaderboardPeriod = 'total' | 'daily' | 'weekly';
export type UtilityDrawer = 'none' | 'counter' | 'history' | 'rules';

export interface ConnectionSlice {
  submission: 'idle' | 'pending' | 'unknown' | 'confirmed' | 'rejected';
  submissionMessage: string;
  connected: boolean;
  syncing: boolean;
  probing: boolean;
  sessionReplaced: boolean;
  playerId: string;
  playerName: string;
  latency: number;
  error: string;
  maintenance: boolean;
  setConnected: (connected: boolean) => void;
  setError: (error: string) => void;
}

export interface LobbySlice {
  roomRequest: 'create_room' | 'join_room' | 'ready' | 'cancel_ready' | 'start_game' | null;
  cancellingMatch: boolean;
  botFill: null | 'humans_only' | number;
  botChoicePending: boolean;
  defaultTier: string;
  practiceTier: string;
  matchMode: 'practice' | 'online';
  phase: Phase;
  roomCode: string;
  ownerId: string;
  players: PlayerInfo[];
  onlineCount: number;
  lobbyPanel: LobbyPanel;
  roomCodeInput: string;
  stats: StatsResultPayload | null;
  leaderboard: Record<LeaderboardPeriod, LeaderboardEntry[]>;
  roomList: RoomListItem[];
  setLobbyPanel: (panel: LobbyPanel) => void;
  setRoomCodeInput: (value: string) => void;
  leaveLocalRoom: (nextPhase?: 'lobby' | 'matching') => void;
}

/** Local wall-clock window for an active card-dealing animation. */
export interface DealStage {
  id: string;
  startAt: number;
  endAt: number;
}

export interface TableSlice {
  roundId: string;
  endSnapshot: EndSnapshot | null;
  endView: EndView;
  revealDeadline: number | null;
  deal: DealStage | null;
  bidToken: string;
  turnToken: string;
  hand: CardInfo[];
  bottomCards: CardInfo[];
  bottomCardsRevealed: boolean;
  currentTurn: string;
  lastPlayed: CardInfo[];
  lastPlayedBy: string;
  lastPlayedName: string;
  lastHandType: string;
  mustPlay: boolean;
  canBeat: boolean;
  baseScore: number;
  multiplier: number;
  isGrabTurn: boolean;
  turnPaused: boolean;
  timeout: number;
  timerStart: number;
  serverDeadline: number;
  serverTimestamp: number;
  cardCounter: Record<number, number>;
  recentActions: TableAction[];
  seatActions: Record<string, SeatAction>;
}

export interface UiSlice {
  selectedCards: Set<string>;
  drawer: UtilityDrawer;
  tableMessage: string;
  setDrawer: (drawer: UtilityDrawer) => void;
  toggleCard: (key: string) => void;
  setSelection: (keys: string[]) => void;
  clearSelection: () => void;
  showSettlement: () => void;
  reviewEndTable: () => void;
}

/** Recent play, pass, bid, or system event recorded in the table history drawer. */
export interface TableAction {
  type: 'play' | 'pass' | 'bid' | 'system';
  player_id?: string;
  player_name?: string;
  cards?: CardInfo[];
  hand_type?: string;
  label?: string;
}

/** Most recent action displayed next to a player's seat on the table. */
export interface SeatAction {
  type: 'play' | 'pass' | 'bid';
  player_id: string;
  player_name?: string;
  cards?: CardInfo[];
  hand_type?: string;
  label?: string;
}

/** Combined application state and store actions. */
export type AppState = ConnectionSlice &
  LobbySlice &
  TableSlice &
  UiSlice & {
    handleMessage: (message: IncomingMessage) => void;
  };

export type MessageHandler = (
  message: IncomingMessage,
  state: AppState,
  set: StoreApi<AppState>['setState']
) => boolean;
