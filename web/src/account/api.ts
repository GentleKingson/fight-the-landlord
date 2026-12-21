export interface AccountResponse {
  player: string;
  uid: string;
  name: string;
  recovery: boolean;
  reminded: boolean;
  pending: boolean;
  devices: { id: string; label: string; active: number }[];
  device: string;
  version: string;
  id: string;
  key: string;
  code: string;
  expires: number;
  started: number;
  state: 'waiting' | 'pending' | 'approved';
  label: string;
  wins: number;
  losses: number;
  score: number;
  signedOut: boolean;
}

export class AccountError extends Error {
  constructor(
    public status: number,
    message: string
  ) {
    super(message);
  }
}

export async function account(action: string, input: Record<string, unknown> = {}): Promise<AccountResponse> {
  const response = await fetch('/api/account/' + action, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
    signal: AbortSignal.timeout(10000)
  });
  if (!response.headers.get('content-type')?.includes('application/json')) {
    throw new AccountError(response.status, '账号服务响应异常，请稍后再试');
  }
  const data = await response.json();
  if (!data || typeof data !== 'object' || Array.isArray(data)) {
    throw new AccountError(502, '无法读取账号响应');
  }
  if (!response.ok) throw new AccountError(response.status, data.error || '操作失败，请稍后重试');
  if (action === 'me') {
    if (
      !Array.isArray(data.devices) ||
      data.devices.length > 5 ||
      !data.devices.every(
        (device: AccountResponse['devices'][number]) =>
          device &&
          typeof device.id === 'string' &&
          typeof device.label === 'string' &&
          Number.isSafeInteger(device.active)
      ) ||
      (data.player
        ? typeof data.uid !== 'string' || typeof data.name !== 'string'
        : typeof data.signedOut !== 'boolean')
    ) {
      throw new AccountError(502, '账号资料不完整');
    }
  } else if (['pair/start', 'pair/join', 'recovery/prepare'].includes(action)) {
    if (
      !data.id ||
      !data.key ||
      typeof data.id !== 'string' ||
      typeof data.key !== 'string' ||
      !Number.isSafeInteger(data.expires) ||
      (action === 'recovery/prepare' && !data.code)
    ) {
      throw new AccountError(502, '未收到有效的验证信息');
    }
  } else if (action === 'pair/status' && !['waiting', 'pending', 'approved'].includes(data.state)) {
    throw new AccountError(502, '配对状态异常');
  }
  return data;
}

export function finishLogin() {
  if ('BroadcastChannel' in window) {
    const changes = new BroadcastChannel('ddz-session');
    changes.postMessage('changed');
    changes.close();
  }
  location.reload();
}
