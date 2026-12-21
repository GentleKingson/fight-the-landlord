import type * as Wire from './proto.generated';

export const MsgType = {
  Ping: 'ping',
  CreateRoom: 'create_room',
  JoinRoom: 'join_room',
  LeaveRoom: 'leave_room',
  QuickMatch: 'quick_match',
  CancelMatch: 'cancel_match',
  HumansOnly: 'humans_only',
  FillBots: 'fill_bots',
  BotFillStatus: 'bot_fill_status',
  MatchCanceled: 'match_canceled',
  PracticeMatch: 'practice_match',
  Ready: 'ready',
  CancelReady: 'cancel_ready',
  StartGame: 'start_game',
  Bid: 'bid',
  PlayCards: 'play_cards',
  Pass: 'pass',
  GetStats: 'get_stats',
  GetLeaderboard: 'get_leaderboard',
  GetRoomList: 'get_room_list',
  GetOnlineCount: 'get_online_count',
  GetMaintenanceStatus: 'get_maintenance_status',
  Connected: 'connected',
  Reconnected: 'reconnected',
  Pong: 'pong',
  PlayerOffline: 'player_offline',
  PlayerOnline: 'player_online',
  OnlineCount: 'online_count',
  RoomCreated: 'room_created',
  RoomJoined: 'room_joined',
  PlayerJoined: 'player_joined',
  PlayerLeft: 'player_left',
  PlayerReady: 'player_ready',
  MatchFound: 'match_found',
  GameStart: 'game_start',
  DealCards: 'deal_cards',
  BidTurn: 'bid_turn',
  BidResult: 'bid_result',
  Landlord: 'landlord',
  PlayTurn: 'play_turn',
  CardPlayed: 'card_played',
  PlayerPass: 'player_pass',
  GameOver: 'game_over',
  RoundResult: 'round_result',
  StatsResult: 'stats_result',
  LeaderboardResult: 'leaderboard_result',
  RoomListResult: 'room_list_result',
  MaintenancePush: 'maintenance_push',
  MaintenancePull: 'maintenance_pull',
  Maintenance: 'maintenance',
  MaintenanceStatus: 'maintenance_status',
  Error: 'error'
} as const;

export type MessageType = (typeof MsgType)[keyof typeof MsgType];

export type {
  CardInfo,
  PlayerInfo,
  PlayerHand,
  PlayerScore,
  PublicPlay,
  PublicBid,
  GameStateDto,
  LeaderboardEntry,
  RoomListItem,
  StatsResultPayload,
  ReconnectedPayload
} from './proto.generated';

export interface DealTiming {
  deal_id?: string;
  deal_start_at?: number;
  deal_end_at?: number;
  server_time?: number;
}

export interface IncomingPayloadMap {
  connected: Wire.ConnectedPayload;
  reconnected: Wire.ReconnectedPayload;
  pong: Wire.PongPayload;
  online_count: Wire.OnlineCountPayload;
  room_created: Wire.RoomCreatedPayload;
  room_joined: Wire.RoomJoinedPayload;
  player_joined: Wire.PlayerJoinedPayload;
  player_left: Wire.PlayerLeftPayload;
  player_ready: Wire.PlayerReadyPayload;
  match_canceled: Record<string, never>;
  bot_fill_status: Wire.BotFillStatusPayload;
  match_found: Record<string, never>;
  game_start: Wire.GameStartPayload;
  deal_cards: Wire.DealCardsPayload;
  bid_turn: Wire.BidTurnPayload;
  bid_result: Wire.BidResultPayload;
  landlord: Wire.LandlordPayload;
  play_turn: Wire.PlayTurnPayload;
  card_played: Wire.CardPlayedPayload;
  player_pass: Wire.PlayerPassPayload;
  game_over: Wire.GameOverPayload;
  stats_result: Wire.StatsResultPayload;
  leaderboard_result: Wire.LeaderboardResultPayload;
  room_list_result: Wire.RoomListResultPayload;
  player_offline: Wire.PlayerOfflinePayload;
  player_online: Wire.PlayerOnlinePayload;
  maintenance: Wire.MaintenancePayload;
  maintenance_status: Wire.MaintenanceStatusPayload;
  maintenance_push: Wire.MaintenancePayload;
  maintenance_pull: Wire.MaintenanceStatusPayload;
  error: Wire.ErrorPayload;
}

export type IncomingMessage =
  | {
      [K in keyof IncomingPayloadMap]: { type: K; payload: IncomingPayloadMap[K] };
    }[keyof IncomingPayloadMap]
  | { type: string; payload: unknown };

export type OutgoingPayload = Record<string, unknown> | undefined;
