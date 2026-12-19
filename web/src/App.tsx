import { useEffect, useMemo, useState } from 'react';
import { preload } from 'react-dom';
import tableSmall from './assets/scene-table-960.avif';
import tableWide from './assets/scene-table-1600.avif';
import tablePortrait from './assets/scene-table-portrait-900.avif';
import { cardSoundUrls } from './audio/cardSounds';
import { connectBackgroundMusic } from './audio/backgroundMusic';
import { connectGameAudio } from './audio/connectGameAudio';
import { Lobby } from './features/lobby/Lobby';
import { GameResult } from './features/table/GameResult';
import { GameTable } from './features/table/GameTable';
import { resolveBackgroundScene } from './shared/ui/backgroundScene';
import { isReady, useAppStore } from './stores/appStore';
import { createGameSocket, type GameSocket } from './transport/wsClient';

const ERROR_TOAST_DURATION_MS = 5000;
const CONFIRMED_SUBMISSION_DURATION_MS = 3000;

/** Props for the root application component. */
export interface AppProps {
  demo?: string | null;
}

interface ConfigResponse {
  collect_training_data?: boolean;
}

interface ConnectionStateProps {
  error: string;
}

/** Root application shell coordinating WebSocket lifecycle, audio, and active scene views. */
export function App({ demo = null }: AppProps) {
  const [collecting, setCollecting] = useState(false);
  useEffect(() => {
    fetch('/api/config')
      .then((response) => (response.ok ? (response.json() as Promise<ConfigResponse>) : null))
      .then((config) => {
        setCollecting(config?.collect_training_data === true);
      })
      .catch(() => {
        // Optional config endpoint may be unavailable in demo or offline contexts.
      });
  }, []);
  const socket = useMemo<GameSocket>(() => createGameSocket(), []);
  const phase = useAppStore((state) => state.phase);
  const endView = useAppStore((state) => state.endView);
  const connected = useAppStore(isReady);
  const syncing = useAppStore((state) => state.syncing);
  const sessionReplaced = useAppStore((state) => state.sessionReplaced);
  const error = useAppStore((state) => state.error);
  const submission = useAppStore((state) => state.submission);
  const submissionMessage = useAppStore((state) => state.submissionMessage);
  const maintenance = useAppStore((state) => state.maintenance);
  const settlement = phase === 'game_over' && endView === 'result';
  const scene = phase === 'game_over' && !settlement ? 'table' : resolveBackgroundScene(phase);

  useEffect(() => {
    if (demo || (scene !== 'lobby' && scene !== 'waiting')) return;
    const highResLandscape = window.matchMedia?.('(orientation: landscape) and (min-resolution: 2dppx)').matches;
    const table = window.matchMedia?.('(orientation: portrait)').matches ? tablePortrait
      : window.innerWidth >= 961 || highResLandscape ? tableWide : tableSmall;
    preload(table, { as: 'image', type: 'image/avif', fetchPriority: 'low' });
    preload(cardSoundUrls.deal, { as: 'fetch', crossOrigin: 'anonymous', fetchPriority: 'low' });
  }, [demo, scene]);

  useEffect(() => connectGameAudio(socket), [socket]);
  useEffect(() => connectBackgroundMusic(), []);

  // Mobile keyboards can resize only the visual viewport, leaving fixed drawers behind.
  useEffect(() => {
    const viewport = window.visualViewport;
    if (!viewport) return;
    const update = () => {
      const root = document.documentElement;
      root.style.setProperty('--visible-height', `${viewport.height}px`);
      root.style.setProperty(
        '--keyboard-inset',
        `${Math.max(0, window.innerHeight - viewport.height - viewport.offsetTop)}px`
      );
    };
    update();
    viewport.addEventListener('resize', update);
    viewport.addEventListener('scroll', update);
    return () => {
      viewport.removeEventListener('resize', update);
      viewport.removeEventListener('scroll', update);
      document.documentElement.style.removeProperty('--visible-height');
      document.documentElement.style.removeProperty('--keyboard-inset');
    };
  }, []);

  useEffect(() => {
    if (submission !== 'confirmed') return;
    const timeout = window.setTimeout(() => {
      useAppStore.setState({ submission: 'idle', submissionMessage: '' });
    }, CONFIRMED_SUBMISSION_DURATION_MS);
    return () => {
      window.clearTimeout(timeout);
    };
  }, [submission, submissionMessage]);

  useEffect(() => {
    if (!connected || !error) return;

    const timeout = window.setTimeout(() => {
      useAppStore.getState().setError('');
    }, ERROR_TOAST_DURATION_MS);

    return () => {
      window.clearTimeout(timeout);
    };
  }, [connected, error]);

  useEffect(() => {
    if (demo) return;
    socket.connect();
    return () => {
      socket.close();
    };
  }, [demo, socket]);

  return (
    <div className="app-shell" data-scene={scene}>
      {collecting ? (
        <div className="collection-notice" role="status">
          本服务已启用训练数据采集：记录匿名牌局、操作及胜负；不记录昵称、聊天或重连令牌。
        </div>
      ) : null}
      {connected && !error && submissionMessage && !['bidding', 'playing'].includes(phase) ? (
        <div
          className="submission-notice connection-toast"
          data-state={submission}
          role={submission === 'rejected' ? 'alert' : 'status'}
        >
          <span>{submissionMessage}</span>
          {submission !== 'pending' && submission !== 'unknown' ? (
            <button
              onClick={() => {
                useAppStore.setState({ submission: 'idle', submissionMessage: '' });
              }}
            >
              关闭提示
            </button>
          ) : null}
        </div>
      ) : null}
      {maintenance ? <div className="maintenance-banner">服务器维护中，暂时无法开始新对局</div> : null}
      {!connected && !demo && (sessionReplaced || !['bidding', 'playing'].includes(phase)) ? (
        <ConnectionState
          error={
            sessionReplaced
              ? '此账号已在另一个页面继续游戏，本页面已停止重连。如需在此继续，请重新加载页面。'
              : syncing ? '正在同步游戏状态…' : error
          }
        />
      ) : null}
      {connected && error ? (
        <div className="connection-toast" role="alert">
          <span>{error}</span>
          <button
            onClick={() => {
              useAppStore.getState().setError('');
            }}
          >
            关闭
          </button>
        </div>
      ) : null}
      {settlement ? (
        <GameResult socket={socket} />
      ) : phase === 'dealing' || phase === 'bidding' || phase === 'playing' || phase === 'game_over' ? (
        <GameTable socket={socket} />
      ) : (
        <Lobby socket={socket} />
      )}
    </div>
  );
}

function ConnectionState({ error }: ConnectionStateProps) {
  return (
    <div className="connection-toast" role="status">
      {!error ? <span className="spinner" /> : null}
      <span>{error || '正在连接服务器...'}</span>
    </div>
  );
}
