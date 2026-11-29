import type { IncomingPayloadMap } from '../protocol/types';

/** Guard delay preventing a final-play double tap from immediately dismissing the terminal table. */
export const RESULT_ACTION_GUARD_MS = 500;

export function springFeedback(type: IncomingPayloadMap['game_over']['spring_type']) {
  if (type === 'spring') return { label: '春天 ×2', reason: '两名农民都未出牌' };
  if (type === 'anti_spring') return { label: '反春天 ×2', reason: '地主只出过首手牌' };
  return null;
}
