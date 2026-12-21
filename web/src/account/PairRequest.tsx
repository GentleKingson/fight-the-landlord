import { useEffect, useState } from 'react';
import { account, AccountError, finishLogin, type AccountResponse } from './api';
import { QRCode } from './QR';

export interface Pair {
  kind: 'number' | 'scan' | 'qr' | 'join';
  ticket: AccountResponse;
}

export function credentials({ id, key }: AccountResponse) {
  return { id, key };
}

export function message(error: unknown) {
  return error instanceof Error ? error.message : '请求失败，请重试';
}

export async function cancelPair(pair: Pair) {
  try {
    await account('pair/decision', { ...credentials(pair.ticket), approve: false });
  } catch (error) {
    if (!(error instanceof AccountError && error.status === 410)) throw error;
  }
}

interface PairProps {
  pair: Pair;
  temporary: boolean;
  run: (action: () => Promise<void>) => void;
  approved: () => void;
  refresh: () => void;
  cancel: () => void;
}

export function PairRequest({ pair, temporary, run, approved, refresh, cancel }: PairProps) {
  const { ticket, kind } = pair;
  const source = kind === 'number' || kind === 'scan';
  const [status, setStatus] = useState<AccountResponse>();
  const [error, setError] = useState('');
  const [terminated, setTerminated] = useState(false);
  const [now, setNow] = useState(Date.now);
  const seconds = Math.max(0, Math.ceil((ticket.expires - now) / 1000));
  const expired = !seconds || terminated;
  const ready = status?.state === 'approved';
  const pending = status?.state === 'pending';

  useEffect(() => {
    if (expired) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [expired]);

  // Freeze the version shown for confirmation until the server requests a new decision.
  useEffect(() => {
    if (expired || ready) return;
    let disposed = false;
    let timer: number;
    async function poll() {
      if (!document.hidden) {
        try {
          const next = await account('pair/status', credentials(ticket));
          if (disposed) return;
          setStatus(next);
          setError('');
          if (next.state === 'approved') return;
        } catch (reason) {
          if (disposed) return;
          setError(message(reason));
          if (reason instanceof AccountError && [401, 403, 410].includes(reason.status)) {
            setTerminated(true);
            return;
          }
        }
      }
      if (!disposed) timer = window.setTimeout(poll, 2000);
    }
    void poll();
    return () => {
      disposed = true;
      window.clearTimeout(timer);
    };
  }, [ticket, expired, ready]);

  async function claim() {
    if (!status) return;
    try {
      await account('pair/claim', { ...credentials(ticket), temporary, version: status.version || '' });
      finishLogin();
    } catch (reason) {
      if (reason instanceof AccountError && reason.status === 409) setStatus(undefined);
      throw reason;
    }
  }

  async function approve() {
    await account('pair/decision', { ...credentials(ticket), approve: true });
    approved();
  }

  return (
    <>
      {!expired && (
        <>
          {kind === 'number' && !pending && (
            <>
              <p className="account-note">请在新设备选择「登录已有账号」，输入以下配对码。</p>
              <code className="account-secret account-digits">{ticket.code}</code>
            </>
          )}
          {kind === 'qr' && !ready && (
            <>
              <p className="account-note">用已登录的手机相机或游戏内的「扫一扫」扫码。</p>
              <QRCode id={ticket.id} />
            </>
          )}
          <div className="account-row">
            <strong>请求标识 {ticket.id.slice(0, 6)}</strong>
            <span className="account-note">{seconds} 秒后过期</span>
          </div>
          {source && pending && status && (
            <>
              <strong>{status.label}</strong>
              <p className="account-note">申请时间 {new Date(status.started).toLocaleString('zh-CN')}</p>
              <p className="account-alert">请核对两端的请求标识，只允许自己的设备登录。</p>
              <button className="primary-action" onClick={() => run(approve)}>
                允许
              </button>
            </>
          )}
          {!source && !ready && (
            <p role="status" className="account-note">
              等待已登录设备确认…
            </p>
          )}
          {!source && ready && status && (
            <>
              <strong>
                {status.name} · UID {status.uid}
              </strong>
              {status.version && (
                <p className="account-alert">
                  另一页面正在游戏。接管后原页面将停止操作，匹配中的排队会取消。
                </p>
              )}
              <button className="primary-action" onClick={() => run(claim)}>
                {status.version ? '登录并接管' : '确认登录'}
              </button>
            </>
          )}
        </>
      )}
      {error && (
        <p className="account-alert" role="alert">
          {error}
        </p>
      )}
      {expired && !error && <p role="status">配对码已过期，请重新获取。</p>}
      {(kind === 'number' || kind === 'qr') && !ready && (
        <button className="secondary-action" onClick={refresh}>
          {kind === 'qr' ? '刷新二维码' : '重新生成'}
        </button>
      )}
      <button className="account-link" onClick={cancel}>
        {source && pending && !expired ? '拒绝' : '取消'}
      </button>
    </>
  );
}
