import { create } from 'zustand';
import { MsgType } from '../protocol/types';
import type { GameSocket } from '../transport/wsClient';
import type { AppState } from './types';
import { createConnectionSlice, handleConnectionMessage } from './connectionSlice';
import { createLobbySlice, handleLobbyMessage, MATCH_MODE_STORAGE_KEY } from './lobbySlice';
import { createTableSlice, handleTableMessage } from './tableSlice';

export { isReady } from './connectionSlice';
export { loadMatchMode } from './lobbySlice';
export { restoreDeal } from './deal';

export const useAppStore = create<AppState>((set, get, api) => ({
  ...createConnectionSlice(set, get, api),
  ...createLobbySlice(set, get, api),
  ...createTableSlice(set, get, api),
  handleMessage(message) {
    const state = get();
    if (handleConnectionMessage(message, state, set)) return;
    if (handleLobbyMessage(message, state, set)) return;
    handleTableMessage(message, state, set);
  }
}));

export function sendMatch(socket: GameSocket, mode: 'online' | 'practice') {
  if (mode === 'online') {
    if (!socket.send(MsgType.QuickMatch)) return false;
    useAppStore.setState({ botFill: null, botChoicePending: false });
    return true;
  }
  const { defaultTier, practiceTier } = useAppStore.getState();
  if (defaultTier && practiceTier === 'casual') return socket.send(MsgType.PracticeMatch, { casual: true });
  return defaultTier
    ? socket.send(MsgType.PracticeMatch, { tier: practiceTier || defaultTier })
    : socket.send(MsgType.PracticeMatch);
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

useAppStore.subscribe((state, previous) => {
  if (state.matchMode !== previous.matchMode) {
    try {
      sessionStorage.setItem(MATCH_MODE_STORAGE_KEY, state.matchMode);
    } catch {
      // Storage may be disabled.
    }
  }
});
