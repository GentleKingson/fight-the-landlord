import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import selfAvatar from '../assets/riviera-09.webp';
import { PlayerAvatar } from '../features/table/PlayerAvatar';
import { Icon } from '../shared/ui/Icon';
import { useAppStore } from '../stores/appStore';
import { account, finishLogin, type AccountResponse } from './api';
import { cancelPair, credentials, message, PairRequest, type Pair } from './PairRequest';
import { Scanner } from './QR';
import './account.css';

const titles = {
  home: '账号管理',
  edit: '编辑昵称',
  connect: '连接新设备',
  scan: '扫一扫',
  switch: '切换账号',
  login: '登录已有账号',
  recovery: '账号恢复码',
  reminder: '保存恢复码',
  find: '找回账号',
  save: '保存新恢复码',
  devices: '已登录设备',
  logout: '退出登录',
  authorize: '授权登录',
  approved: '已允许登录',
  remove: '移除设备'
};
type Screen = keyof typeof titles;
type Page =
  | { screen: Exclude<Screen, 'save' | 'remove'> }
  | { screen: 'save'; ticket: AccountResponse; finding: boolean }
  | { screen: 'remove'; id?: string; label: string }
  | { screen: 'pair'; pair: Pair };

function Copy({ value, label }: { value: string; label: string }) {
  const [result, setResult] = useState('');
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setResult('已复制');
    } catch {
      setResult('请手动复制');
    }
  }
  return (
    <button className="account-link" type="button" onClick={copy}>
      <Icon name="copy" />
      <span role="status">{result || label}</span>
    </button>
  );
}

function Identity({ me }: { me: AccountResponse }) {
  return (
    <div className="account-row">
      <PlayerAvatar name={me.name} src={selfAvatar} />
      <div className="account-identity">
        <strong>{me.name}</strong>
        <div className="account-note">UID {me.uid}</div>
      </div>
      <Copy value={me.uid} label="复制 UID" />
    </div>
  );
}

function CodeForm({ finding, submit }: { finding: boolean; submit: (code: string) => void }) {
  const [input, setInput] = useState('');
  const code = input.replace(/\s/g, '');
  return (
    <form
      className="account-stack"
      onSubmit={(event) => {
        event.preventDefault();
        if (finding ? code.length > 0 : /^\d{6}$/.test(code)) submit(code);
      }}
    >
      <label>
        {finding ? '原恢复码' : '已登录设备上的六位配对码'}
        <input
          className="account-input"
          inputMode={finding ? 'text' : 'numeric'}
          autoComplete="off"
          spellCheck={false}
          value={input}
          onChange={(event) => setInput(event.target.value)}
        />
      </label>
      <button className="primary-action" disabled={finding ? !code : !/^\d{6}$/.test(code)}>
        {finding ? '验证恢复码' : '申请登录'}
      </button>
    </form>
  );
}

function EditProfile({ name, save }: { name: string; save: (next: string) => void }) {
  const [value, setValue] = useState(name);
  const trimmed = value.trim();
  const valid = trimmed.length > 0 && Array.from(trimmed).length <= 20 && !/\p{Cc}/u.test(trimmed);
  return (
    <form
      className="account-stack"
      onSubmit={(event) => {
        event.preventDefault();
        if (valid) save(trimmed);
      }}
    >
      <label>
        昵称（1–20 个字符）
        <input
          className="account-input"
          value={value}
          onChange={(event) => setValue(event.target.value)}
          aria-invalid={!valid}
        />
      </label>
      <button className="primary-action" disabled={!valid}>
        保存昵称
      </button>
    </form>
  );
}

interface AccountPanelProps {
  initial: string;
  onClose: () => void;
}

export function AccountPanel({ initial, onClose }: AccountPanelProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const [me, setMe] = useState<AccountResponse>();
  const [page, setPage] = useState<Page>({ screen: 'home' });
  const [temporary, setTemporary] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [dismissFailed, setDismissFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const blocked = useAppStore(
    (state) =>
      !state.sessionReplaced && ['matching', 'waiting', 'dealing', 'bidding', 'playing'].includes(state.phase)
  );
  const external = /^[0-9a-f]{32}$/.test(initial);
  const login = page.screen === 'pair' && ['qr', 'join'].includes(page.pair.kind);
  const title = page.screen === 'pair' ? (login ? titles.login : titles.authorize) : titles[page.screen];

  useEffect(() => {
    // A local switch can close its previous socket before the HTTP reply.
    // Keep the active request available for retry if that reply is lost.
    if (busy) return;
    function revoked(event: Event) {
      if ((event as CustomEvent<number>).detail === 4003) onClose();
    }
    window.addEventListener('ddz-paused', revoked);
    return () => window.removeEventListener('ddz-paused', revoked);
  }, [busy, onClose]);

  useLayoutEffect(() => {
    const node = dialog.current!;
    node.showModal();
    return () => node.close();
  }, []);
  useLayoutEffect(() => {
    heading.current?.focus();
    dialog.current!.scrollTop = 0;
  }, [page]);

  useEffect(() => {
    let disposed = false;
    async function load() {
      const profile = await account('me');
      if (disposed) return;
      let next: Page;
      if (external && profile.player) {
        const ticket = await account('pair/join', { id: initial });
        if (disposed) return;
        next = { screen: 'pair', pair: { ticket, kind: 'scan' } };
      } else if (external) next = { screen: 'authorize' };
      else if (!profile.player) next = { screen: 'login' };
      else if (initial === 'login') next = { screen: 'switch' };
      else if (initial === 'connect' || initial === 'reminder') next = { screen: initial };
      else next = { screen: 'home' };
      setMe(profile);
      setPage(next);
    }
    void load().catch((reason) => {
      if (!disposed) setError(message(reason));
    });
    return () => {
      disposed = true;
    };
  }, [attempt, initial, external]);

  function go(next: Page) {
    setDismissFailed(false);
    setError('');
    setPage(next);
  }

  function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError('');
    void action()
      .catch((reason) => setError(message(reason)))
      .finally(() => setBusy(false));
  }

  function leave(close: boolean) {
    run(async () => {
      try {
        if (page.screen === 'pair') await cancelPair(page.pair);
        if (initial === 'reminder') await account('reminder');
      } catch (reason) {
        setDismissFailed(true);
        throw reason;
      }
      if (close || external || initial === 'reminder') onClose();
      else if (login || page.screen === 'find' || (page.screen === 'save' && page.finding))
        go({ screen: 'login' });
      else if (initial === 'connect' || page.screen === 'scan') go({ screen: 'connect' });
      else go({ screen: 'home' });
    });
  }

  function start(kind: Pair['kind'], value?: string) {
    run(async () => {
      if (page.screen === 'pair') await cancelPair(page.pair);
      const ticket =
        kind === 'number' || kind === 'qr'
          ? await account('pair/start', { qr: kind === 'qr' })
          : await account('pair/join', kind === 'scan' ? { id: value } : { code: value });
      go({ screen: 'pair', pair: { kind, ticket } });
    });
  }

  function prepare(code?: string) {
    run(async () => {
      const ticket = await account('recovery/prepare', code ? { code } : {});
      go({ screen: 'save', ticket, finding: Boolean(code) });
    });
  }

  const remember = (
    <label className="account-check">
      <input type="checkbox" checked={!temporary} onChange={(event) => setTemporary(!event.target.checked)} />
      记住此设备
    </label>
  );

  function content(profile: AccountResponse) {
    const count = profile.devices.length;
    switch (page.screen) {
      case 'home':
        return (
          <>
            <Identity me={profile} />
            <button className="account-link" onClick={() => go({ screen: 'edit' })}>
              编辑昵称
            </button>
            <button className="primary-action" onClick={() => go({ screen: 'connect' })}>
              连接新设备
            </button>
            <button className="secondary-action" onClick={() => go({ screen: 'switch' })}>
              登录已有账号
            </button>
            <button className="secondary-action" onClick={() => go({ screen: 'recovery' })}>
              账号恢复码
            </button>
            <button className="secondary-action" onClick={() => go({ screen: 'devices' })}>
              已登录设备 {count}/5
            </button>
            <button className="account-link" onClick={() => go({ screen: 'logout' })}>
              退出登录
            </button>
          </>
        );
      case 'edit':
        return (
          <EditProfile
            name={profile.name}
            save={(name) =>
              run(async () => {
                await account('profile', { name });
                setMe({ ...profile, name });
                useAppStore.setState({ playerName: name });
                go({ screen: 'home' });
              })
            }
          />
        );
      case 'connect':
        return (
          <>
            <Identity me={profile} />
            {count >= 5 && <p className="account-alert">设备已满，请先移除一台设备。</p>}
            <button className="primary-action" disabled={count >= 5} onClick={() => start('number')}>
              生成六位配对码
            </button>
            <button className="secondary-action" disabled={count >= 5} onClick={() => go({ screen: 'scan' })}>
              扫一扫
            </button>
            {count >= 5 && (
              <button className="secondary-action" onClick={() => go({ screen: 'devices' })}>
                管理设备
              </button>
            )}
          </>
        );
      case 'scan':
        return (
          <>
            <Scanner onScan={(id) => start('scan', id)} />
            <button className="secondary-action" onClick={() => start('number')}>
              改用数字码
            </button>
          </>
        );
      case 'authorize':
        return <p>当前浏览器未登录。请回到已登录的浏览器，使用游戏内的「扫一扫」或数字码。</p>;
      case 'approved':
        return <p>请在新设备确认账号并完成登录。</p>;
      case 'switch':
        return (
          <>
            <Identity me={profile} />
            <strong>
              积分 {profile.score} · {profile.wins} 胜 {profile.losses} 负
            </strong>
            <p className="account-note">
              切换后本机将退出当前账号。战绩分别保留，可凭恢复码或另一台已登录设备重新登录。
            </p>
            {blocked && <p className="account-alert">请先取消匹配、离开等待房或打完本局。</p>}
            <button className="secondary-action" onClick={() => go({ screen: 'recovery' })}>
              先保存当前账号的恢复码
            </button>
            <button className="primary-action" disabled={blocked} onClick={() => go({ screen: 'login' })}>
              继续切换
            </button>
          </>
        );
      case 'login':
        return (
          <>
            <CodeForm key="login" finding={false} submit={(code) => start('join', code)} />
            {remember}
            <button className="secondary-action" onClick={() => start('qr')}>
              扫码登录
            </button>
            <button className="account-link" onClick={() => go({ screen: 'find' })}>
              使用恢复码找回
            </button>
          </>
        );
      case 'find':
        return (
          <>
            <CodeForm key="recovery" finding submit={prepare} />
            {remember}
          </>
        );
      case 'reminder':
      case 'recovery':
        return (
          <>
            <p className="account-note">
              {profile.recovery
                ? '已设置恢复码。确认保存新码后，旧码才会失效。'
                : '保存恢复码后，即使所有设备都已退出，也能找回账号和战绩。'}
            </p>
            <button className="primary-action" onClick={() => prepare()}>
              {profile.recovery ? '重新生成' : '生成并保存'}
            </button>
            {page.screen === 'reminder' && (
              <button className="account-link" onClick={() => leave(true)}>
                跳过
              </button>
            )}
          </>
        );
      case 'save':
        return (
          <>
            <strong>
              {page.ticket.name} · UID {page.ticket.uid}
            </strong>
            {page.finding && <p className="account-alert">找回后将退出其他所有设备并更换恢复码。</p>}
            <p className="account-note">新恢复码仅显示一次。请妥善保存，不要发给他人或用作配对码。</p>
            <code className="account-secret">{page.ticket.code}</code>
            <Copy value={page.ticket.code} label="复制恢复码" />
            <button
              className="primary-action"
              onClick={() =>
                run(async () => {
                  await account('recovery/confirm', { ...credentials(page.ticket), temporary });
                  if (page.finding) finishLogin();
                  else if (initial === 'reminder') onClose();
                  else {
                    setMe({ ...profile, recovery: true });
                    go({ screen: 'recovery' });
                  }
                })
              }
            >
              {page.finding ? '已保存，确认找回' : '我已保存，启用新码'}
            </button>
          </>
        );
      case 'devices':
        return (
          <>
            {profile.devices.map((device) => (
              <div className="account-row account-device" key={device.id}>
                <div>
                  <strong>{device.label}</strong>
                  <p className="account-note">最近活跃 {new Date(device.active).toLocaleString('zh-CN')}</p>
                </div>
                {device.id === profile.device ? (
                  <span className="account-link">当前设备</span>
                ) : (
                  <button
                    className="account-link"
                    onClick={() => go({ screen: 'remove', id: device.id, label: device.label })}
                  >
                    移除
                  </button>
                )}
              </div>
            ))}
            {count > 1 && (
              <button
                className="secondary-action"
                onClick={() => go({ screen: 'remove', label: '其他所有设备' })}
              >
                退出其他全部设备
              </button>
            )}
          </>
        );
      case 'remove':
        return (
          <>
            <p>确认让「{page.label}」退出登录？</p>
            <button
              className="primary-action"
              onClick={() =>
                run(async () => {
                  await account('revoke', page.id ? { id: page.id } : { others: true });
                  const updated = await account('me');
                  setMe(updated);
                  go({ screen: updated.player ? 'devices' : 'login' });
                })
              }
            >
              确认移除
            </button>
          </>
        );
      case 'logout':
        return (
          <>
            <Identity me={profile} />
            {count === 1 && <p className="account-alert">这是最后一台设备。退出后只能凭恢复码找回账号。</p>}
            <button className="secondary-action" onClick={() => go({ screen: 'recovery' })}>
              先保存恢复码
            </button>
            <button
              className="primary-action"
              onClick={() =>
                run(async () => {
                  await account('logout');
                  finishLogin();
                })
              }
            >
              确认退出登录
            </button>
          </>
        );
      case 'pair':
        return (
          <>
            {!login && <Identity me={profile} />}
            <PairRequest
              pair={page.pair}
              key={page.pair.ticket.id}
              temporary={temporary}
              run={run}
              approved={() => go({ screen: 'approved' })}
              cancel={() => leave(false)}
              refresh={() => start(page.pair.kind)}
            />
            {login && remember}
          </>
        );
    }
  }

  const back =
    me &&
    !external &&
    page.screen !== 'pair' &&
    page.screen !== 'home' &&
    page.screen !== 'reminder' &&
    page.screen !== 'approved' &&
    !(page.screen === 'login' && !me.player) &&
    !(page.screen === 'connect' && initial === 'connect');

  return (
    <dialog
      ref={dialog}
      className="account-dialog"
      aria-labelledby="account-title"
      onCancel={(event) => {
        event.preventDefault();
        leave(true);
      }}
    >
      <header className="account-head">
        <h2 className="account-title" id="account-title" ref={heading} tabIndex={-1}>
          {title}
        </h2>
        <button
          className="account-link"
          disabled={busy}
          aria-label="关闭账号面板"
          onClick={() => leave(true)}
        >
          <Icon name="close" />
        </button>
      </header>
      <fieldset className="account-content" disabled={busy}>
        {me ? (
          content(me)
        ) : error ? (
          <button
            className="secondary-action"
            onClick={() => {
              setError('');
              setAttempt(attempt + 1);
            }}
          >
            重试
          </button>
        ) : (
          <span role="status">正在读取账号…</span>
        )}
        {error && (
          <p className="account-alert" role="alert">
            {error}
          </p>
        )}
        {dismissFailed && (
          <>
            <p className="account-note">
              {initial === 'reminder'
                ? '未能保存选择，下次可能再次提醒。'
                : '未能确认取消，配对请求可能仍然有效。'}
            </p>
            <button className="secondary-action" onClick={onClose}>
              仍然关闭
            </button>
          </>
        )}
        {back && (
          <button className="account-link" onClick={() => leave(false)}>
            返回
          </button>
        )}
      </fieldset>
    </dialog>
  );
}
