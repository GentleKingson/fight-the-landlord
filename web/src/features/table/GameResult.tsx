import { useEffect, useRef, useState } from 'react';
import { springFeedback } from '../../shared/resultPresentation';
import { AnimatedNumber } from '../../shared/ui/AnimatedNumber';
import { resolveSettlementOutcome } from '../../shared/ui/backgroundScene';
import { isReady, sendMatch, useAppStore } from '../../stores/appStore';
import type { GameSocket } from '../../transport/wsClient';

/** Props for the round settlement view. */
export interface GameResultProps {
  socket: GameSocket;
}

/** Displays round settlement scores, outcome summary, and rematch/review actions. */
export function GameResult({ socket }: GameResultProps) {
  const ready = useAppStore(isReady);
  const matchMode = useAppStore((state) => state.matchMode);
  const casual = useAppStore((state) => state.matchMode === 'practice' && state.practiceTier === 'casual');
  const snapshot = useAppStore((state) => state.endSnapshot);
  const reviewEndTable = useAppStore((state) => state.reviewEndTable);
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    heading.current?.focus();
  }, []);

  if (!snapshot) return null;
  const { playerId, winnerId, winnerName, winnerIsLandlord, scores } = snapshot;
  const outcome = resolveSettlementOutcome(playerId, winnerId, winnerIsLandlord, scores);
  const spring = springFeedback(snapshot.springType);

  function playAgain() {
    const state = useAppStore.getState();
    if (state.phase === 'matching') return;
    if (sendMatch(socket, state.matchMode)) {
      state.leaveLocalRoom('matching');
    } else {
      state.setError('匹配请求发送失败，请等待连接恢复后重试');
    }
  }

  return (
    <main className="result-screen" data-outcome={outcome}>
      <section className="result-panel">
        <header className="result-heading">
          <span className="result-badge">
            {winnerIsLandlord ? '地主获胜' : '农民获胜'}
            {spring && <strong className="result-spring">{spring.label}</strong>}
          </span>
          <h1 ref={heading} tabIndex={-1}>
            {outcome === 'victory' ? '你赢了' : outcome === 'defeat' ? '你输了' : '本局结束'}
          </h1>
          <p role="status">
            {winnerName || '获胜玩家'}出完手牌 · {snapshot.ranked ? (
              snapshot.gameId ? <PointsStatus key={snapshot.gameId} gameId={snapshot.gameId} /> : '正式局 · 暂无法确认到账'
            ) : casual ? '休闲模式 · 不计入排行榜' : '练习局，不计入战绩和积分'}
          </p>
        </header>
        <section className="result-breakdown" aria-label="计分明细">
          <strong>最终倍数 x{snapshot.finalMultiplier}</strong>
          <p>底分 {snapshot.baseScore} · 叫抢 ×{snapshot.bidMultiplier} · 普通炸弹 {snapshot.bombCount} 次 · 王炸 {snapshot.rocketCount} 次 · {spring ? `${spring.label}（${spring.reason}）` : '无春天'}</p>
        </section>
        <div className="score-list">
          {[...scores]
            .sort((a, b) => Number(b.player_id === playerId) - Number(a.player_id === playerId))
            .map((score) => (
              <div className={`score-row${score.player_id === playerId ? ' is-me' : ''}`} key={score.player_id}>
                <span>
                  {score.player_name}
                  {score.player_id === playerId ? '（我）' : ''}
                </span>
                <strong className={score.score >= 0 ? 'is-positive' : 'is-negative'}>
                  {score.player_id === playerId ? (
                    <AnimatedNumber value={score.score} prefix={score.score >= 0 ? '+' : ''} delay={320} />
                  ) : score.score >= 0 ? `+${score.score}` : score.score}
                </strong>
              </div>
            ))}
        </div>
        <div className="result-actions">
          <button className="primary-action" disabled={!ready} onClick={playAgain}>
            {matchMode === 'practice' ? '再练一局' : '重新匹配'}
          </button>
          <div className="room-actions">
            <button className="secondary-action" onClick={reviewEndTable}>
              查看本局牌面
            </button>
            <button
              className="secondary-action"
              onClick={() => {
                useAppStore.getState().leaveLocalRoom();
              }}
            >
              返回大厅
            </button>
          </div>
        </div>
      </section>
    </main>
  );
}

function PointsStatus({ gameId }: { gameId: string }) {
  const [status, setStatus] = useState('正在确认到账');
  useEffect(() => {
    let controller: AbortController | undefined;
    let disposed = false;
    let timer: number | undefined;
    let checking = false;
    let finished = false;

    async function check() {
      if (checking || finished || disposed || document.hidden) return;
      window.clearTimeout(timer);
      checking = true;
      controller = new AbortController();
      const timeout = window.setTimeout(() => controller?.abort(), 10_000);
      try {
        const response = await fetch(`/api/points/${encodeURIComponent(gameId)}`, { signal: controller.signal });
        if (disposed) return;
        finished = response.status === 204 || response.status === 404 || response.status === 401;
        setStatus(response.status === 204 ? '积分已到账' : response.status === 202 ? '积分待到账' : '暂无法确认到账');
      } catch {
        if (!disposed) setStatus('暂无法确认到账');
      } finally {
        window.clearTimeout(timeout);
        checking = false;
        if (!finished && !disposed) timer = window.setTimeout(check, 3000);
      }
    }

    void check();
    document.addEventListener('visibilitychange', check);
    window.addEventListener('online', check);
    return () => {
      disposed = true;
      controller?.abort();
      window.clearTimeout(timer);
      document.removeEventListener('visibilitychange', check);
      window.removeEventListener('online', check);
    };
  }, [gameId]);
  return <>正式局 · {status}</>;
}
