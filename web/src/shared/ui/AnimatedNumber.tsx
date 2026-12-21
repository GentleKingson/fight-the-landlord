import { useLayoutEffect, useState } from 'react';

interface AnimatedNumberProps {
  value: number;
  prefix?: string;
  percent?: boolean;
  delay?: number;
}

/** Count on entry only; background refreshes should never reset a visible score to zero. */
export function AnimatedNumber({ value, prefix = '', percent = false, delay = 0 }: AnimatedNumberProps) {
  const [progress, setProgress] = useState(1);
  useLayoutEffect(() => {
    const motion = window.matchMedia?.('(prefers-reduced-motion: no-preference)');
    if (!motion?.matches) return;
    const start = performance.now() + delay;
    let frame: number;
    function tick(now: number) {
      const elapsed = Math.max(0, now - start);
      if (!motion?.matches || elapsed >= 640) {
        setProgress(1);
        return;
      }
      setProgress(1 - (1 - elapsed / 640) ** 3);
      frame = requestAnimationFrame(tick);
    }
    setProgress(0);
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [delay]);

  const final = percent ? `${value.toFixed(1)}%` : `${prefix}${value}`;
  if (progress === 1 || !value) return final;
  const current = value * progress;
  return (
    <>
      <bdi className="visually-hidden">{final}</bdi>
      <bdi aria-hidden="true">{percent ? `${current.toFixed(1)}%` : `${prefix}${Math.trunc(current)}`}</bdi>
    </>
  );
}
