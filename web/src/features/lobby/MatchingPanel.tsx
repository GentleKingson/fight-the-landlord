import { useEffect, useState } from 'react';
import { MsgType } from '../../protocol/types';
import { useAppStore } from '../../stores/appStore';
import type { LobbyProps } from './Lobby';

const LONG_MATCH_WAIT_SECONDS = 30;

export function MatchingPanel({ socket }: LobbyProps) {
  const mode = useAppStore((state) => state.matchMode);
  const cancelling = useAppStore((state) => state.cancellingMatch);
  const connected = useAppStore((state) => state.connected);
  const [started] = useState(() => Date.now());
  const [elapsed, setElapsed] = useState(0);

  useEffect(() => {
    const timer = window.setInterval(() => {
      setElapsed(Math.floor((Date.now() - started) / 1000));
    }, 1000);
    return () => {
      window.clearInterval(timer);
    };
  }, [started]);

  return (
    <section className="state-panel">
      <span className="spinner spinner--large" aria-hidden="true" />
      <h2>{mode === 'practice' ? '正在准备人机对局' : '正在匹配在线玩家'}</h2>
      <p>已等待 {elapsed} 秒</p>
      <p role="status">
        {cancelling
          ? '正在确认取消，请稍候…'
          : elapsed >= LONG_MATCH_WAIT_SECONDS
            ? mode === 'online'
              ? '等待时间较长，可取消匹配后重试或选择人机练习。'
              : '准备时间较长，请刷新页面恢复服务器状态。'
            : mode === 'practice'
              ? '正在安排两位电脑牌友。'
              : '正在寻找牌友，请稍候。'}
      </p>
      {mode === 'online' ? (
        <button
          className="secondary-action"
          disabled={!connected || cancelling}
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
