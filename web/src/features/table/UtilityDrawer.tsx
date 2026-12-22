import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { UtilityDrawer, TableAction } from '../../stores/types';
import { useAppStore } from '../../stores/appStore';
import { Card } from '../../shared/cards/Card';
import { sortPlayedCards } from '../../shared/cards/cardModel';
import { Icon } from '../../shared/ui/Icon';
import { RulesPanel } from '../../shared/ui/RulesPanel';

interface UtilityDrawerPanelProps {
  drawer: UtilityDrawer;
  onClose: () => void;
}

interface CounterPanelProps {
  counter: Record<number, number>;
}

interface HistoryPanelProps {
  actions: TableAction[];
  players: { id: string; is_landlord: boolean }[];
  playerId: string;
}

export function UtilityDrawerPanel({ drawer, onClose }: UtilityDrawerPanelProps) {
  const counter = useAppStore((state) => state.cardCounter);
  const actions = useAppStore((state) => state.recentActions);
  const players = useAppStore((state) => state.players);
  const playerId = useAppStore((state) => state.playerId);
  const drawerRef = useRef<HTMLElement | null>(null);
  const closeBtnRef = useRef<HTMLButtonElement | null>(null);
  const triggerRef = useRef<HTMLElement | null>(null);
  const wasOpenRef = useRef(false);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  const open = drawer !== 'none';
  const [renderedDrawer, setRenderedDrawer] = useState<UtilityDrawer>(drawer);
  if (open && renderedDrawer !== drawer) {
    setRenderedDrawer(drawer);
  }
  const activeDrawer = open ? drawer : renderedDrawer;

  useLayoutEffect(() => {
    const el = drawerRef.current;
    if (open) {
      const explicitTrigger = document.querySelector<HTMLElement>(`[data-drawer="${drawer}"]`);
      const activeEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      if (explicitTrigger) {
        triggerRef.current = explicitTrigger;
      } else if (activeEl && activeEl !== document.body && !el?.contains(activeEl)) {
        triggerRef.current = activeEl;
      }

      if (el && typeof el.showPopover === 'function') {
        try {
          el.showPopover();
        } catch {
          // Already promoted to top layer.
        }
      }
      wasOpenRef.current = true;
      closeBtnRef.current?.focus({ preventScroll: true });
      return;
    }

    if (!wasOpenRef.current) return;
    wasOpenRef.current = false;

    if (el && typeof el.hidePopover === 'function') {
      try {
        el.hidePopover();
      } catch {
        // Already hidden.
      }
    }

    const trigger = triggerRef.current;
    triggerRef.current = null;
    if (trigger && trigger.isConnected) {
      trigger.focus({ preventScroll: true });
    }

    const animations = el && typeof el.getAnimations === 'function' ? el.getAnimations() : [];
    if (!animations.length) {
      setRenderedDrawer('none');
      return;
    }

    let cancelled = false;
    const finish = () => {
      if (!cancelled) setRenderedDrawer('none');
    };
    const timer = window.setTimeout(finish, 260);
    void Promise.allSettled(animations.map((animation) => animation.finished)).then(finish);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [drawer, open]);

  useEffect(() => {
    if (!open) return;
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape' && !event.defaultPrevented) {
        event.preventDefault();
        onCloseRef.current();
      }
    }
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [open]);

  if (activeDrawer === 'none') return null;

  const supportsPopover =
    typeof HTMLElement !== 'undefined' && typeof HTMLElement.prototype.showPopover === 'function';

  return (
    <aside
      ref={drawerRef}
      id="table-utility-drawer"
      popover="manual"
      className={`utility-drawer ${!supportsPopover && open ? 'is-open' : ''}`.trim()}
      aria-label={drawerTitle(activeDrawer)}
    >
      <header>
        <div className="utility-drawer__title">
          <strong>{drawerTitle(activeDrawer)}</strong>
          {activeDrawer === 'history' && actions.length > 0 ? (
            <span className="utility-drawer__count">最近 {actions.length} 条</span>
          ) : null}
        </div>
        <button ref={closeBtnRef} type="button" onClick={onClose} aria-label="关闭">
          <Icon name="close" />
        </button>
      </header>
      {activeDrawer === 'counter' ? <CounterPanel counter={counter} /> : null}
      {activeDrawer === 'history' ? (
        <HistoryPanel actions={actions} players={players} playerId={playerId} />
      ) : null}
      {activeDrawer === 'rules' ? <RulesPanel /> : null}
    </aside>
  );
}

function CounterPanel({ counter }: CounterPanelProps) {
  const entries = Object.entries(counter)
    .map(([rank, count]) => ({ rank: Number(rank), count }))
    .sort((a, b) => b.rank - a.rank);

  if (!entries.length) {
    return <p role="status">重连后缺少完整出牌记录，本局记牌器不可用。下一局将自动恢复。</p>;
  }

  const totalRemaining = entries.reduce((sum, item) => sum + item.count, 0);
  const bothJokersOut = (counter[17] ?? 0) > 0 && (counter[16] ?? 0) > 0;
  const fullBombRanks = entries.filter((item) => item.rank <= 15 && item.count === 4).length;

  return (
    <div className="counter-panel">
      <div className="counter-summary">
        <span className="counter-summary__total">
          外牌余 <strong>{totalRemaining}</strong> 张
        </span>
        <div className="counter-summary__alerts">
          {bothJokersOut ? <span className="counter-pill counter-pill--danger">双王未出</span> : null}
          {fullBombRanks > 0 ? (
            <span className="counter-pill counter-pill--warn">满 4 张 · {fullBombRanks} 门</span>
          ) : null}
        </div>
      </div>

      <div className="counter-grid">
        {entries.map(({ rank, count }) => {
          const maxCount = rank >= 16 ? 1 : 4;
          const isHigh = rank >= 14;
          const isBombRisk = rank <= 15 && count === 4;
          const isJokerActive = rank >= 16 && count > 0;
          const cellClass = [
            'counter-cell',
            count === 0 ? 'is-zero' : '',
            isHigh ? 'is-high' : '',
            isBombRisk ? 'is-bomb-risk' : '',
            isJokerActive ? (rank === 17 ? 'is-big-joker' : 'is-small-joker') : ''
          ]
            .filter(Boolean)
            .join(' ');

          return (
            <div key={rank} className={cellClass}>
              <span className="counter-cell__rank">{rankName(rank)}</span>
              <strong className="counter-cell__count">{count}</strong>
              <span className="counter-cell__pips" aria-hidden="true">
                {Array.from({ length: maxCount }, (_, idx) => (
                  <i key={idx} className={idx < count ? 'is-filled' : undefined} />
                ))}
              </span>
            </div>
          );
        })}
      </div>

      <p className="counter-note">
        数字为你手牌以外尚未打出的张数（含对手手牌及未归属底牌，不含你的手牌）。
      </p>
    </div>
  );
}

function HistoryPanel({ actions, players, playerId }: HistoryPanelProps) {
  const landlordId = players.find((player) => player.is_landlord)?.id;

  return (
    <div className="history-list">
      {actions.length ? (
        [...actions].reverse().map((action, index) => {
          const isPlay = Boolean(action.cards?.length);
          const isPass = action.type === 'pass';
          const isBomb = action.hand_type === '炸弹' || action.hand_type === '王炸';
          const isLatest = index === 0;
          const isMe = Boolean(action.player_id && action.player_id === playerId);
          const isLandlord = Boolean(action.player_id && action.player_id === landlordId);
          const sortedCards = isPlay ? sortPlayedCards(action.cards ?? []) : [];
          const itemClass = [
            'history-item',
            isPlay ? 'history-item--play' : isPass ? 'history-item--pass' : 'history-item--meta',
            isLatest ? 'is-latest' : '',
            isBomb ? 'is-bomb' : ''
          ]
            .filter(Boolean)
            .join(' ');

          return (
            <div className={itemClass} key={index}>
              <div className="history-item__head">
                <span className="history-item__actor">
                  <span className="history-item__name">{action.player_name || '系统'}</span>
                  {isLandlord ? <em className="history-tag history-tag--landlord">地主</em> : null}
                  {isMe ? <em className="history-tag history-tag--me">我</em> : null}
                  {isLatest ? <em className="history-tag history-tag--latest">最新</em> : null}
                </span>
                <strong className="history-item__label">
                  {action.label || (isPass ? '不出' : action.hand_type || '出牌')}
                </strong>
              </div>
              {sortedCards.length ? (
                <div className={`history-cards${sortedCards.length > 1 ? ' history-cards--fan' : ''}`}>
                  {sortedCards.map((card, i) => (
                    <Card key={`${card.suit}_${card.rank}_${i}`} card={card} size="mini" />
                  ))}
                </div>
              ) : null}
            </div>
          );
        })
      ) : (
        <p className="empty-text">暂无动作</p>
      )}
    </div>
  );
}

function drawerTitle(drawer: UtilityDrawer): string {
  return (
    { counter: '记牌器', history: '动作历史', rules: '玩法说明', none: '' } satisfies Record<
      UtilityDrawer,
      string
    >
  )[drawer];
}

function rankName(rank: number): string {
  if (rank === 16) return '小王';
  if (rank === 17) return '大王';
  if (rank === 15) return '2';
  if (rank === 14) return 'A';
  if (rank === 13) return 'K';
  if (rank === 12) return 'Q';
  if (rank === 11) return 'J';
  return String(rank);
}
