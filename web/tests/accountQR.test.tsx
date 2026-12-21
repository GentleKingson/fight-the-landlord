import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { parsePairURL, QRCode, Scanner } from '../src/account/QR';

const id = '0123456789abcdef'.repeat(2);
const url = location.origin + '/#/pair/' + id;
const original = Object.getOwnPropertyDescriptor(navigator, 'mediaDevices');

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  if (original) Object.defineProperty(navigator, 'mediaDevices', original);
  else Reflect.deleteProperty(navigator, 'mediaDevices');
});

it('accepts only exact local pairing links with a 32-character lowercase hex id', () => {
  expect(parsePairURL(url)).toBe(id);
  for (const bad of [
    location.origin + '.example/#/pair/' + id,
    '/#/pair/' + id,
    url.replace('/#', '/?next=#'),
    url.replace(id, id.toUpperCase()),
    url.slice(0, -1),
    url + '0',
    url + '\n',
    url + '?takeover=true'
  ])
    expect(parsePairURL(bad)).toBeNull();
});

function camera(getUserMedia: () => Promise<unknown>) {
  Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: { getUserMedia } });
}

it('displays the QR without requesting camera permission', async () => {
  const request = vi.fn();
  camera(request);
  render(<QRCode id={id} />);
  expect((await screen.findByRole('img', { name: '设备登录二维码' })).querySelector('path')).toBeTruthy();
  expect(request).not.toHaveBeenCalled();
});

it('offers a numeric fallback after permission denial', async () => {
  camera(async () => {
    throw new DOMException('Denied', 'NotAllowedError');
  });
  render(<Scanner onScan={vi.fn()} />);
  await screen.findByText(/未获相机权限.*数字码/);
});

it('releases tracks granted after the panel closed', async () => {
  let grant!: (stream: unknown) => void;
  const request = vi.fn(
    () =>
      new Promise((resolve) => {
        grant = resolve;
      })
  );
  camera(request);
  const view = render(<Scanner onScan={vi.fn()} />);
  await waitFor(() => expect(request).toHaveBeenCalledOnce());
  view.unmount();
  const stop = vi.fn();
  grant({ getTracks: () => [Object.assign(new EventTarget(), { stop })] });
  await waitFor(() => expect(stop).toHaveBeenCalledOnce());
});

it('stops a live camera when the page is hidden', async () => {
  const stop = vi.fn();
  const track = Object.assign(new EventTarget(), { stop });
  camera(async () => ({ getTracks: () => [track] }));
  const play = vi.spyOn(HTMLMediaElement.prototype, 'play').mockImplementation(() => new Promise(() => {}));
  render(<Scanner onScan={vi.fn()} />);
  await waitFor(() => expect(play).toHaveBeenCalledOnce());
  vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
  document.dispatchEvent(new Event('visibilitychange'));
  expect(stop).toHaveBeenCalledOnce();
});
