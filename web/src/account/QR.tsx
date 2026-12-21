import { lazy, Suspense, useEffect, useEffectEvent, useRef, useState } from 'react';
import './QR.css';

const Code = lazy(async () => {
  try {
    const { QRCodeSVG } = await import('qrcode.react');
    return {
      default: ({ id }: { id: string }) => (
        <QRCodeSVG
          className="pair-qr"
          value={pairPrefix() + id}
          size={216}
          level="M"
          marginSize={4}
          role="img"
          aria-label="设备登录二维码"
        />
      )
    };
  } catch (error) {
    console.error('二维码组件加载失败', error);
    return { default: () => <span role="alert">二维码加载失败，请使用数字码。</span> };
  }
});

function pairPrefix() {
  return location.origin + '/#/pair/';
}

export function parsePairURL(value: string): string | null {
  const prefix = pairPrefix();
  if (!value.startsWith(prefix) || value.length !== prefix.length + 32) return null;
  const id = value.slice(prefix.length);
  return /^[0-9a-f]{32}$/.test(id) ? id : null;
}

export function QRCode({ id }: { id: string }) {
  return (
    <Suspense fallback={<span role="status">正在生成二维码…</span>}>
      <Code id={id} />
    </Suspense>
  );
}

export function Scanner({ onScan }: { onScan: (id: string) => void }) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [message, setMessage] = useState('正在打开相机…');
  const report = useEffectEvent(onScan);

  useEffect(() => {
    const video = videoRef.current!;
    let stopped = false;
    let timer: number | undefined;
    let stream: MediaStream | undefined;

    function stop() {
      stopped = true;
      document.removeEventListener('visibilitychange', onVisibility);
      window.removeEventListener('pagehide', interrupt);
      window.clearInterval(timer);
      stream?.getTracks().forEach((track) => {
        track.removeEventListener('ended', interrupt);
        track.stop();
      });
      stream = undefined;
      video.srcObject = null;
      video.hidden = true;
    }

    function interrupt() {
      stop();
      setMessage('扫码已停止，请重新打开扫一扫或使用数字码。');
    }

    function onVisibility() {
      if (document.hidden) interrupt();
    }

    async function start() {
      if (!navigator.mediaDevices?.getUserMedia) {
        setMessage('当前页面无法使用相机，请使用数字码。');
        return;
      }
      const { default: decode } = await import('jsqr');
      if (stopped) return;
      stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' } });
      // The permission dialog can outlive the panel.
      if (stopped) return stop();
      stream.getTracks().forEach((track) => track.addEventListener('ended', interrupt));
      video.srcObject = stream;
      video.hidden = false;
      await video.play();
      if (stopped) return;
      const canvas = document.createElement('canvas');
      const context = canvas.getContext('2d', { willReadFrequently: true });
      if (!context) throw new Error('无法读取相机画面');
      setMessage('请对准新设备上的登录二维码。');
      timer = window.setInterval(() => {
        if (video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA) return;
        let data: string | undefined;
        try {
          const side = Math.min(video.videoWidth, video.videoHeight);
          const size = Math.min(side, 512);
          if (canvas.width !== size || canvas.height !== size) canvas.width = canvas.height = size;
          context.drawImage(
            video,
            (video.videoWidth - side) / 2,
            (video.videoHeight - side) / 2,
            side,
            side,
            0,
            0,
            size,
            size
          );
          data = decode(context.getImageData(0, 0, size, size).data, size, size, {
            inversionAttempts: 'dontInvert'
          })?.data;
        } catch (error) {
          console.error('二维码识别失败', error);
          stop();
          setMessage('无法识别二维码，请使用数字码。');
          return;
        }
        if (data === undefined) return;
        const id = parsePairURL(data);
        if (!id) {
          setMessage('请扫描本站的登录二维码。');
          return;
        }
        stop();
        setMessage('已识别登录二维码。');
        report(id);
      }, 200);
    }

    document.addEventListener('visibilitychange', onVisibility);
    window.addEventListener('pagehide', interrupt);
    if (document.hidden) interrupt();
    else
      start().catch((error) => {
        if (stopped) return;
        stop();
        setMessage(
          error?.name === 'NotAllowedError' ? '未获相机权限，请使用数字码。' : '无法打开相机，请使用数字码。'
        );
      });
    return stop;
  }, []);

  return (
    <>
      <video hidden ref={videoRef} className="pair-camera" muted playsInline aria-label="扫码预览" />
      <span role="status">{message}</span>
    </>
  );
}
