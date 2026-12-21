import { type CSSProperties, useEffect, useRef, useState } from 'react';
import type { CardInfo, PlayerInfo } from '../../protocol/types';
import { Card } from '../../shared/cards/Card';
import { PlayedCards } from '../../shared/cards/PlayedCards';
import { RESULT_ACTION_GUARD_MS, springFeedback } from '../../shared/resultPresentation';
import { useAppStore } from '../../stores/appStore';
import { END_REVEAL_DURATION_MS, type EndSnapshot } from '../../stores/endGame';

interface RemainingHandProps {
  player?: PlayerInfo;
  side: 'left' | 'right';
  label: string;
  snapshot: EndSnapshot;
}

interface ReadOnlyCardsProps {
  cards: CardInfo[];
}

export function EndBoard({ left, right, snapshot }: {
  left?: PlayerInfo;
  right?: PlayerInfo;
  snapshot: EndSnapshot;
}) {
  return (
    <section className="end-table__board" aria-label="终局牌桌">
      <div className="end-table__opponents">
        <RemainingHand player={left} side="left" label="上家" snapshot={snapshot} />
        <RemainingHand player={right} side="right" label="下家" snapshot={snapshot} />
      </div>
      <section className="end-table__play" aria-label="获胜最后一手">
        {snapshot.lastPlayed.length ? (
          <PlayedCards cards={snapshot.lastPlayed} handType={snapshot.lastHandType} playerName={snapshot.winnerName} />
        ) : (
          <p>最后一手数据暂不可用</p>
        )}
      </section>
    </section>
  );
}

/** Reuse the live action area for the settlement countdown and review controls. */
export function GameEnd() {
  const snapshot = useAppStore((state) => state.endSnapshot);
  const view = useAppStore((state) => state.endView);
  const deadline = useAppStore((state) => state.revealDeadline);
  const showSettlement = useAppStore((state) => state.showSettlement);
  const [now, setNow] = useState(() => Date.now());
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    heading.current?.focus();
  }, [view, snapshot]);

  useEffect(() => {
    if (!snapshot || view !== 'reveal' || deadline === null) return;
    const tick = () => {
      const time = Date.now();
      setNow(time);
      const state = useAppStore.getState();
      if (time >= deadline && state.endView === 'reveal' && state.revealDeadline === deadline) {
        showSettlement();
      }
    };
    tick();
    const interval = window.setInterval(tick, 250);
    document.addEventListener('visibilitychange', tick);
    window.addEventListener('focus', tick);
    window.addEventListener('pageshow', tick);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener('visibilitychange', tick);
      window.removeEventListener('focus', tick);
      window.removeEventListener('pageshow', tick);
    };
  }, [snapshot, view, deadline, showSettlement]);

  if (!snapshot) {
    return (
      <section className="result-screen end-table__recovery">
        <section className="result-panel end-recovery">
          <h1 ref={heading} tabIndex={-1}>
            正在恢复本局结果
          </h1>
          <p role="status">牌局已结束，正在等待完整结算数据…</p>
          <button
            className="secondary-action"
            onClick={() => {
              useAppStore.getState().leaveLocalRoom();
            }}
          >
            返回大厅
          </button>
        </section>
      </section>
    );
  }

  const remaining = deadline === null ? 0 : Math.max(0, Math.ceil((deadline - now) / 1000));
  const review = view === 'review';
  const spring = springFeedback(snapshot.springType);
  const unlockAt = deadline === null ? 0 : deadline - END_REVEAL_DURATION_MS + RESULT_ACTION_GUARD_MS;

  return (
    <footer className="action-bar end-table__footer">
      <div>
        <h1 ref={heading} tabIndex={-1} className={spring && !review ? 'spring-award' : undefined}>
          {review ? '本局牌面' : '本局结束'}{spring && ` · ${spring.label}`}
        </h1>
        <p>{review ? '仅供查看 · 不限时' : `${remaining} 秒后显示结算`}</p>
      </div>
      <button
        className="primary-action"
        disabled={!review && now < unlockAt}
        onClick={(event) => {
          // Preserve the final-play gesture guard during the reveal.
          if (!review && (event.detail > 1 || Date.now() < unlockAt)) return;
          showSettlement();
        }}
      >
        {review ? '返回结算' : '查看结算'}
      </button>
    </footer>
  );
}

function RemainingHand({ player, side, label, snapshot }: RemainingHandProps) {
  if (!player) return null;
  const hand = snapshot.playerHands.find((item) => item.player_id === player.id);
  return (
    <section className={`end-table__hand end-table__hand--${side}`} aria-label={`${label}剩余手牌`}>
      {hand?.cards.length ? (
        <ReadOnlyCards cards={hand.cards} />
      ) : hand ? (
        <div className="end-table__empty">已出完</div>
      ) : <span>剩牌数据暂不可用</span>}
    </section>
  );
}

function ReadOnlyCards({ cards }: ReadOnlyCardsProps) {
  return (
    <div className="end-table__cards" style={{ '--units': 1 + (cards.length - 1) * .52 } as CSSProperties}>
      {cards.map((card, index) => (
        <Card key={`${card.suit}_${card.rank}_${index}`} card={card} size="played" disabled />
      ))}
    </div>
  );
}
