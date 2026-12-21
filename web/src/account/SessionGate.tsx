import { useEffect, useState } from 'react';
import { App } from '../App';
import { useAppStore } from '../stores/appStore';
import { account, finishLogin, type AccountResponse } from './api';
import { AccountPanel } from './AccountPanel';
import { parsePairURL } from './QR';
import { OpenAccount } from './entry';
import './session.css';

type View = 'loading' | 'play' | 'login' | 'takeover' | 'paused' | 'external' | 'error';

export function SessionGate({ scan }: { scan: string | null }) {
  const [view, setView] = useState<View>(scan ? 'external' : 'loading');
  const [panel, setPanel] = useState(scan || '');
  const [profile, setProfile] = useState<AccountResponse>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const phase = useAppStore((state) => state.phase);
  const ready = useAppStore((state) => state.connected && !state.syncing && !!state.playerId);

  useEffect(() => {
    let stopped = false;
    async function start(initial: boolean) {
      const me = await account('me');
      if (stopped) return;
      setProfile(me);
      if (initial && !me.player && !me.signedOut) {
        await account('guest');
        if (!stopped) setView('play');
      } else if (!me.player) setView('login');
      else setView(initial ? 'play' : 'takeover');
    }
    function report(reason: unknown) {
      if (!stopped) {
        setError(reason instanceof Error ? reason.message : '无法读取账号');
        setView('error');
      }
    }
    function paused(event: Event) {
      const code = (event as CustomEvent<number>).detail;
      setError('');
      if (code === 4003) {
        setView('login');
      } else {
        setView('paused');
        void start(false).catch(report);
      }
    }
    function scanHere() {
      const id = parsePairURL(location.href);
      if (id) {
        history.replaceState(null, '', '/');
        setPanel(id);
      }
    }
    const changes = 'BroadcastChannel' in window ? new BroadcastChannel('ddz-session') : null;
    if (changes)
      changes.onmessage = () => {
        setPanel('');
        setView('paused');
        void start(false).catch(report);
      };
    window.addEventListener('ddz-paused', paused);
    window.addEventListener('hashchange', scanHere);
    if (!scan) {
      // Serialize first use across tabs sharing one cookie jar.
      const opening = navigator.locks
        ? navigator.locks.request('ddz-start', () => (stopped ? undefined : start(true)))
        : start(true);
      void opening.catch(report);
    }
    return () => {
      stopped = true;
      changes?.close();
      window.removeEventListener('ddz-paused', paused);
      window.removeEventListener('hashchange', scanHere);
    };
  }, [scan]);

  useEffect(() => {
    if (!ready || view !== 'play') return;
    let stopped = false;
    async function check() {
      const me = await account('me');
      if (stopped) return;
      if (me.player !== useAppStore.getState().playerId) {
        location.reload();
        return;
      }
      if (phase === 'lobby' && me.pending && !me.reminded) setPanel((active) => active || 'reminder');
    }
    const refresh = () =>
      void check().catch((reason) => {
        if (!stopped)
          useAppStore.getState().setError(reason instanceof Error ? reason.message : '无法更新登录状态');
      });
    if (phase === 'lobby') refresh();
    const timer = window.setInterval(refresh, 300000);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [ready, phase, view]);

  async function enter() {
    setBusy(true);
    setError('');
    try {
      if (view === 'login') await account('guest');
      else {
        await account('takeover', { version: profile?.version });
        location.reload();
        return;
      }
      finishLogin();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : '登录失败');
      if (view === 'takeover') setView('error');
      setBusy(false);
    }
  }
  return (
    <OpenAccount.Provider value={setPanel}>
      {view === 'play' ? (
        <App />
      ) : (
        <div className="app-shell" data-scene="lobby">
          <main className="session-choice">
            {view === 'loading' && <p role="status">正在连接…</p>}
            {view === 'external' && (
              <>
                <h1>设备授权</h1>
                <button className="primary-action" onClick={() => location.reload()}>
                  返回游戏
                </button>
              </>
            )}
            {view === 'login' && (
              <>
                <h1>斗地主</h1>
                <button className="primary-action" onClick={() => setPanel('login')}>
                  登录已有账号
                </button>
                <button className="secondary-action" disabled={busy} onClick={() => void enter()}>
                  游客开玩
                </button>
              </>
            )}
            {(view === 'takeover' || view === 'paused') && (
              <>
                <h1>游戏已在其他页面打开</h1>
                {profile?.player && (
                  <span>
                    {profile.name} · UID {profile.uid}
                  </span>
                )}
                {view === 'takeover' && (
                  <>
                    <p>接管后，原页面将停止操作。正在匹配时将取消排队。</p>
                    <button className="primary-action" disabled={busy} onClick={() => void enter()}>
                      接管游戏
                    </button>
                    <button className="account-link" onClick={() => setView('paused')}>
                      取消
                    </button>
                  </>
                )}
                {view === 'paused' && (
                  <button className="primary-action" onClick={() => location.reload()}>
                    返回游戏
                  </button>
                )}
                <button className="secondary-action" onClick={() => setPanel('home')}>
                  账号管理
                </button>
              </>
            )}
            {error && <p role="alert">{error}</p>}
            {view === 'error' && (
              <button className="primary-action" onClick={() => location.reload()}>
                重新连接
              </button>
            )}
          </main>
        </div>
      )}
      {panel && <AccountPanel key={panel} initial={panel} onClose={() => setPanel('')} />}
    </OpenAccount.Provider>
  );
}
