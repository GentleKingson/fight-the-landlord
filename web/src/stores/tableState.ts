import type { AppState, TableSlice, SeatAction, TableAction } from './types';
import type { GameStateDto } from '../protocol/types';
import { cardKey, deductCounter, initialCounter, sortCards } from '../shared/cards/cardModel';
import { turnTiming } from '../transport/clock';
import { restoreDeal } from './deal';

export const INITIAL_TABLE: TableSlice = {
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

export function bidLabel(bid: boolean, isGrab: boolean): string {
  return bid ? (isGrab ? '抢地主' : '叫地主') : isGrab ? '不抢' : '不叫';
}

export function restoreSnapshot(dto: GameStateDto, selection?: ReadonlySet<string>): Partial<AppState> {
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

export function setSeatAction(
  actions: Record<string, SeatAction>,
  action: SeatAction
): Record<string, SeatAction> {
  return { ...actions, [action.player_id]: action };
}
