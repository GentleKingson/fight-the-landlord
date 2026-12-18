import { useLayoutEffect, useRef } from 'react';
import type { DealStage } from '../../stores/types';
import { dealFlightTiming, type DealPresentation } from './useDealPresentation';

/** Props for the card-dealing overlay animation. */
export interface DealAnimationProps extends DealPresentation {
  deal: DealStage | null;
  count: number;
}

/**
 * Full-table overlay animating card flights from the center deck to seats and hand slots.
 * Only geometry is measured in JS; `transform` and `opacity` perform per-frame work in CSS.
 */
export function DealAnimation({ deal, count, finished, reducedMotion, visibleCount }: DealAnimationProps) {
  const rootRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const root = rootRef.current;
    const table = root?.closest('.table-screen');
    const origin = table?.querySelector('.deal-origin');
    if (!root || !table || !origin || !deal) return;
    const slots = [...table.querySelectorAll<HTMLElement>('.hand__slot')];
    const seats = ['left', 'right'].map((side) => table.querySelector(`.seat-panel--${side}`));
    const measure = () => {
      const bounds = root.getBoundingClientRect();
      const source = origin.getBoundingClientRect();
      const x = source.left + source.width / 2;
      const y = source.top + source.height / 2;
      // Read all targets before writing styles to avoid repeated layout work.
      const targets = [...seats, ...slots].map((element) => element?.getBoundingClientRect());
      root.style.setProperty('--deal-origin-x', `${x - bounds.left - 15}px`);
      root.style.setProperty('--deal-origin-y', `${y - bounds.top - 21}px`);
      targets.forEach((target, index) => {
        if (!target) return;
        const scale = index < 2 ? '' : `scale(${target.width / 30}, ${target.height / 42})`;
        root.style.setProperty(`--target-${index}`,
          `translate(${target.left + target.width / 2 - x}px, ${target.top + target.height / 2 - y}px) ${scale}`);
      });
    };
    measure();
    root.classList.add('is-ready');
    // Hand's ResizeObserver recomputes rank spacing in React. Measure on the next
    // frame so orientation changes use those committed positions, not the old ones.
    let frame = 0;
    const scheduleMeasure = () => {
      window.cancelAnimationFrame(frame);
      frame = window.requestAnimationFrame(measure);
    };
    const observer = new ResizeObserver(scheduleMeasure);
    [table, origin, ...slots, ...seats].forEach((element) => {
      if (element) {
        observer.observe(element);
      }
    });
    window.addEventListener('resize', scheduleMeasure);
    return () => {
      observer.disconnect();
      window.cancelAnimationFrame(frame);
      window.removeEventListener('resize', scheduleMeasure);
      root.classList.remove('is-ready');
    };
  }, [deal, count]);
  // At most seven flights overlap. Keep four triples through the next local landing.
  const length = !deal || finished || reducedMotion ? 0 : Math.min(12, (count - visibleCount) * 3);
  return (
    <div ref={rootRef} className="deal-animation" aria-label={finished ? undefined : '正在发牌'}>
      <span className={`deal-card deal-card--deck${finished ? ' is-waiting' : ''}`} />
      {deal && Array.from({ length }, (_, i) => {
        const index = visibleCount * 3 + i;
        const target = index % 3 === 2 ? Math.floor(index / 3) + 2 : index % 3;
        return (
          <span
            key={`${deal.id}-${index}`}
            data-flight-index={index}
            className={`deal-card deal-card--${['left', 'right', 'me'][index % 3]}`}
            ref={(card) => {
              if (!card || card.style.getPropertyValue('--deal-delay')) return;
              const timing = dealFlightTiming(deal, index, count);
              card.style.setProperty('--deal-target', `var(--target-${target})`);
              card.style.setProperty('--deal-delay', `${timing.start - Date.now()}ms`);
              card.style.setProperty('--deal-flight', `${timing.flight}ms`);
            }}
          />
        );
      })}
    </div>
  );
}
