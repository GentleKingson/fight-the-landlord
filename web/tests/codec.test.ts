import { describe, expect, it } from 'vitest';
import { decodeMessage, encodeMessage } from '../src/protocol/codec';
import { MsgType } from '../src/protocol/types';
import frames from '../../testdata/protocol-frames.json';

interface DecodedBotPlayer {
  is_bot: boolean;
}

interface DecodedBotPayload {
  players: DecodedBotPlayer[];
  game_state: { players: DecodedBotPlayer[] };
}

describe('protocol codec', () => {
  it.each(frames)('preserves the cross-language $type frame', ({ type, payload, frame }) => {
    const bytes = Uint8Array.from(atob(frame), (char) => char.charCodeAt(0));
    if (type === MsgType.PracticeMatch) {
      expect(Array.from(encodeMessage(type, payload))).toEqual(Array.from(bytes));
    }
    expect(decodeMessage(bytes)).toMatchObject({ type, payload });
  });

  it.each([
    [MsgType.DealCards, { base_score: 3, multiplier: 1 }],
    [MsgType.Reconnected, { game_state: { base_score: 3, multiplier: 4 } }],
    [MsgType.CardPlayed, { multiplier: 8 }],
    [MsgType.GameOver, {
      base_score: 3, bid_multiplier: 4, bomb_count: 2, rocket_count: 1,
      spring_type: 'spring', multiplier: 64, ranked: true,
    }],
  ] as const)('round trips scoring fields in %s', (type, payload) => {
    expect(decodeMessage(encodeMessage(type, payload))).toMatchObject({ type, payload });
  });

  it('applies proto3 scoring defaults to older messages', () => {
    expect(decodeMessage(encodeMessage(MsgType.DealCards)).payload).toMatchObject({ base_score: 0, multiplier: 0 });
    expect(decodeMessage(encodeMessage(MsgType.CardPlayed)).payload).toMatchObject({ multiplier: 0 });
    expect(decodeMessage(encodeMessage(MsgType.Reconnected, { game_state: {} })).payload)
      .toMatchObject({ game_state: { base_score: 0 } });
    expect(decodeMessage(encodeMessage(MsgType.GameOver)).payload).toMatchObject({
      base_score: 0, bid_multiplier: 0, bomb_count: 0, rocket_count: 0, ranked: false,
      spring_type: '', multiplier: 0,
    });
  });

  it.each([MsgType.GameStart, MsgType.Reconnected])('preserves explicit bot identity in %s messages', (type) => {
    const players = [
      { id: 'human', name: '🤖不是机器人', is_bot: false },
      { id: 'bot', name: '小王', is_bot: true },
    ];
    const payload = type === MsgType.GameStart ? { players } : { game_state: { players } };
    const decoded = decodeMessage(encodeMessage(type, payload));
    const result = decoded.payload as DecodedBotPayload;
    const actual = type === MsgType.GameStart ? result.players : result.game_state.players;
    expect(actual.map((player) => player.is_bot)).toEqual([false, true]);
  });

  it('round trips room join payloads', () => {
    const decoded = decodeMessage(encodeMessage(MsgType.JoinRoom, { room_code: '123456' }));
    expect(decoded.type).toBe(MsgType.JoinRoom);
    expect(decoded.payload).toEqual({ room_code: '123456' });
  });

  it('round trips start_game and owner_id room payloads', () => {
    const startDecoded = decodeMessage(encodeMessage(MsgType.StartGame));
    expect(startDecoded).toEqual({ type: MsgType.StartGame, payload: {} });

    const created = decodeMessage(encodeMessage(MsgType.RoomCreated, {
      room_code: '836219',
      owner_id: 'p1',
      player: { id: 'p1', name: '青竹', seat: 0, online: true }
    }));
    expect(created.type).toBe(MsgType.RoomCreated);
    expect(created.payload).toMatchObject({ room_code: '836219', owner_id: 'p1' });

    const joined = decodeMessage(encodeMessage(MsgType.RoomJoined, {
      room_code: '836219',
      owner_id: 'p1',
      player: { id: 'p2', name: '山月', seat: 1, online: true },
      players: [
        { id: 'p1', name: '青竹', seat: 0, online: true },
        { id: 'p2', name: '山月', seat: 1, online: true }
      ]
    }));
    expect(joined.type).toBe(MsgType.RoomJoined);
    expect(joined.payload).toMatchObject({ room_code: '836219', owner_id: 'p1' });

    const left = decodeMessage(encodeMessage(MsgType.PlayerLeft, {
      player_id: 'p1',
      player_name: '青竹',
      owner_id: 'p2'
    }));
    expect(left.type).toBe(MsgType.PlayerLeft);
    expect(left.payload).toEqual({ player_id: 'p1', player_name: '青竹', owner_id: 'p2' });
  });

  it('round trips play cards payloads', () => {
    const decoded = decodeMessage(encodeMessage(MsgType.PlayCards, {
      turn_token: 'round-turn',
      cards: [
        { suit: 1, rank: 14, color: 1 },
        { suit: 3, rank: 14, color: 1 }
      ]
    }));
    expect(decoded.type).toBe(MsgType.PlayCards);
    expect(decoded.payload).toEqual({
      turn_token: 'round-turn',
      cards: [
        { suit: 1, rank: 14, color: 1 },
        { suit: 3, rank: 14, color: 1 }
      ]
    });
  });

  it('decodes maintenance aliases using Go protocol names', () => {
    const decoded = decodeMessage(encodeMessage(MsgType.MaintenancePush, { maintenance: true }));
    expect(decoded.type).toBe(MsgType.MaintenancePush);
    expect(decoded.payload).toEqual({ maintenance: true });
  });

  it('preserves turn tokens on pass requests', () => {
    const decoded = decodeMessage(encodeMessage(MsgType.Pass, { turn_token: 'saved-turn' }));
    expect(decoded.type).toBe(MsgType.Pass);
    expect(decoded.payload).toMatchObject({ turn_token: 'saved-turn' });
  });

  it.each([1, 16])('treats retired request number %s as unknown', (type) => {
    const decoded = decodeMessage(new Uint8Array([8, type]));
    expect(decoded.type).toBe('unknown');
  });

  it('preserves proto3 default values and 64-bit numeric fields with static codecs', () => {
    const zeroOnline = decodeMessage(encodeMessage(MsgType.OnlineCount, { count: 0 }));
    expect(zeroOnline).toEqual({ type: MsgType.OnlineCount, payload: { count: 0 } });

    const ts = 1_794_481_363_471;
    const pong = decodeMessage(encodeMessage(MsgType.Pong, { client_timestamp: ts - 25, server_timestamp: ts }));
    expect(pong).toEqual({
      type: MsgType.Pong,
      payload: { client_timestamp: ts - 25, server_timestamp: ts }
    });
  });
});
