// Server timestamps and midpoint RTT give an estimate, not an extension of the
// authoritative deadline. Keep display and warning audio on this same timeline.
const MAX_CLOCK_SAMPLE_RTT_MS = 15_000;

export interface TurnTimingInput {
  timeout?: number;
  server_time?: number;
  turn_deadline?: number;
}

export interface TurnTimingResult {
  timerStart: number;
  timeout: number;
  serverDeadline: number;
  serverTimestamp: number;
}

let offset: number | null = null;
let rtt = 0;
const samples: { elapsed: number; offset: number }[] = [];

/** Use typical RTT for feedback, but only low-queueing samples for clock alignment. */
export function observeClock(sent: number, server: number): number {
  const now = Date.now();
  const elapsed = now - sent;
  if (!server || elapsed < 0 || elapsed > MAX_CLOCK_SAMPLE_RTT_MS) return rtt;
  const estimate = server + elapsed / 2 - now;
  if (offset !== null && Math.abs(estimate - offset) > MAX_CLOCK_SAMPLE_RTT_MS) resetClock();
  samples.push({ elapsed, offset: estimate });
  if (samples.length > 5) samples.shift();
  const sorted = [...samples].sort((a, b) => a.elapsed - b.elapsed);
  rtt = sorted[Math.floor(sorted.length / 2)].elapsed;
  const fast = sorted.filter((sample) => sample.elapsed <= sorted[0].elapsed + 100);
  offset = fast.reduce((sum, sample) => sum + sample.offset, 0) / fast.length;
  return rtt;
}

export function warningSeconds(latency: number): number {
  return latency >= 1000 ? 8 : latency >= 500 ? 7 : latency >= 250 ? 6 : 5;
}

/** Clears cached clock offset and RTT estimates on reconnect. */
export function resetClock(): void {
  samples.length = 0;
  offset = null;
  rtt = 0;
}

/** Reject implausible transit times after a local clock change. */
export function serverNow(sentAt: number, now: number): number {
  if (offset === null) return sentAt;
  const transit = now + offset - sentAt;
  return transit > 0 && transit <= MAX_CLOCK_SAMPLE_RTT_MS ? now + offset : sentAt;
}

/** Computes local countdown timing aligned to the server's authoritative deadline. */
export function turnTiming(timing: TurnTimingInput): TurnTimingResult {
  const now = Date.now();
  const remaining = timing.turn_deadline && timing.server_time
    ? timing.turn_deadline - (offset === null ? timing.server_time + rtt / 2 : now + offset)
    : (timing.timeout ?? 0) * 1000 - rtt / 2;
  return {
    timerStart: now,
    timeout: Math.max(0, remaining) / 1000,
    serverDeadline: timing.turn_deadline ?? 0,
    serverTimestamp: timing.server_time ?? 0
  };
}
