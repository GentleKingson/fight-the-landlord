import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { GameResult } from '../src/features/table/GameResult';
import { loadMatchMode, useAppStore } from '../src/stores/appStore';
import { seedDemoState } from '../src/stores/demoState';
import { MsgType } from '../src/protocol/types';
import type { GameSocket } from '../src/transport/wsClient';

afterEach(() => {
  cleanup();
});

it('replays practice after reloading and reconnecting, then allows switching to online', () => {
  sessionStorage.clear();
  act(() => {
    useAppStore.setState({ matchMode: 'online' });
  });
  useAppStore.setState({ matchMode: 'practice' });
  const restoredMode = loadMatchMode();
  expect(restoredMode).toBe('practice');
  useAppStore.setState({ matchMode: restoredMode });
  useAppStore.getState().handleMessage({
    type: MsgType.Reconnected,
    payload: { player_id: 'p1', room_code: '123456', game_state: { phase: 'ended', players: [], hand: [] } },
  });
  useAppStore.getState().handleMessage({ type: MsgType.GameOver, payload: { winner_name: 'p1' } });
  const send = vi.fn().mockReturnValue(true);
  render(<GameResult socket={{ send } as unknown as GameSocket} />);
  const phases: string[] = [];
  const unsubscribe = useAppStore.subscribe(({ phase }, previous) => {
    if (phase !== previous.phase) phases.push(phase);
  });
  try {
    fireEvent.click(screen.getByRole('button', { name: '再练一局' }));
  } finally {
    unsubscribe();
  }
  expect(phases).toEqual(['matching']);
  expect(send).toHaveBeenLastCalledWith(MsgType.PracticeMatch);
  act(() => {
    seedDemoState('result'); // Finish a new online round; replay cleared the practice settlement.
  });
  expect(loadMatchMode()).toBe('online');
  fireEvent.click(screen.getByRole('button', { name: '重新匹配' }));
  expect(send).toHaveBeenLastCalledWith(MsgType.QuickMatch);
});


it('keeps the result available when replay matching fails', () => {
  seedDemoState('result');
  render(<GameResult socket={{ send: vi.fn().mockReturnValue(false) } as unknown as GameSocket} />);
  fireEvent.click(screen.getByRole('button', { name: /再练一局|重新匹配/ }));
  expect(useAppStore.getState().phase).toBe('game_over');
  expect(useAppStore.getState().error).toContain('匹配请求发送失败');
});
