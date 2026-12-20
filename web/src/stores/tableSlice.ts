import type { StateCreator } from 'zustand';
import type { AppState, MessageHandler, TableSlice, UiSlice, SeatAction, TableAction } from './types';
import { MsgType, type IncomingPayloadMap, type PlayerInfo } from '../protocol/types';
import { cardKey, deductCounter, initialCounter, sortCards } from '../shared/cards/cardModel';
import { turnTiming } from '../transport/clock';
import { captureEndSnapshot, END_REVEAL_DURATION_MS } from './endGame';
import { INITIAL_TABLE, bidLabel, setSeatAction } from './tableState';
import { restoreDeal } from './deal';

export const createTableSlice: StateCreator<AppState, [], [], TableSlice & UiSlice> = (set, get) => ({
  ...INITIAL_TABLE,
  selectedCards: new Set<string>(),
  drawer: 'none',
  tableMessage: '',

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
  showSettlement: () => {
    if (get().phase === 'game_over' && get().endSnapshot) {
      set({ endView: 'result', revealDeadline: null });
    }
  },
  reviewEndTable: () => {
    if (get().phase === 'game_over' && get().endSnapshot) {
      set({ endView: 'review', revealDeadline: null });
    }
  }
});

export const handleTableMessage: MessageHandler = (message, state, set) => {
  switch (message.type) {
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
    default:
      return false;
  }
  return true;
};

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

function pushAction(actions: TableAction[], action: TableAction): TableAction[] {
  return [...actions, action].slice(-10);
}
