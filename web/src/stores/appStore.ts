import type { AppState, DealStage, TableSlice, SeatAction, TableAction } from './types';
import { create } from 'zustand';
import {
  MsgType,
  type DealTiming,
  type GameStateDto,
  type IncomingPayloadMap,
  type PlayerInfo,
  type RoomListItem,
  type StatsResultPayload
} from '../protocol/types';
import { cardKey, deductCounter, initialCounter, sortCards } from '../shared/cards/cardModel';
import { observeClock, serverNow, turnTiming } from '../transport/clock';
import { captureEndSnapshot, END_REVEAL_DURATION_MS } from './endGame';
import type { GameSocket } from '../transport/wsClient';

export function isReady(state: AppState) {
  return state.connected && !state.syncing;
}

export function sendMatch(socket: GameSocket, mode: 'online' | 'practice') {
  if (mode === 'online') return socket.send(MsgType.QuickMatch);
  const { defaultTier, practiceTier } = useAppStore.getState();
  if (defaultTier && practiceTier === 'casual') return socket.send(MsgType.PracticeMatch, { casual: true });
  return defaultTier
    ? socket.send(MsgType.PracticeMatch, { tier: practiceTier || defaultTier })
    : socket.send(MsgType.PracticeMatch);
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

export function selectPracticeTier(tier: string) {
  const player = useAppStore.getState().playerId;
  useAppStore.setState({ practiceTier: tier });
  try {
    localStorage.setItem('ddz_practice_' + player, tier);
  } catch {
    // The in-memory selection remains usable.
  }
}

const MATCH_MODE_STORAGE_KEY = 'ddz_match_mode';

const INITIAL_TABLE: TableSlice = {
  roundId: '',
  endSnapshot: null,
  endView: 'reveal',
  revealDeadline: null,
  deal: null,
  bidToken: '',
  turnToken: '',
  hand: [],
  bottomCards: [],
  bottomCardsRevealed: false,
  currentTurn: '',
  lastPlayed: [],
  lastPlayedBy: '',
  lastPlayedName: '',
  lastHandType: '',
  mustPlay: false,
  canBeat: false,
  baseScore: 0,
  multiplier: 0,
  isGrabTurn: false,
  turnPaused: false,
  timeout: 0,
  timerStart: 0,
  serverDeadline: 0,
  serverTimestamp: 0,
  cardCounter: {},
  recentActions: [],
  seatActions: {}
};

/** Global Zustand store managing lobby, connection, and game table state. */
export const useAppStore = create<AppState>((set, get) => ({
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
  phase: 'connecting',
  roomRequest: null,
  defaultTier: '',
  practiceTier: '',
  matchMode: loadMatchMode(),
  cancellingMatch: false,
  roomCode: '',
  ownerId: '',
  players: [],
  onlineCount: 0,
  lobbyPanel: 'home',
  roomCodeInput: '',
  stats: null,
  leaderboard: { total: [], daily: [], weekly: [] },
  roomList: [],
  ...INITIAL_TABLE,
  selectedCards: new Set<string>(),
  drawer: 'none',
  tableMessage: '',

  setConnected: (connected) => {
    set({
      connected,
      ...(!connected ? { syncing: false, probing: false, latency: 0, cancellingMatch: false, roomRequest: null } : {}),
      ...(!connected && get().phase === 'matching' ? { phase: 'lobby' as const } : {})
    });
  },
  setError: (error) => {
    set({ error });
  },
  setLobbyPanel: (lobbyPanel) => {
    set({ lobbyPanel });
  },
  setRoomCodeInput: (roomCodeInput) => {
    set({ roomCodeInput });
  },
  setDrawer: (drawer) => {
    set({ drawer });
  },
  toggleCard: (key) => {
    const selectedCards = new Set(get().selectedCards);
    if (selectedCards.has(key)) {
      selectedCards.delete(key);
    } else {
      selectedCards.add(key);
    }
    set({ selectedCards, tableMessage: '' });
  },
  setSelection: (keys) => {
    set({ selectedCards: new Set(keys), tableMessage: '' });
  },
  clearSelection: () => {
    set({ selectedCards: new Set(), tableMessage: '' });
  },
  leaveLocalRoom: () => {
    set({
      roomCode: '',
      ownerId: '',
      roomRequest: null,
      players: [],
      phase: 'lobby',
      ...INITIAL_TABLE,
      selectedCards: new Set(),
      tableMessage: '',
      ...(!['pending', 'unknown'].includes(get().submission)
        ? ({ submission: 'idle', submissionMessage: '' } as const)
        : {})
    });
  },
  showSettlement: () => {
    if (get().phase === 'game_over' && get().endSnapshot) {
      set({ endView: 'result', revealDeadline: null });
    }
  },
  reviewEndTable: () => {
    if (get().phase === 'game_over' && get().endSnapshot) {
      set({ endView: 'review', revealDeadline: null });
    }
  },
  handleMessage: (message) => {
    const state = get();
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
          practiceTier: payload.default_tier ? (samePlayer && state.practiceTier) || savedTier(payload.player_id) : '',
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
          (!payload.game_state.deal_id ||
            !snapshot.roundId ||
            snapshot.roundId === payload.game_state.deal_id);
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
            samePlayer && !!state.playerId &&
            !!state.roomCode && state.roomCode === payload.room_code &&
            !!state.roundId && state.roundId === game.deal_id &&
            state.phase === 'playing' && game.phase === 'playing' &&
            state.currentTurn === state.playerId && game.current_turn === state.playerId &&
            !!state.turnToken && state.turnToken === game.turn_token;
          set({
            connected: true,
            ownerId: '',
            playerId: payload.player_id,
            playerName: payload.player_name,
            roomCode: payload.room_code ?? '',
            ...restoreSnapshot(game, sameOwnTurn ? state.selectedCards : undefined),
            ...(restoredTier
              ? { matchMode: 'practice' as const, practiceTier: restoredTier }
              : state.defaultTier ? { matchMode: 'online' as const } : {})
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
        set({
          error: payload.message || '未知错误',
          roomRequest: payload.request_type === state.roomRequest ? null : state.roomRequest,
          cancellingMatch: false,
          phase: state.phase === 'matching' && !state.cancellingMatch ? 'lobby' : state.phase
        });
        break;
      }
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
          get().leaveLocalRoom();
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
      case MsgType.MatchCanceled:
        if (state.phase === 'matching') {
          set({ phase: 'lobby', cancellingMatch: false });
        }
        break;
      case MsgType.MatchFound:
        set({ phase: 'waiting', cancellingMatch: false });
        break;
      case MsgType.GameStart: {
        const payload = message.payload as IncomingPayloadMap['game_start'];
        set({
          ...INITIAL_TABLE,
          ownerId: '',
          roomRequest: null,
          players: normalizeGamePlayers(payload.players ?? [], state.playerId),
          phase: 'dealing',
          selectedCards: new Set()
        });
        break;
      }
      case MsgType.DealCards: {
        const payload = message.payload as IncomingPayloadMap['deal_cards'];
        const hand = sortCards(payload.cards ?? []);
        const deal = restoreDeal(payload, true);
        if (deal && state.deal?.id === deal.id) break;
        set({
          ...(deal
            ? {
                ...INITIAL_TABLE,
                deal,
                phase: 'dealing' as const,
                selectedCards: new Set<string>(),
                tableMessage: ''
              }
            : {}),
          // The landlord's hand refresh omits deal_id, which protobuf decodes as ''.
          roundId: payload.deal_id || state.roundId,
          baseScore: payload.base_score ?? 0,
          multiplier: payload.multiplier ?? 0,
          hand,
          bottomCards: payload.bottom_cards ?? [],
          bottomCardsRevealed: hand.length === 20 && state.bottomCardsRevealed,
          seatActions: {},
          selectedCards: new Set(),
          recentActions: hand.length === 17 ? [] : state.recentActions,
          players: syncDealtCounts(
            deal
              ? state.players.map((player) => ({ ...player, is_landlord: false, cards_count: 17 }))
              : state.players,
            state.playerId,
            hand.length
          ),
          cardCounter: initialCounter(hand)
        });
        break;
      }
      case MsgType.BidTurn: {
        const payload = message.payload as IncomingPayloadMap['bid_turn'];
        set({
          deal: null,
          bidToken: payload.bid_token ?? '',
          phase: 'bidding',
          currentTurn: payload.player_id,
          isGrabTurn: payload.is_grab,
          multiplier: payload.multiplier,
          turnPaused: Boolean(payload.server_time && !payload.turn_deadline && !payload.timeout),
          ...turnTiming(payload),
          tableMessage: ''
        });
        break;
      }
      case MsgType.BidResult: {
        const payload = message.payload as IncomingPayloadMap['bid_result'];
        const label = bidLabel(payload.bid, payload.is_grab);
        const seatAction: SeatAction = {
          type: 'bid',
          player_id: payload.player_id,
          player_name: payload.player_name,
          label
        };
        set({
          seatActions: setSeatAction(state.seatActions, seatAction),
          multiplier: payload.multiplier,
          recentActions: pushAction(state.recentActions, seatAction)
        });
        break;
      }
      case MsgType.Landlord: {
        const payload = message.payload as IncomingPayloadMap['landlord'];
        const isMe = payload.player_id === state.playerId;
        const nextHand = isMe ? sortCards([...state.hand, ...(payload.bottom_cards ?? [])]) : state.hand;
        set({
          players: syncLandlordCounts(state.players, state.playerId, payload.player_id, nextHand.length),
          bottomCards: payload.bottom_cards ?? [],
          bottomCardsRevealed: true,
          multiplier: payload.multiplier,
          hand: nextHand,
          seatActions: {},
          recentActions: pushAction(state.recentActions, {
            type: 'system',
            label: `${payload.player_name} 成为地主`
          })
        });
        break;
      }
      case MsgType.PlayTurn: {
        const payload = message.payload as IncomingPayloadMap['play_turn'];
        set({
          deal: null,
          bidToken: '',
          turnToken: payload.turn_token ?? '',
          phase: 'playing',
          currentTurn: payload.player_id,
          mustPlay: payload.must_play,
          canBeat: payload.can_beat,
          turnPaused: Boolean(payload.server_time && !payload.turn_deadline && !payload.timeout),
          ...turnTiming(payload),
          tableMessage: ''
        });
        break;
      }
      case MsgType.CardPlayed: {
        const payload = message.payload as IncomingPayloadMap['card_played'];
        const playedKeys = new Set((payload.cards ?? []).map((card) => cardKey(card)));
        const isMe = payload.player_id === state.playerId;
        const action: SeatAction = {
          type: 'play',
          player_id: payload.player_id,
          player_name: payload.player_name,
          cards: payload.cards ?? [],
          hand_type: payload.hand_type
        };
        set({
          multiplier: payload.multiplier ?? 0,
          lastPlayed: payload.cards ?? [],
          lastPlayedBy: payload.player_id,
          lastPlayedName: payload.player_name,
          lastHandType: payload.hand_type,
          hand: isMe ? state.hand.filter((card) => !playedKeys.has(cardKey(card))) : state.hand,
          players: state.players.map((player) =>
            player.id === payload.player_id ? { ...player, cards_count: payload.cards_left } : player
          ),
          cardCounter:
            isMe || !Object.keys(state.cardCounter).length
              ? state.cardCounter
              : deductCounter(state.cardCounter, payload.cards ?? []),
          recentActions: pushAction(state.recentActions, action),
          seatActions: setSeatAction(state.mustPlay ? {} : state.seatActions, action),
          selectedCards: new Set(
            state.hand
              .filter(
                (card) => state.selectedCards.has(cardKey(card)) && (!isMe || !playedKeys.has(cardKey(card)))
              )
              .map((card) => cardKey(card))
          ),
          tableMessage: ''
        });
        break;
      }
      case MsgType.PlayerPass: {
        const payload = message.payload as IncomingPayloadMap['player_pass'];
        const action: SeatAction = {
          type: 'pass',
          player_id: payload.player_id,
          player_name: payload.player_name,
          label: '不出'
        };
        set({
          ...(payload.player_id === state.playerId ? { selectedCards: new Set<string>() } : {}),
          recentActions: pushAction(state.recentActions, action),
          seatActions: setSeatAction(state.seatActions, action)
        });
        break;
      }
      case MsgType.GameOver: {
        if (!['dealing', 'bidding', 'playing', 'game_over'].includes(state.phase)) break;
        // A replay must not restart the reveal or interrupt review.
        if (state.endSnapshot) break;
        const payload = message.payload as IncomingPayloadMap['game_over'];
        const endSnapshot = captureEndSnapshot(state, payload);
        set({
          deal: null,
          bidToken: '',
          turnToken: '',
          phase: 'game_over',
          drawer: 'none',
          endSnapshot,
          endView: 'reveal',
          revealDeadline: Date.now() + END_REVEAL_DURATION_MS,
          currentTurn: '',
          turnPaused: false,
          timeout: 0,
          timerStart: 0,
          mustPlay: false,
          canBeat: false,
          selectedCards: new Set(),
          tableMessage: ''
        });
        break;
      }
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
      case MsgType.Maintenance:
      case MsgType.MaintenanceStatus:
      case MsgType.MaintenancePull:
      case MsgType.MaintenancePush:
        set({ maintenance: Boolean((message.payload as { maintenance: boolean }).maintenance) });
        break;
      default:
        break;
    }
  }
}));

/** Loads the persisted match mode preference from sessionStorage. */
export function loadMatchMode(): 'practice' | 'online' {
  try {
    return sessionStorage.getItem(MATCH_MODE_STORAGE_KEY) === 'practice' ? 'practice' : 'online';
  } catch {
    // Storage may be disabled in restricted browsing contexts.
    return 'online';
  }
}

useAppStore.subscribe((state, previous) => {
  if (state.matchMode !== previous.matchMode) {
    try {
      sessionStorage.setItem(MATCH_MODE_STORAGE_KEY, state.matchMode);
    } catch {
      // Storage may be disabled.
    }
  }
});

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

function normalizeGamePlayers(
  players: PlayerInfo[],
  currentPlayerId: string,
  currentHandCount = 17
): PlayerInfo[] {
  return players
    .map((player) => ({
      ...player,
      online: true,
      cards_count: player.cards_count || (player.id === currentPlayerId ? currentHandCount : 17)
    }))
    .sort((a, b) => a.seat - b.seat);
}

function syncDealtCounts(players: PlayerInfo[], currentPlayerId: string, handCount: number): PlayerInfo[] {
  return players.map((player) => ({
    ...player,
    cards_count: player.id === currentPlayerId ? handCount : player.cards_count || 17
  }));
}

function syncLandlordCounts(
  players: PlayerInfo[],
  currentPlayerId: string,
  landlordId: string,
  currentHandCount: number
): PlayerInfo[] {
  return players.map((player) => {
    const isLandlord = player.id === landlordId;
    const fallbackCount = isLandlord ? 20 : 17;
    return {
      ...player,
      is_landlord: isLandlord,
      cards_count: player.id === currentPlayerId ? currentHandCount : fallbackCount
    };
  });
}

function bidLabel(bid: boolean, isGrab: boolean): string {
  return bid ? (isGrab ? '抢地主' : '叫地主') : isGrab ? '不抢' : '不叫';
}

function restoreSnapshot(dto: GameStateDto, selection?: ReadonlySet<string>): Partial<AppState> {
  const isPlaying = dto.phase === 'playing' || dto.phase === 'ended';
  const hasLandlord = (dto.players ?? []).some((player) => player.is_landlord);
  const hand = sortCards(dto.hand ?? []);
  const bids = dto.bid_history ?? [];
  let seatActions: Record<string, SeatAction> =
    dto.last_played?.length && dto.last_player_id
      ? { [dto.last_player_id]: { type: 'play', player_id: dto.last_player_id, cards: dto.last_played } }
      : {};
  if (dto.phase === 'bidding') {
    for (const entry of bids) {
      seatActions = setSeatAction(seatActions, {
        type: 'bid',
        player_id: entry.player_id,
        player_name: entry.player_name,
        label: bidLabel(entry.bid, entry.is_grab)
      });
    }
  }
  const plays = dto.public_plays ?? [];
  for (const play of plays) {
    if (play.new_trick) {
      seatActions = {};
    }
    seatActions = setSeatAction(seatActions, { ...play, label: play.type === 'pass' ? '不出' : undefined });
  }
  const bidActions: TableAction[] = bids.map((entry) => ({
    type: 'bid',
    player_id: entry.player_id,
    player_name: entry.player_name,
    label: bidLabel(entry.bid, entry.is_grab)
  }));
  const playActions: TableAction[] = plays.map((play) => ({
    ...play,
    label: play.type === 'pass' ? '不出' : undefined
  }));
  // Current hand + every public play reconstructs all cards no longer held by opponents.
  const cardCounter = deductCounter(
    initialCounter(hand),
    plays.flatMap((play) => play.cards ?? [])
  );
  return {
    ...INITIAL_TABLE,
    roundId: dto.deal_id ?? '',
    baseScore: dto.base_score ?? 0,
    multiplier: dto.multiplier ?? 0,
    isGrabTurn: dto.phase === 'bidding' && bids.some((entry) => entry.bid),
    turnPaused: Boolean(dto.turn_paused),
    ...turnTiming({ ...dto, timeout: 0, turn_deadline: dto.turn_paused ? 0 : dto.turn_deadline }),
    deal: dto.phase === 'dealing' ? restoreDeal(dto) : null,
    selectedCards: new Set(hand.map(cardKey).filter((key) => selection?.has(key))),
    phase:
      dto.phase === 'dealing'
        ? 'dealing'
        : dto.phase === 'bidding'
          ? 'bidding'
          : dto.phase === 'playing'
            ? 'playing'
            : dto.phase === 'ended'
              ? 'game_over'
              : 'lobby',
    players: [...(dto.players ?? [])].sort((a, b) => a.seat - b.seat),
    hand,
    bottomCards: dto.bottom_cards ?? [],
    bottomCardsRevealed: isPlaying || hasLandlord,
    currentTurn: dto.current_turn ?? '',
    turnToken: dto.turn_token ?? '',
    lastPlayed: dto.last_played ?? [],
    lastPlayedBy: dto.last_player_id ?? '',
    lastPlayedName: dto.last_played?.length
      ? (dto.players?.find((player) => player.id === dto.last_player_id)?.name ?? '')
      : '',
    lastHandType: dto.last_hand_type ?? '',
    seatActions,
    mustPlay: dto.must_play,
    canBeat: dto.can_beat,
    cardCounter: dto.public_plays !== undefined || !isPlaying ? cardCounter : {},
    recentActions: [...bidActions, ...playActions].slice(-10)
  };
}

/**
 * Translates server deal timing to local timestamps once on receipt so
 * wall-clock differences do not restart deals.
 */
export function restoreDeal(timing: DealTiming, fresh = false): DealStage | null {
  if (!timing.deal_id || !timing.deal_start_at || !timing.deal_end_at || !timing.server_time) {
    return null;
  }
  const now = Date.now();
  const offset = now - serverNow(timing.server_time, now);
  const endAt = timing.deal_end_at + offset;
  const startAt = timing.deal_start_at + offset;
  // Seek like a reconnect rather than racing through a whole hand at over 1.5×.
  const compress = fresh && endAt - now >= (endAt - startAt) / 1.5;
  return { id: timing.deal_id, startAt: compress ? Math.max(startAt, now) : startAt, endAt };
}

function pushAction(actions: TableAction[], action: TableAction): TableAction[] {
  return [...actions, action].slice(-10);
}

function setSeatAction(actions: Record<string, SeatAction>, action: SeatAction): Record<string, SeatAction> {
  return { ...actions, [action.player_id]: action };
}
