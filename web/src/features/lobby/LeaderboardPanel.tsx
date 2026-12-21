import { useLayoutEffect, useRef, useState } from 'react';
import { MsgType } from '../../protocol/types';
import type { LeaderboardPeriod } from '../../stores/types';
import { useAppStore } from '../../stores/appStore';
import { Icon } from '../../shared/ui/Icon';
import { useLobbyRequest } from './useLobbyRequest';
import { PlayerAvatar } from '../table/PlayerAvatar';
import selfAvatar from '../../assets/riviera-09.webp';
import type { LobbyProps } from './Lobby';

const BOARD_PERIODS = {
  total: { title: '总榜', scope: '累计', basis: '所有已结算的正式局' },
  daily: { title: '日榜', scope: '今日', basis: '香港时间今日 00:00 起结算的正式局' },
  weekly: { title: '周榜', scope: '本周', basis: '香港时间本周一 00:00 起结算的正式局' }
};

export function LeaderboardPanel({ socket }: LobbyProps) {
  const [period, setPeriod] = useState<LeaderboardPeriod>('total');
  const { title, scope, basis } = BOARD_PERIODS[period];
  const { status, retry } = useLobbyRequest(socket, MsgType.GetLeaderboard, MsgType.LeaderboardResult, true, period);
  const entries = useAppStore((state) => state.leaderboard[period]);
  const playerId = useAppStore((state) => state.playerId);
  const isLoading = status === '正在加载…';
  const showBoard = entries.length > 0 && (!status || isLoading);
  const listRef = useRef<HTMLDivElement | null>(null);

  useLayoutEffect(() => {
    const listEl = listRef.current;
    if (!listEl) {
      return;
    }
    const meRow = listEl.querySelector<HTMLElement>('.ranking-row.is-me');
    if (!meRow) {
      listEl.scrollTop = 0;
      return;
    }
    const maxScrollTop = Math.max(0, listEl.scrollHeight - listEl.clientHeight);
    if (maxScrollTop <= 0) {
      listEl.scrollTop = 0;
      return;
    }
    const rowTop = meRow.offsetParent === listEl ? meRow.offsetTop : meRow.offsetTop - listEl.offsetTop;
    const centerOffset = Math.max(0, (listEl.clientHeight - meRow.offsetHeight) / 2);
    listEl.scrollTop = Math.min(maxScrollTop, Math.max(0, Math.round(rowTop - centerOffset)));
  }, [showBoard, period, playerId]);

  return (
    <section className="sub-panel sub-panel--leaderboard">
      <header className="sub-panel__head">
        <div className="sub-panel__title">
          <h2>正式局{title}</h2>
          <p>{basis} · 按净积分列出前 30 名</p>
        </div>
        <button
          type="button"
          className={`secondary-action sub-panel__reload${isLoading ? ' is-loading' : ''}`}
          onClick={retry}
        >
          <Icon name="refresh" />
          <span>重新加载</span>
        </button>
      </header>

      <div className="ranking-periods" role="group" aria-label="榜单周期">
        {(['total', 'daily', 'weekly'] as const).map((key) => (
          <button key={key} type="button" aria-pressed={period === key} onClick={() => setPeriod(key)}>
            {BOARD_PERIODS[key].title}
          </button>
        ))}
      </div>
      {showBoard ? (
        <div className="ranking-board" aria-busy={isLoading}>
          <div className="ranking-head" aria-hidden="true">
            <span>排名</span>
            <span>玩家</span>
            <span>{scope}胜场 / 胜率</span>
            <span>{scope}净积分</span>
          </div>
          <div className="ranking-list" ref={listRef}>
            {entries.map((entry, index) => {
              const rank = entry.rank || index + 1;
              const isMe = Boolean(playerId && entry.player_id === playerId);
              const wins = entry.wins ?? 0;
              const winRate = Number.isFinite(entry.win_rate) ? entry.win_rate : 0;
              return (
                <div
                  className={`ranking-row${isMe ? ' is-me' : ''}${rank <= 3 ? ` is-top-${rank}` : ''}`}
                  key={`${entry.player_id}_${index}`}
                >
                  <span className={`ranking-rank${rank <= 3 ? ' ranking-medal' : ''}`}>{rank <= 3 ? rank : `#${rank}`}</span>
                  <div className="ranking-player">
                    <PlayerAvatar name={entry.player_name} src={selfAvatar} />
                    <strong>{entry.player_name}</strong>
                    {isMe ? <small className="me-tag">我</small> : null}
                  </div>
                  <span className="ranking-meta">
                    {wins} 胜 · 胜率 {winRate.toFixed(1)}%
                  </span>
                  <em>{entry.score} 分</em>
                </div>
              );
            })}
          </div>
        </div>
      ) : isLoading ? (
        <div className="ranking-skeleton" role="status">
          <span>{status}</span>
          {[1, 2, 3, 4, 5].map((row) => (
            <div key={row} className="ranking-row" aria-hidden="true">
              <span className="ranking-rank" /><span className="ranking-player" />
              <span className="ranking-meta" /><em />
            </div>
          ))}
        </div>
      ) : status ? (
        <div className="sub-panel__state is-error" role="status"><p>{status}</p></div>
      ) : (
        <div className="sub-panel__state">
          <span className="state-emblem" aria-hidden="true">
            <Icon name="rank" />
          </span>
          <strong>榜单虚位以待</strong>
          <p className="empty-text">尚无玩家积分记录，完成正式局后再来查看</p>
        </div>
      )}
    </section>
  );
}
