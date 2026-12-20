import type { DealStage } from './types';
import type { DealTiming } from '../protocol/types';
import { serverNow } from '../transport/clock';

/**
 * Translates server deal timing to local timestamps once on receipt so
 * wall-clock differences do not restart deals.
 */
export function restoreDeal(timing: DealTiming, fresh = false): DealStage | null {
  if (!timing.deal_id || !timing.deal_start_at || !timing.deal_end_at || !timing.server_time) {
    return null;
  }
  const now = Date.now();
  const offset = now - serverNow(timing.server_time, now);
  const endAt = timing.deal_end_at + offset;
  const startAt = timing.deal_start_at + offset;
  // Seek like a reconnect rather than racing through a whole hand at over 1.5×.
  const compress = fresh && endAt - now >= (endAt - startAt) / 1.5;
  return { id: timing.deal_id, startAt: compress ? Math.max(startAt, now) : startAt, endAt };
}
