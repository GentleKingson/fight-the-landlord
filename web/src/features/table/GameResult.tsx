import { useEffect, useRef } from 'react';
import { MsgType } from '../../protocol/types';
import { springFeedback } from '../../shared/resultPresentation';
import { resolveSettlementOutcome } from '../../shared/ui/backgroundScene';
import { useAppStore } from '../../stores/appStore';
import type { GameSocket } from '../../transport/wsClient';

/** Props for the round settlement view. */
export interface GameResultProps {
  socket: GameSocket;
}

/** Displays round settlement scores, outcome summary, and rematch/review actions. */
export function GameResult({ socket }: GameResultProps) {
  const matchMode = useAppStore((state) => state.matchMode);
  const playerId = useAppStore((state) => state.playerId);
  const winnerId = useAppStore((state) => state.winnerId);
  const winnerName = useAppStore((state) => state.winnerName);
  const winnerIsLandlord = useAppStore((state) => state.winnerIsLandlord);
  const finalMultiplier = useAppStore((state) => state.finalMultiplier);
  const scores = useAppStore((state) => state.scores);
  const snapshot = useAppStore((state) => state.endSnapshot);
  const spring = springFeedback(snapshot?.springType);
  const reviewEndTable = useAppStore((state) => state.reviewEndTable);
  const outcome = resolveSettlementOutcome(playerId, winnerId, winnerIsLandlord, scores);
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    heading.current?.focus();
  }, []);

  function playAgain() {
    const state = useAppStore.getState();
    if (state.phase === 'matching') return;
    if (socket.send(state.matchMode === 'practice' ? MsgType.PracticeMatch : MsgType.QuickMatch)) {
      state.leaveLocalRoom();
      useAppStore.setState({ phase: 'matching', error: '' });
    } else {
      state.setError('匹配请求发送失败，请等待连接恢复后重试');
    }
  }

  return (
    <main className="result-screen" data-outcome={outcome}>
      <section className="result-panel">
        <header className="result-heading">
          <span className="result-badge">
            {winnerIsLandlord ? '地主获胜' : '农民获胜'}{spring && ` · ${spring.label}`}
          </span>
          <h1 ref={heading} tabIndex={-1}>
            {outcome === 'victory' ? '你赢了' : outcome === 'defeat' ? '你输了' : '本局结束'}
          </h1>
          <p>
            {winnerName || '获胜玩家'} · {winnerIsLandlord ? '地主' : '农民'}获胜
          </p>
          <p>{spring && `${spring.reason} · `}最终倍数 x{finalMultiplier || 1}</p>
        </header>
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
                  {score.score >= 0 ? '+' : ''}
                  {score.score}
                </strong>
              </div>
            ))}
        </div>
        <div className="result-actions">
          <button className="primary-action" onClick={playAgain}>
            {matchMode === 'practice' ? '再练一局' : '重新匹配'}
          </button>
          <div className="room-actions">
            {snapshot ? (
              <button className="secondary-action" onClick={reviewEndTable}>
                查看本局牌面
              </button>
            ) : null}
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
