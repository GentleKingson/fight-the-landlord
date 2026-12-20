import './resetStore';
import { expect, it } from 'vitest';
import { MsgType } from '../src/protocol/types';
import { cardKey } from '../src/shared/cards/cardModel';
import { isReady, useAppStore } from '../src/stores/appStore';

it('clears an in-flight match cancellation on disconnect and ignores its late acknowledgement', () => {
  useAppStore.setState({ connected: true, phase: 'matching', cancellingMatch: true, probing: true });
  const { setConnected, handleMessage } = useAppStore.getState();
  setConnected(false);
  expect(useAppStore.getState()).toMatchObject({ phase: 'lobby', cancellingMatch: false, probing: false });
  expect(isReady(useAppStore.getState())).toBe(false);

  handleMessage({ type: MsgType.Connected, payload: { player_id: 'me', player_name: '青竹' } });
  handleMessage({ type: MsgType.RoomJoined, payload: { room_code: '836219', players: [] } });
  handleMessage({ type: MsgType.MatchCanceled, payload: {} });
  expect(isReady(useAppStore.getState())).toBe(true);
  expect(useAppStore.getState()).toMatchObject({ phase: 'waiting', roomCode: '836219' });
});

it('clears a pending ready request when the departing host hands over the room', () => {
  const { handleMessage } = useAppStore.getState();
  useAppStore.setState({ playerId: 'me' });
  handleMessage({
    type: MsgType.RoomJoined,
    payload: {
      room_code: '836219',
      owner_id: 'host',
      players: [
        { id: 'host', seat: 0 },
        { id: 'me', seat: 1, ready: true }
      ]
    }
  });
  useAppStore.setState({ roomRequest: MsgType.CancelReady });
  handleMessage({ type: MsgType.PlayerLeft, payload: { player_id: 'host' } });
  expect(useAppStore.getState()).toMatchObject({
    ownerId: 'me',
    roomRequest: null,
    players: [{ id: 'me', ready: false }]
  });
});

it('ignores a repeated deal without restarting the animation and ends it on the bid turn', () => {
  const { handleMessage } = useAppStore.getState();
  const payload = { deal_id: 'r1', deal_start_at: 1000, deal_end_at: 4000, server_time: 1200 };
  handleMessage({ type: MsgType.DealCards, payload });
  const dealing = useAppStore.getState();
  expect(dealing).toMatchObject({ phase: 'dealing', deal: { id: 'r1' } });
  handleMessage({ type: MsgType.DealCards, payload: { ...payload, server_time: 2500 } });
  expect(useAppStore.getState()).toBe(dealing);
  handleMessage({ type: MsgType.BidTurn, payload: { player_id: 'me', bid_token: 'bid1' } });
  expect(useAppStore.getState()).toMatchObject({ phase: 'bidding', deal: null, bidToken: 'bid1' });
});

it('restores selection only for the same turn and cards still held after reconnect', () => {
  const { handleMessage, setSelection } = useAppStore.getState();
  const card = { rank: 8, suit: 1, color: 1 };
  const reconnect = (token: string) =>
    handleMessage({
      type: MsgType.Reconnected,
      payload: {
        player_id: 'me',
        room_code: '836219',
        game_state: { phase: 'playing', deal_id: 'r1', current_turn: 'me', turn_token: token, hand: [card] }
      }
    });
  reconnect('turn1');
  setSelection([cardKey(card), cardKey({ ...card, rank: 9 })]);
  reconnect('turn1');
  expect(useAppStore.getState().selectedCards).toEqual(new Set([cardKey(card)]));
  reconnect('turn2');
  expect(useAppStore.getState().selectedCards.size).toBe(0);
});
