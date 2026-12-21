import './resetStore';
import '@testing-library/jest-dom/vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { AccountPanel } from '../src/account/AccountPanel';
import { account, AccountError, finishLogin, type AccountResponse } from '../src/account/api';
import { useAppStore } from '../src/stores/appStore';

vi.mock('../src/account/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../src/account/api')>()),
  account: vi.fn(),
  finishLogin: vi.fn()
}));

const devices = [
  { id: 'phone', label: '手机', active: 1700000000000 },
  { id: 'desktop', label: '电脑', active: 1710000000000 }
];
const me = {
  player: 'player',
  name: '小王',
  uid: '20001',
  devices,
  device: 'phone',
  score: 72,
  wins: 5,
  losses: 2
};
const ticket = {
  id: 'ab123400000000000000000000000000',
  key: 'key',
  code: '001234',
  expires: Date.now() + 180000
};
const target = { name: '大王', uid: '12345' };
const request = vi.mocked(account);

function respond(...values: Partial<AccountResponse>[]) {
  for (const value of values) request.mockResolvedValueOnce(value as AccountResponse);
}

beforeEach(() => {
  // jsdom does not implement the browser's modal dialog methods.
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
  request.mockReset().mockRejectedValue(new Error('意外的请求'));
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function show(initial = 'home') {
  const close = vi.fn();
  render(<AccountPanel initial={initial} onClose={close} />);
  return close;
}

async function click(name: string) {
  const button = await screen.findByRole('button', { name });
  await waitFor(() => expect(button).toBeEnabled());
  fireEvent.click(button);
}

it('trims a 20-codepoint Unicode nickname, rejects an extra character and updates the lobby', async () => {
  respond(me, {});
  show();
  await click('编辑昵称');
  const input = screen.getByRole('textbox', { name: /昵称/ });
  const name = '😀'.repeat(20);
  fireEvent.change(input, { target: { value: name + 'a' } });
  expect(screen.getByRole('button', { name: '保存昵称' })).toBeDisabled();
  fireEvent.change(input, { target: { value: ' ' + name + ' ' } });
  await click('保存昵称');
  expect(await screen.findByText(name)).toBeVisible();
  expect(request).toHaveBeenCalledWith('profile', { name });
  expect(useAppStore.getState().playerName).toBe(name);
});

it('shows existing stats and blocks switching during matchmaking', async () => {
  respond(me);
  useAppStore.setState({ phase: 'matching' });
  show();
  await click('登录已有账号');
  expect(screen.getByText(/积分 72/)).toBeVisible();
  expect(screen.getByRole('button', { name: '继续切换' })).toBeDisabled();
  expect(request).toHaveBeenCalledTimes(1);
});

it('keeps leading zeroes, asks again on connection changes, and retries a lost response using the same ticket', async () => {
  respond(me, ticket, { ...target, state: 'approved', version: 'v1' });
  request.mockRejectedValueOnce(new AccountError(409, '请重新确认'));
  respond({ ...target, state: 'approved', version: 'v2' });
  request.mockRejectedValueOnce(new Error('网络超时'));
  respond({});
  show();
  await click('登录已有账号');
  await click('继续切换');
  fireEvent.click(screen.getByLabelText('记住此设备'));
  fireEvent.change(screen.getByLabelText(/六位配对码/), { target: { value: ' 00 12 34 ' } });
  await click('申请登录');
  expect(await screen.findByText(/大王 · UID 12345/)).toBeVisible();
  expect(request).toHaveBeenCalledWith('pair/join', { code: '001234' });
  expect(finishLogin).not.toHaveBeenCalled();
  await click('登录并接管');
  expect(await screen.findByText('请重新确认')).toBeVisible();
  await click('登录并接管');
  expect(await screen.findByText('网络超时')).toBeVisible();
  await click('登录并接管');
  await waitFor(() => expect(finishLogin).toHaveBeenCalledTimes(1));
  expect(request.mock.calls.filter(([action]) => action === 'pair/claim').map(([, body]) => body)).toEqual(
    ['v1', 'v2', 'v2'].map((version) => ({ id: ticket.id, key: ticket.key, temporary: true, version }))
  );
});

it('shows the device before permitting a login and lets the owner refuse it', async () => {
  respond(me, ticket, { state: 'pending', started: Date.now(), label: 'Chrome / Windows' }, {});
  show('connect');
  await click('生成六位配对码');
  expect(await screen.findByText('Chrome / Windows')).toBeVisible();
  expect(screen.getByText(/请求标识 ab1234/)).toBeVisible();
  await click('拒绝');
  expect(await screen.findByRole('button', { name: '生成六位配对码' })).toBeEnabled();
  expect(request).toHaveBeenLastCalledWith('pair/decision', {
    id: ticket.id,
    key: ticket.key,
    approve: false
  });
});

it('does not authorize an anonymous camera browser or create a guest', async () => {
  respond({ devices: [] });
  show(ticket.id);
  expect(await screen.findByText(/当前浏览器未登录/)).toBeVisible();
  expect(request.mock.calls).toEqual([['me']]);
});

it('requires explicit authorization even for a signed-in system camera', async () => {
  respond(me, ticket, { state: 'pending', started: Date.now(), label: '平板' }, {});
  show(ticket.id);
  expect(await screen.findByText('平板')).toBeVisible();
  expect(request).toHaveBeenCalledWith('pair/join', { id: ticket.id });
  expect(request).toHaveBeenCalledTimes(3);
  await click('允许');
  expect(await screen.findByText(/请在新设备确认/)).toBeVisible();
  expect(request).toHaveBeenLastCalledWith('pair/decision', {
    id: ticket.id,
    key: ticket.key,
    approve: true
  });
});

it('never polls an expired ticket', async () => {
  respond(me, { ...ticket, expires: Date.now() - 1 });
  show('connect');
  await click('生成六位配对码');
  expect(await screen.findByText(/已过期/)).toBeVisible();
  expect(request).toHaveBeenCalledTimes(2);
});

it('retains the old recovery code when the new one is dismissed', async () => {
  respond({ ...me, recovery: true }, { ...ticket, ...me, code: 'NEW-CODE' });
  const close = show();
  await click('账号恢复码');
  await click('重新生成');
  expect(await screen.findByText('NEW-CODE')).toBeVisible();
  await click('关闭账号面板');
  await waitFor(() => expect(close).toHaveBeenCalled());
  expect(request).toHaveBeenCalledTimes(2);
  expect(finishLogin).not.toHaveBeenCalled();
});

it('requires saving the replacement before recovering an account', async () => {
  respond({ devices: [] }, { ...ticket, ...target, code: 'NEW-CODE' }, {});
  show('login');
  await click('使用恢复码找回');
  expect(screen.getByRole('button', { name: '验证恢复码' })).toBeDisabled();
  fireEvent.change(screen.getByLabelText('原恢复码'), { target: { value: 'OLD-CODE' } });
  await click('验证恢复码');
  expect(await screen.findByText('NEW-CODE')).toBeVisible();
  expect(screen.getByText(/退出其他所有设备/)).toBeVisible();
  expect(request).toHaveBeenLastCalledWith('recovery/prepare', { code: 'OLD-CODE' });
  await click('已保存，确认找回');
  await waitFor(() => expect(finishLogin).toHaveBeenCalled());
  expect(request).toHaveBeenLastCalledWith('recovery/confirm', {
    id: ticket.id,
    key: ticket.key,
    temporary: false
  });
});

it('records skipping the first reminder', async () => {
  respond(me, {});
  const close = show('reminder');
  await click('跳过');
  await waitFor(() => expect(close).toHaveBeenCalled());
  expect(request).toHaveBeenLastCalledWith('reminder');
});

it('revokes only the selected device, then warns before last logout', async () => {
  respond(me, {}, { ...me, devices: devices.slice(0, 1) }, {});
  show();
  await click('已登录设备 2/5');
  await click('移除');
  await click('确认移除');
  expect(await screen.findByText('当前设备')).toBeVisible();
  expect(request).toHaveBeenCalledWith('revoke', { id: 'desktop' });
  await click('返回');
  await click('退出登录');
  expect(screen.getByText(/最后一台设备/)).toBeVisible();
  await click('确认退出登录');
  await waitFor(() => expect(finishLogin).toHaveBeenCalled());
  expect(request).toHaveBeenLastCalledWith('logout');
});

it('allows returning to the game if pairing cannot be canceled offline', async () => {
  respond(me, ticket, { state: 'waiting' });
  request.mockRejectedValueOnce(new Error('设备离线'));
  const close = show('connect');
  await click('生成六位配对码');
  expect(await screen.findByText(ticket.code)).toBeVisible();
  await click('关闭账号面板');
  expect(await screen.findByText(/配对请求可能仍然有效/)).toBeVisible();
  expect(close).not.toHaveBeenCalled();
  await click('仍然关闭');
  expect(close).toHaveBeenCalledTimes(1);
});

it('does not carry the recovery secret back into the numeric login form', async () => {
  respond({ devices: [] });
  show('login');
  await click('使用恢复码找回');
  fireEvent.change(screen.getByLabelText('原恢复码'), { target: { value: 'OLD-CODE' } });
  await click('返回');
  expect(await screen.findByLabelText(/六位配对码/)).toHaveValue('');
});

it('lets the server recheck a stale playing phase after another device took over', async () => {
  respond(me);
  useAppStore.setState({ phase: 'playing', sessionReplaced: true });
  show();
  await click('登录已有账号');
  await click('继续切换');
  expect(screen.getByLabelText(/六位配对码/)).toBeVisible();
});
