import { MsgType, type IncomingPayloadMap } from '../protocol/types';
import { useAppStore } from '../stores/appStore';
import { warningSeconds } from '../transport/clock';
import type { GameSocket } from '../transport/wsClient';
import { gameAudio, type GameAudio } from './gameAudio';

/**
 * Connects live socket messages and page lifecycle events to game sound effects.
 * Bound to app lifetime rather than table-render lifetime so only live socket messages speak.
 */
export function connectGameAudio(socket: GameSocket, audio: GameAudio = gameAudio): () => void {
  let warningTimer: number | undefined;
  let replayTurn: { type: string; playerId: string } | null = null;
  let replayResult = false;
  let dealt = false;
  let dealId = '';
  const endTurn = () => {
    window.clearInterval(warningTimer);
    warningTimer = undefined;
    audio.endTurn();
  };
  const stop = () => {
    endTurn();
    audio.stop();
  };
  const unsubscribe = socket.subscribe((message) => {
    const state = useAppStore.getState();
    if (message.type === MsgType.Reconnected) {
      stop();
      const snapshot = (message.payload as IncomingPayloadMap['reconnected']).game_state;
      // The server follows the snapshot with a restored turn or cached settlement.
      replayTurn =
        snapshot && ['bidding', 'playing'].includes(snapshot.phase)
          ? {
              type: snapshot.phase === 'bidding' ? MsgType.BidTurn : MsgType.PlayTurn,
              playerId: snapshot.current_turn
            }
          : null;
      replayResult = snapshot?.phase === 'ended';
      dealt = Boolean(snapshot);
      dealId = snapshot?.deal_id ?? '';
      if (snapshot?.phase === 'dealing' && state.deal && state.deal.endAt > Date.now()) {
        audio.deal(state.deal.startAt, state.deal.endAt);
      }
      return;
    }
    if (message.type === MsgType.GameStart) {
      stop();
      replayTurn = null;
      replayResult = false;
      dealt = false;
      dealId = '';
      return;
    }
    if (!state.connected || !['dealing', 'bidding', 'playing', 'game_over'].includes(state.phase)) {
      return;
    }
    switch (message.type) {
      case MsgType.DealCards: {
        const payload = message.payload as IncomingPayloadMap['deal_cards'];
        // The landlord also receives a 20-card hand after taking the bottom cards.
        if (payload.deal_id && payload.deal_id !== dealId && state.deal) {
          endTurn();
          dealId = payload.deal_id;
          audio.deal(state.deal.startAt, state.deal.endAt);
          dealt = true;
        } else if (!payload.deal_id && !dealt && payload.cards?.length === 17) {
          audio.deal();
          dealt = true;
        }
        break;
      }
      case MsgType.BidTurn:
      case MsgType.PlayTurn: {
        audio.endDeal();
        endTurn();
        const payload = message.payload as IncomingPayloadMap['play_turn'];
        const restored = replayTurn?.type === message.type && replayTurn.playerId === payload.player_id;
        replayTurn = null;
        if (
          restored ||
          payload.player_id !== state.playerId ||
          payload.timeout <= 0 ||
          document.hidden ||
          !audio.getEnabled()
        ) {
          break;
        }
        let warned = false;
        // Poll the shared corrected deadline so a later RTT sample updates audio
        // as well as the visible countdown, without repeating a warning.
        warningTimer = window.setInterval(() => {
          const current = useAppStore.getState();
          const deadline = current.timerStart + current.timeout * 1000;
          const remaining = deadline - Date.now();
          if (remaining <= 0) {
            endTurn();
            return;
          }
          if (!warned && remaining <= warningSeconds(current.latency) * 1000) {
            warned = true;
            audio.turn(true, deadline);
          }
        }, 100);
        break;
      }
      case MsgType.BidResult: {
        endTurn();
        const payload = message.payload as IncomingPayloadMap['bid_result'];
        audio.bid(payload.bid, payload.is_grab);
        break;
      }
      case MsgType.CardPlayed: {
        if (state.phase !== 'playing') break;
        endTurn();
        replayResult = false;
        const payload = message.payload as IncomingPayloadMap['card_played'];
        audio.play(payload.hand_type, payload.cards ?? [], payload.cards_left);
        break;
      }
      case MsgType.PlayerPass:
        endTurn();
        audio.pass();
        break;
      case MsgType.Landlord:
        endTurn();
        break;
      case MsgType.GameOver: {
        endTurn();
        if (replayResult) break;
        replayResult = true;
        const payload = message.payload as IncomingPayloadMap['game_over'];
        const me =
          payload.scores?.find((score) => score.player_id === state.playerId) ??
          state.players.find((player) => player.id === state.playerId);
        if (me) {
          audio.result(me.is_landlord === payload.is_landlord);
        }
        break;
      }
      default:
        break;
    }
  });
  const unsubscribeStore = useAppStore.subscribe((state, previous) => {
    if (
      !state.connected ||
      state.roomCode !== previous.roomCode ||
      !['dealing', 'bidding', 'playing', 'game_over'].includes(state.phase)
    ) {
      stop();
    }
  });
  const unsubscribeAudio = audio.subscribe(() => {
    if (!audio.getEnabled()) {
      endTurn();
    }
  });
  const onVisibility = () => {
    if (document.hidden) {
      stop();
    } else {
      audio.unlock();
    }
  };
  document.addEventListener('pointerup', audio.unlock);
  document.addEventListener('touchend', audio.unlock);
  window.addEventListener('pageshow', audio.unlock);
  document.addEventListener('keydown', audio.unlock);
  document.addEventListener('visibilitychange', onVisibility);
  window.addEventListener('pagehide', stop);
  return () => {
    unsubscribe();
    unsubscribeStore();
    unsubscribeAudio();
    document.removeEventListener('pointerup', audio.unlock);
    document.removeEventListener('touchend', audio.unlock);
    window.removeEventListener('pageshow', audio.unlock);
    document.removeEventListener('keydown', audio.unlock);
    document.removeEventListener('visibilitychange', onVisibility);
    window.removeEventListener('pagehide', stop);
    stop();
  };
}
