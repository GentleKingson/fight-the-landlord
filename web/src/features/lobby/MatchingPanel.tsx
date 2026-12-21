import { useEffect, useState } from 'react';
import { MsgType } from '../../protocol/types';
import { useAppStore } from '../../stores/appStore';
import type { LobbyProps } from './Lobby';

const LONG_MATCH_WAIT_SECONDS = 30;

export function MatchingPanel({ socket }: LobbyProps) {
  const mode = useAppStore((state) => state.matchMode);
  const cancelling = useAppStore((state) => state.cancellingMatch);
  const connected = useAppStore((state) => state.connected);
  const botFill = useAppStore((state) => state.botFill);
  const pending = useAppStore((state) => state.botChoicePending);
  const [started] = useState(() => Date.now());
  const [now, setNow] = useState(started);
  const elapsed = Math.floor((now - started) / 1000);
  const countdown = mode === 'online' && typeof botFill === 'number';
  const remaining = countdown ? Math.ceil((botFill - now) / 1000) : 0;
  const disabled = !connected || cancelling || pending || (countdown && remaining <= 0);

  useEffect(() => {
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), countdown ? 100 : 1000);
    return () => {
      window.clearInterval(timer);
    };
  }, [countdown]);

  function choose(type: typeof MsgType.FillBots | typeof MsgType.HumansOnly) {
    if (socket.send(type)) {
      useAppStore.setState({ botChoicePending: true, error: '' });
    } else {
      useAppStore.getState().setError('请求未发送，请连接恢复后重试');
    }
  }

  function status() {
    if (cancelling) return '正在确认取消，请稍候…';
    if (mode === 'practice') {
      return elapsed >= LONG_MATCH_WAIT_SECONDS ? '准备时间较长，请刷新页面恢复服务器状态。' : '正在安排两位电脑牌友。';
    }
    if (pending) return '正在确认选择…';
    if (botFill === 'humans_only') return '仅匹配真人，正在等待牌友。';
    if (!countdown) return '正在寻找牌友，请稍候。';
    return remaining > 0 ? `真人还未凑齐，${remaining} 秒后自动补入人机。` : '正在安排人机补位…';
  }

  return (
    <section className="state-panel">
      <div className="match-deck" aria-hidden="true">
        <span className="card-back" />
        <span className="card-back" />
        <span className="card-back" />
      </div>
      <h2>{mode === 'practice' ? '正在准备人机对局' : '正在匹配在线玩家'}</h2>
      <p className="match-elapsed">已等待 {elapsed} 秒</p>
      <p role="status">{status()}</p>
      {mode === 'online' && botFill !== null && (
        <div className="match-choices">
          {countdown && (
            <button className="secondary-action" disabled={disabled} onClick={() => choose(MsgType.HumansOnly)}>
              仅匹配真人
            </button>
          )}
          <button className="primary-action" disabled={disabled} onClick={() => choose(MsgType.FillBots)}>
            立即人机补位
          </button>
        </div>
      )}
      {mode === 'online' ? (
        <button
          className="secondary-action"
          disabled={disabled}
          onClick={() => {
            if (socket.send(MsgType.CancelMatch)) {
              useAppStore.setState({ cancellingMatch: true });
            } else {
              useAppStore.getState().setError('取消请求未发送，请连接恢复后重试');
            }
          }}
        >
          取消匹配
        </button>
      ) : elapsed >= LONG_MATCH_WAIT_SECONDS ? (
        <p>若始终未进入牌桌，请刷新页面恢复服务器状态。</p>
      ) : null}
    </section>
  );
}
