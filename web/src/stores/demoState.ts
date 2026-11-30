import type { CardInfo, PlayerInfo } from '../protocol/types';
import { initialCounter, sortCards } from '../shared/cards/cardModel';
import { useAppStore } from './appStore';

const DEMO_PLAYERS: PlayerInfo[] = [
  { id: 'p1', name: '青竹', seat: 0, ready: true, is_landlord: false, cards_count: 16, online: true },
  { id: 'p2', name: '山月', seat: 1, ready: true, is_landlord: true, cards_count: 13, online: true },
  { id: 'p3', name: '松风', seat: 2, ready: true, is_landlord: false, cards_count: 15, online: true }
];

const DEMO_HAND: CardInfo[] = [
  createDemoCard(4, 17),
  createDemoCard(4, 16),
  createDemoCard(1, 15),
  createDemoCard(0, 14),
  createDemoCard(2, 14),
  createDemoCard(1, 13),
  createDemoCard(3, 13),
  createDemoCard(0, 12),
  createDemoCard(1, 11),
  createDemoCard(2, 10),
  createDemoCard(3, 10),
  createDemoCard(0, 9),
  createDemoCard(2, 9),
  createDemoCard(1, 8),
  createDemoCard(0, 7),
  createDemoCard(3, 6),
  createDemoCard(2, 3)
];

/** Seeds the store with deterministic demo data for UI preview modes. */
export function seedDemoState(mode: string): void {
  useAppStore.getState().leaveLocalRoom();
  const sortedHand = sortCards(DEMO_HAND);
  const isBidding = mode === 'bidding';
  const isWaiting = mode === 'waiting';
  const isLobbyScene = ['lobby', 'leaderboard', 'stats', 'stats-empty'].includes(mode);
  const demoPlayers = isWaiting
    ? [
        { id: 'p1', name: '青竹', seat: 0, ready: false, is_landlord: false, cards_count: 0, online: true },
        { id: 'p2', name: '山月', seat: 1, ready: true, is_landlord: false, cards_count: 0, online: true }
      ]
    : DEMO_PLAYERS.map((player) => ({
        ...player,
        is_landlord: !isBidding && player.is_landlord,
        is_bot: (mode === 'practice' && player.id !== 'p1') || (mode === 'practice-result' && player.id === 'p2')
      }));
  useAppStore.setState({
    connected: true,
    phase: isLobbyScene ? 'lobby' : isWaiting ? 'waiting' : isBidding ? 'bidding' : 'playing',
    lobbyPanel:
      mode === 'leaderboard' ? 'leaderboard' : mode === 'stats' || mode === 'stats-empty' ? 'stats' : 'home',
    playerId: 'p1',
    playerName: '青竹',
    matchMode: mode === 'practice' || mode === 'practice-result' ? 'practice' : 'online',
    roomCode: '836219',
    ownerId: isWaiting ? 'p1' : '',
    players: demoPlayers,
    onlineCount: 128,
    leaderboard:
      isLobbyScene && mode !== 'stats-empty'
        ? { total: [
            { rank: 1, player_id: 'p9', player_name: '云鹤', score: 268, wins: 42, win_rate: 67.7 },
            { rank: 2, player_id: 'p8', player_name: '墨竹轩', score: 214, wins: 35, win_rate: 62.5 },
            { rank: 3, player_id: 'p1', player_name: '青竹', score: 186, wins: 29, win_rate: 60.4 },
            { rank: 4, player_id: 'p2', player_name: '山月', score: 152, wins: 24, win_rate: 55.8 },
            { rank: 5, player_id: 'p3', player_name: '松风', score: 129, wins: 21, win_rate: 52.5 },
            { rank: 6, player_id: 'p4', player_name: '听雨眠', score: 96, wins: 17, win_rate: 48.6 }
          ], daily: [
            { rank: 1, player_id: 'p1', player_name: '青竹', score: 8, wins: 1, win_rate: 100 },
            { rank: 2, player_id: 'p2', player_name: '山月', score: -4, wins: 0, win_rate: 0 },
            { rank: 3, player_id: 'p3', player_name: '松风', score: -4, wins: 0, win_rate: 0 }
          ], weekly: [
            { rank: 1, player_id: 'p3', player_name: '松风', score: 10, wins: 1, win_rate: 33.3 },
            { rank: 2, player_id: 'p1', player_name: '青竹', score: -2, wins: 1, win_rate: 33.3 },
            { rank: 3, player_id: 'p2', player_name: '山月', score: -8, wins: 1, win_rate: 33.3 }
          ] }
        : { total: [], daily: [], weekly: [] },
    stats:
      isLobbyScene && mode !== 'stats-empty'
        ? {
            player_id: 'p1',
            player_name: '青竹',
            total_games: 48,
            wins: 29,
            losses: 19,
            win_rate: 60.4,
            landlord_games: 18,
            landlord_wins: 11,
            farmer_games: 30,
            farmer_wins: 18,
            score: 186,
            rank: 3,
            current_streak: 4,
            max_win_streak: 7
          }
        : null,
    hand: sortedHand,
    bottomCards: [createDemoCard(1, 5), createDemoCard(2, 11), createDemoCard(3, 15)],
    bottomCardsRevealed: !isBidding,
    currentTurn: 'p1',
    lastPlayed: isBidding ? [] : [createDemoCard(2, 8), createDemoCard(3, 8)],
    lastPlayedBy: isBidding ? '' : 'p3',
    lastPlayedName: isBidding ? '' : '松风',
    lastHandType: isBidding ? '' : '对子',
    mustPlay: false,
    canBeat: true,
    baseScore: 1,
    multiplier: isBidding ? 1 : 4,
    timeout: 25,
    timerStart: Date.now(),
    cardCounter: initialCounter(sortedHand),
    seatActions: isBidding
      ? {
          p2: { type: 'bid', player_id: 'p2', player_name: '山月', label: '不叫' }
        }
      : {
          p2: { type: 'pass', player_id: 'p2', player_name: '山月', label: '不出' },
          p3: {
            type: 'play',
            player_id: 'p3',
            player_name: '松风',
            cards: [createDemoCard(2, 8), createDemoCard(3, 8)],
            hand_type: '对子'
          }
        },
    isGrabTurn: false,
    recentActions: isBidding
      ? [{ type: 'bid', player_id: 'p2', player_name: '山月', label: '不叫' }]
      : [
          {
            type: 'play',
            player_id: 'p3',
            player_name: '松风',
            cards: [createDemoCard(2, 8), createDemoCard(3, 8)],
            hand_type: '对子'
          },
          { type: 'pass', player_id: 'p2', player_name: '山月' }
        ]
  });
  if (['result', 'practice-result', 'reveal', 'review'].includes(mode)) {
    const state = useAppStore.getState();
    state.handleMessage({
      type: 'game_over',
      payload: {
        winner_id: 'p3',
        winner_name: '松风',
        is_landlord: false,
        ranked: mode !== 'practice-result',
        base_score: 1,
        bid_multiplier: 2,
        bomb_count: 1,
        rocket_count: 0,
        multiplier: 4,
        scores: [
          { player_id: 'p1', player_name: '青竹', is_landlord: false, score: 4 },
          { player_id: 'p2', player_name: '山月', is_landlord: true, score: -8 },
          { player_id: 'p3', player_name: '松风', is_landlord: false, score: 4 }
        ],
        player_hands: [
          { player_id: 'p1', player_name: '青竹', cards: sortedHand },
          {
            player_id: 'p2',
            player_name: '山月',
            cards: [createDemoCard(1, 4), createDemoCard(2, 4), createDemoCard(3, 7)]
          },
          { player_id: 'p3', player_name: '松风', cards: [] }
        ]
      }
    });
    if (mode === 'result' || mode === 'practice-result') {
      state.showSettlement();
    }
    if (mode === 'review') {
      state.reviewEndTable();
    }
  }
}

function createDemoCard(suit: number, rank: number): CardInfo {
  return { suit, rank, color: suit === 1 || suit === 3 || rank === 17 ? 1 : 0 };
}
