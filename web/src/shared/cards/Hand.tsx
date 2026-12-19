import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent as ReactKeyboardEvent
} from 'react';
import type { CardInfo } from '../../protocol/types';
import { Card } from './Card';
import { cardKey } from './cardModel';

/** Props for the interactive player hand component. */
export interface HandProps {
  cards: CardInfo[];
  turnToken?: string;
  visibleCount?: number;
  selected: Set<string>;
  disabled?: boolean;
  revealed?: boolean;
  onToggle: (key: string) => void;
  onRangeSelect: (keys: string[]) => void;
}

/** Computed geometry and grouping metadata for a card slot in a player's hand. */
export interface HandCardLayout {
  card: CardInfo;
  key: string;
  index: number;
  groupIndex: number;
  row: number;
  singleX: number;
  rowX: number;
}

interface CardSlotRect {
  index: number;
  row: number;
  rect: DOMRect;
}

/** Cardinal direction for spatial keyboard navigation across hand cards. */
export type SpatialDirection = 'left' | 'right' | 'up' | 'down';

/** Bounding box used by spatial focus navigation. */
export interface SpatialBox {
  left: number;
  top: number;
  right: number;
  bottom: number;
  width: number;
  height: number;
}

/** Candidate element paired with its measured bounding box for spatial navigation. */
export interface SpatialCandidate<T> {
  element: T;
  box: SpatialBox;
}

const ARROW_TO_DIRECTION: Record<string, SpatialDirection> = {
  ArrowLeft: 'left',
  ArrowRight: 'right',
  ArrowUp: 'up',
  ArrowDown: 'down'
};

/** Interactive multi-selectable hand listbox supporting drag range selection and 2D arrow navigation. */
export function Hand({
  cards,
  turnToken,
  visibleCount = cards.length,
  selected,
  revealed = false,
  disabled: inactive = false,
  onToggle,
  onRangeSelect
}: HandProps) {
  const disabled = revealed || inactive;
  const rootRef = useRef<HTMLDivElement | null>(null);
  const lastPointerDownIndex = useRef<number | null>(null);
  const sameCardPointerDown = useRef(false);
  const spaceKey = useRef<string | null>(null);
  const drag = useRef<{
    id: number; start: number; end: number; moved: boolean;
    row: number; x: number; y: number; slots: CardSlotRect[];
  } | null>(null);
  const [preview, setPreview] = useState<Set<string> | null>(null);
  const [activeCardId, setActiveCardId] = useState<string | null>(null);
  const [fallbackIndex, setFallbackIndex] = useState(0);
  const [width, setWidth] = useState(280);
  useEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    const measure = () => {
      setWidth(root.clientWidth);
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(root);
    return () => {
      observer.disconnect();
    };
  }, []);
  const layout = useMemo(() => buildHandLayout(cards, width), [cards, width]);
  const metrics = handMetrics(width);
  const keys = useMemo(() => layout.map((item) => item.key), [layout]);
  const exposedCount = Math.max(0, Math.min(layout.length, visibleCount));
  const readOnlyFaces = useMemo(() => disabled ? layout.map(({ card, key }) => (
    revealed ? <Card key={key} card={card} /> : (
      <Card key={key} as="option" card={card} selected={selected.has(key)} disabled tabIndex={-1} />
    )
  )) : null, [disabled, layout, revealed, selected]);

  // A snapshot can replace the hand with identical cards in a different turn.
  useLayoutEffect(() => {
    spaceKey.current = null;
    lastPointerDownIndex.current = null;
    sameCardPointerDown.current = false;
    drag.current = null;
    setPreview(null);
  }, [disabled, cards, turnToken, exposedCount, width]);

  const resolvedActiveIndex = useMemo(() => {
    if (exposedCount === 0) return -1;
    if (activeCardId !== null) {
      const matched = layout.findIndex((item) => item.index < exposedCount && item.key === activeCardId);
      if (matched >= 0) return matched;
    }
    return Math.min(fallbackIndex, exposedCount - 1);
  }, [activeCardId, exposedCount, fallbackIndex, layout]);

  function setRovingFocus(index: number) {
    const item = layout[index];
    if (!item) return;
    setActiveCardId(item.key);
    setFallbackIndex(index);
  }

  function updateDrag(clientX: number, clientY: number) {
    const gesture = drag.current;
    if (!gesture) return;
    const inside = ({ rect }: CardSlotRect) => clientX >= rect.left && clientX < rect.right &&
      clientY >= rect.top && clientY < rect.bottom;
    let hit = gesture.slots.find(inside);
    if (!hit) return;
    if (!gesture.moved && Math.hypot(clientX - gesture.x, clientY - gesture.y) < 5) return;
    // Stay on the current row through small vertical slips and the overlapping edges.
    if (hit.row !== gesture.row) {
      if (Math.abs(clientY - gesture.y) > Math.max(16, hit.rect.height * .24) &&
          clientY > hit.rect.top + 8 && clientY < hit.rect.bottom - 8) {
        gesture.row = hit.row;
        gesture.y = clientY;
      } else {
        hit = gesture.slots.find(slot => slot.row === gesture.row && inside(slot));
      }
    }
    if (!hit || hit.index === gesture.end) return;
    gesture.end = hit.index;
    gesture.moved = true;
  }

  function rangeKeys(start: number, end: number) {
    return keys.slice(Math.min(start, end), Math.max(start, end) + 1);
  }

  function selectGroup(groupIndex: number) {
    const groupKeys = layout
      .filter((item) => item.index < exposedCount && item.groupIndex === groupIndex)
      .map((item) => item.key);
    if (!groupKeys.length) return;
    const allSelected = groupKeys.every((key) => selected.has(key));
    const next = new Set(selected);
    for (const key of groupKeys) {
      if (allSelected) {
        next.delete(key);
      } else {
        next.add(key);
      }
    }
    onRangeSelect([...next]);
  }

  function handleSpatialKeyDown(event: ReactKeyboardEvent<HTMLDivElement>) {
    const direction = ARROW_TO_DIRECTION[event.key];
    if (!direction || disabled) return;
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;

    const rawTarget = event.nativeEvent.composedPath?.()[0] ?? event.target;
    if (
      rawTarget instanceof Element &&
      rawTarget.matches(':read-write, select, input[type="range"], [role="slider"]')
    ) {
      return;
    }

    const root = rootRef.current;
    if (!root) return;

    const optionElements = Array.from(root.querySelectorAll<HTMLElement>('[role="option"]')).filter((el) => {
      if (el.getAttribute('aria-disabled') === 'true') return false;
      if (el.closest('[inert], [aria-hidden="true"]')) return false;
      if (typeof el.checkVisibility === 'function' && !el.checkVisibility()) return false;
      return true;
    });

    const currentEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    if (!currentEl || !optionElements.includes(currentEl)) return;

    const boxForElement = (el: HTMLElement): SpatialBox => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        return {
          left: rect.left,
          top: rect.top,
          right: rect.right,
          bottom: rect.bottom,
          width: rect.width,
          height: rect.height
        };
      }
      // Fallback for non-layout test environments (e.g. jsdom where getBoundingClientRect is 0x0).
      const slot = el.closest<HTMLElement>('[data-card-index]');
      const cardIdx = slot ? Number(slot.dataset.cardIndex) : 0;
      const item = layout[cardIdx];
      const left = width > 80 && item ? item.singleX + 500 : cardIdx * 32;
      const top = selected.has(item?.key ?? '') ? 0 : 22;
      return { left, top, right: left + 72, bottom: top + 104, width: 72, height: 104 };
    };

    const currentBox = boxForElement(currentEl);
    const candidates: SpatialCandidate<HTMLElement>[] = optionElements
      .filter((el) => el !== currentEl)
      .map((el) => ({ element: el, box: boxForElement(el) }));

    const next = pickSpatialCandidate(currentBox, candidates, direction);
    if (!next) {
      // Preserve native boundary scrolling when no focusable target exists in the pressed direction.
      return;
    }

    event.preventDefault();
    const nextSlot = next.closest<HTMLElement>('[data-card-index]');
    const nextIndex = nextSlot ? Number(nextSlot.dataset.cardIndex) : -1;
    if (nextIndex >= 0) setRovingFocus(nextIndex);
    next.focus();
    next.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
  }

  return (
    <div
      ref={rootRef}
      className={`hand ${cards.length <= 9 ? 'hand--short' : ''} ${disabled ? 'is-disabled' : ''} ${preview ? 'is-dragging' : ''}`}
      style={{
        '--portrait-width': `${metrics.portraitWidth}px`,
        '--portrait-step': `${metrics.portraitStep}px`,
        '--landscape-width': `${metrics.landscapeWidth}px`,
        '--landscape-step': `${metrics.landscapeStep}px`
      } as CSSProperties}
      role={!revealed && exposedCount > 0 ? 'listbox' : 'group'}
      aria-label="手牌"
      aria-multiselectable={!revealed && exposedCount > 0 ? true : undefined}
      aria-disabled={disabled || undefined}
      onKeyDown={handleSpatialKeyDown}
      onBlur={() => { spaceKey.current = null; }}
      onPointerDown={(event) => {
        if (disabled || !event.isPrimary || event.button !== 0 || drag.current) return;
        const target = (event.target as Element).closest<HTMLElement>('[data-card-index]');
        if (!target) return;
        const index = Number(target.dataset.cardIndex);
        if (index >= 0 && index < exposedCount) {
          setRovingFocus(index);
          sameCardPointerDown.current = lastPointerDownIndex.current === index;
          lastPointerDownIndex.current = index;
          const landscape = window.matchMedia?.('(orientation: landscape)').matches;
          const slots = Array.from(event.currentTarget.querySelectorAll<HTMLElement>('[data-card-index]'))
            .slice(0, exposedCount)
            .map((slot, i) => ({ index: i, row: landscape ? 0 : layout[i].row, rect: slot.getBoundingClientRect() }));
          // Freeze geometry before the selection lift, in front-to-back hit order.
          drag.current = {
            id: event.pointerId, start: index, end: index, moved: false,
            row: slots[index].row, x: event.clientX, y: event.clientY, slots: slots.reverse()
          };
          setPreview(new Set([keys[index]]));
          target.setPointerCapture(event.pointerId);
        }
      }}
      onPointerMove={(event) => {
        const gesture = drag.current;
        if (!gesture || gesture.id !== event.pointerId) return;
        event.preventDefault();
        const previous = gesture.end;
        updateDrag(event.clientX, event.clientY);
        if (previous !== gesture.end) setPreview(new Set(rangeKeys(gesture.start, gesture.end)));
      }}
      onPointerUp={(event) => {
        const gesture = drag.current;
        if (!gesture || gesture.id !== event.pointerId) return;
        updateDrag(event.clientX, event.clientY);
        if (gesture.moved) {
          onRangeSelect([...new Set([...selected, ...rangeKeys(gesture.start, gesture.end)])]);
        } else {
          onToggle(keys[gesture.start]);
        }
        drag.current = null;
        setPreview(null);
      }}
      onPointerCancel={(event) => {
        if (drag.current?.id !== event.pointerId) return;
        drag.current = null;
        setPreview(null);
      }}
    >
      {layout.map((item) => {
        const pending = item.index >= visibleCount;
        const isOptionDisabled = disabled || pending;
        const isSelected = selected.has(item.key) || !!preview?.has(item.key);
        const tabIndex = isOptionDisabled ? -1 : item.index === resolvedActiveIndex ? 0 : -1;
        return (
          <div
            key={`${item.key}_${item.index}`}
            role="none"
            className={`hand__slot ${pending ? 'is-pending' : ''} ${isSelected ? 'is-selected' : ''}`}
            data-card-index={item.index}
            data-row={item.row}
            style={
              {
                '--row': item.row,
                '--single-x': `${item.singleX}px`,
                '--row-x': `${item.rowX}px`,
                zIndex: item.index + (item.row === 1 ? 40 : 0)
              } as CSSProperties
            }
            aria-hidden={pending || undefined}
            inert={pending}
            onDoubleClick={() => {
              if (!disabled && sameCardPointerDown.current) selectGroup(item.groupIndex);
            }}
          >
            {readOnlyFaces ? readOnlyFaces[item.index] : <Card
              key={item.key}
              as="option"
              card={item.card}
              selected={isSelected}
              disabled={isOptionDisabled}
              tabIndex={tabIndex}
              onFocus={() => {
                if (!isOptionDisabled) setRovingFocus(item.index);
              }}
              onClick={(event) => {
                if (!isOptionDisabled && event.detail === 0) onToggle(item.key);
              }}
              onKeyDown={(event) => {
                if (isOptionDisabled || event.altKey || event.ctrlKey || event.metaKey) return;
                if (event.key === 'Enter') {
                  event.preventDefault();
                  if (!event.repeat) onToggle(item.key);
                } else if (event.key === ' ') {
                  event.preventDefault();
                  if (!event.repeat) spaceKey.current = item.key;
                }
              }}
              onKeyUp={(event) => {
                if (isOptionDisabled || event.altKey || event.ctrlKey || event.metaKey) return;
                if (event.key === ' ') {
                  event.preventDefault();
                  if (spaceKey.current === item.key) onToggle(item.key);
                  spaceKey.current = null;
                }
              }}
            />}
          </div>
        );
      })}
    </div>
  );
}

/** Picks the best directional neighbor for 2D spatial focus navigation. */
export function pickSpatialCandidate<T>(
  current: SpatialBox,
  candidates: SpatialCandidate<T>[],
  direction: SpatialDirection
): T | null {
  const tolerance = 1;
  const fallbackWeight = 2;
  const currCenterX = (current.left + current.right) / 2;
  const currCenterY = (current.top + current.bottom) / 2;

  interface ScoredCandidate {
    element: T;
    aligned: boolean;
    primaryDistance: number;
    perpOffset: number;
    fallbackScore: number;
  }

  const valid: ScoredCandidate[] = [];

  for (const { element, box: cand } of candidates) {
    const minH = Math.min(current.height, cand.height);
    const overlapX = Math.min(current.right, cand.right) - Math.max(current.left, cand.left);
    const overlapY = Math.min(current.bottom, cand.bottom) - Math.max(current.top, cand.top);
    const sameVisualRow = overlapY > minH * 0.4;
    const candCenterX = (cand.left + cand.right) / 2;
    const candCenterY = (cand.top + cand.bottom) / 2;

    if (direction === 'right' || direction === 'left') {
      const strictEdgePass =
        direction === 'right' ? cand.left >= current.right - tolerance : cand.right <= current.left + tolerance;
      const fannedRowPass =
        sameVisualRow &&
        (direction === 'right'
          ? cand.left > current.left + tolerance && cand.right > current.right + tolerance
          : cand.right < current.right - tolerance && cand.left < current.left - tolerance);

      if (!strictEdgePass && !fannedRowPass) continue;

      const edgeGap =
        direction === 'right' ? Math.max(0, cand.left - current.right) : Math.max(0, current.left - cand.right);
      const leadingStep = direction === 'right' ? cand.left - current.left : current.right - cand.right;
      const perpOffset = Math.abs(candCenterY - currCenterY);

      if (sameVisualRow) {
        valid.push({
          element,
          aligned: true,
          primaryDistance: leadingStep,
          perpOffset,
          fallbackScore: edgeGap + fallbackWeight * perpOffset
        });
      } else if (strictEdgePass) {
        valid.push({
          element,
          aligned: false,
          primaryDistance: edgeGap,
          perpOffset,
          fallbackScore: edgeGap + fallbackWeight * perpOffset
        });
      }
    } else {
      // Exclude neighbors in the same row whose selected transform lifts them slightly.
      if (sameVisualRow) continue;

      const strictEdgePass =
        direction === 'down' ? cand.top >= current.bottom - tolerance : cand.bottom <= current.top + tolerance;
      const liftedRowPass =
        direction === 'down'
          ? cand.top > current.top + tolerance && cand.bottom > current.bottom + tolerance
          : cand.bottom < current.bottom - tolerance && cand.top < current.top - tolerance;

      if (!strictEdgePass && !liftedRowPass) continue;

      const edgeGap =
        direction === 'down' ? Math.max(0, cand.top - current.bottom) : Math.max(0, current.top - cand.bottom);
      const perpOffset = Math.abs(candCenterX - currCenterX);

      valid.push({
        element,
        aligned: overlapX > 0,
        primaryDistance: edgeGap,
        perpOffset,
        fallbackScore: edgeGap + fallbackWeight * perpOffset
      });
    }
  }

  if (!valid.length) return null;

  const aligned = valid.filter((item) => item.aligned);
  if (aligned.length > 0) {
    aligned.sort((a, b) => a.primaryDistance - b.primaryDistance || a.perpOffset - b.perpOffset);
    return aligned[0].element;
  }

  valid.sort((a, b) => a.fallbackScore - b.fallbackScore);
  return valid[0].element;
}

/** Computes landscape and portrait coordinates for a hand. */
export function buildHandLayout(cards: CardInfo[], width = 280): HandCardLayout[] {
  const { portraitStep, landscapeStep } = handMetrics(width);
  const count = cards.length;
  let split = count;
  if (count > 9) {
    // Move the break by one card to keep a run together, but never split a rank if avoidable.
    const counts = new Map<number, number>();
    for (const { rank } of cards) counts.set(rank, (counts.get(rank) ?? 0) + 1);
    split = Math.floor(count / 2);
    let best = Infinity;
    for (let i = Math.max(1, count - 10); i <= Math.min(10, count - 1); i++) {
      const high = cards[i - 1].rank;
      const low = cards[i].rank;
      if (high === low) continue;
      const inRun = high < 15 && high === low + 1 && counts.get(high) === counts.get(low) && counts.get(high) !== 4;
      const score = Math.abs(count - 2 * i) + (inRun ? 3 : 0);
      if (score < best) {
        split = i;
        best = score;
      }
    }
  }

  let groupIndex = -1;
  return cards.map((card, index) => {
    // A forced split still shares one group for double-click selection.
    if (index === 0 || cards[index - 1].rank !== card.rank) groupIndex++;
    const row = index < split ? 0 : 1;
    const rowIndex = row === 0 ? index : index - split;
    const rowCount = row === 0 ? split : count - split;
    const singleX = (index - (count - 1) / 2) * landscapeStep;
    return {
      card,
      key: cardKey(card),
      index,
      groupIndex,
      row,
      singleX,
      rowX: (rowIndex - (rowCount - 1) / 2) * portraitStep
    };
  });
}

function handMetrics(width: number) {
  // Restore the two 6px table gutters. Pitch is independent of the remaining card count.
  const table = width + 12;
  const portraitWidth = Math.min(80, table * .166);
  const landscapeWidth = table * .081;
  return {
    portraitWidth,
    landscapeWidth,
    portraitStep: Math.min(36, Math.max(table * .067, 27), table * .088, (width - portraitWidth) / 9),
    landscapeStep: Math.min(Math.max(table * .0395, 24), table * .046, (width - landscapeWidth) / 19)
  };
}
