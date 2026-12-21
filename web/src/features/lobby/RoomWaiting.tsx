import { useCallback, useEffect, useRef, useState } from 'react';
import { MsgType, type PlayerInfo } from '../../protocol/types';
import { useAppStore } from '../../stores/appStore';
import { Icon } from '../../shared/ui/Icon';
import { PlayerAvatar } from '../table/PlayerAvatar';
import { BOT_AVATARS } from '../table/botAvatars';
import selfAvatar from '../../assets/riviera-09.webp';
import type { LobbyProps } from './Lobby';
import { ROOM_REQUEST_LABELS, submitRoomRequest } from './roomRequest';

interface RoomWaitingProps extends LobbyProps {
  roomCode: string;
  players: PlayerInfo[];
}

const COPY_RESET_DELAY_MS = 2000;

function legacyCopyText(text: string): boolean {
  if (typeof document === 'undefined' || typeof document.execCommand !== 'function') {
    return false;
  }
  const textarea = document.createElement('textarea');
  textarea.value = text;
  textarea.setAttribute('readonly', '');
  textarea.style.position = 'fixed';
  textarea.style.opacity = '0';
  textarea.style.pointerEvents = 'none';
  document.body.appendChild(textarea);
  textarea.select();
  try {
    return document.execCommand('copy');
  } catch {
    // execCommand('copy') may throw in restricted clipboard contexts.
    return false;
  } finally {
    textarea.remove();
  }
}

async function writeTextToClipboard(text: string): Promise<void> {
  if (
    typeof navigator !== 'undefined' &&
    navigator.clipboard &&
    typeof navigator.clipboard.writeText === 'function'
  ) {
    await navigator.clipboard.writeText(text);
    return;
  }
  if (!legacyCopyText(text)) {
    throw new Error('Clipboard API unavailable');
  }
}

export function RoomWaiting({ socket, roomCode, players }: RoomWaitingProps) {
  const playerId = useAppStore((state) => state.playerId);
  const ownerId = useAppStore((state) => state.ownerId);
  const me = players.find((player) => player.id === playerId);
  const pending = useAppStore((state) => state.roomRequest);
  const syncing = useAppStore((state) => state.syncing);
  const codeRef = useRef<HTMLElement | null>(null);
  const startButtonRef = useRef<HTMLButtonElement | null>(null);
  const cancelButtonRef = useRef<HTMLButtonElement | null>(null);
  const confirmButtonRef = useRef<HTMLButtonElement | null>(null);
  const resetTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [copyState, setCopyState] = useState<'idle' | 'copied' | 'failed'>('idle');
  const [statusMessage, setStatusMessage] = useState('');
  const [confirmOpen, setConfirmOpen] = useState(false);

  const isOwner = Boolean(playerId && ownerId && ownerId === playerId);
  const guests = ownerId ? players.filter((player) => player.id !== ownerId) : players;
  const hasOffline = players.some((player) => !player.online);
  const allGuestsReady = guests.every((player) => player.ready && player.online);
  const canStart = isOwner && !hasOffline && allGuestsReady;
  const botFillCount = Math.max(0, 3 - players.length);

  const supportsInvokerCommands = typeof window !== 'undefined' && 'CommandEvent' in window;
  const canShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function';

  const announce = useCallback((nextState: 'copied' | 'failed', message: string) => {
    if (resetTimerRef.current !== null) {
      clearTimeout(resetTimerRef.current);
    }
    setCopyState(nextState);
    // Append a non-breaking space (\u00A0) so repeated status strings still trigger aria-live announcements.
    setStatusMessage((prev) => (prev === message ? `${message}\u00A0` : message));
    resetTimerRef.current = setTimeout(() => {
      setCopyState('idle');
      setStatusMessage('');
      resetTimerRef.current = null;
    }, COPY_RESET_DELAY_MS);
  }, []);

  useEffect(() => {
    return () => {
      if (resetTimerRef.current !== null) {
        clearTimeout(resetTimerRef.current);
      }
    };
  }, []);

  useEffect(() => {
    if (confirmOpen && (!canStart || pending || syncing)) {
      setConfirmOpen(false);
    }
  }, [canStart, confirmOpen, pending, syncing]);

  const closeConfirm = useCallback(() => {
    setConfirmOpen(false);
    startButtonRef.current?.focus();
  }, []);

  const confirmStartGame = useCallback(() => {
    setConfirmOpen(false);
    submitRoomRequest(socket, MsgType.StartGame);
  }, [socket]);

  useEffect(() => {
    if (!confirmOpen) {
      return;
    }
    confirmButtonRef.current?.focus();
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        closeConfirm();
        return;
      }
      if (event.key === 'Tab') {
        const focusable = [cancelButtonRef.current, confirmButtonRef.current].filter(
          (el): el is HTMLButtonElement => Boolean(el && !el.disabled)
        );
        if (focusable.length === 0) {
          return;
        }
        const first = focusable[0];
        const last = focusable[focusable.length - 1];
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first.focus();
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [closeConfirm, confirmOpen]);

  const handleCopyRoomCode = useCallback(async () => {
    if (!roomCode) {
      return;
    }
    try {
      await writeTextToClipboard(roomCode);
      announce('copied', `已复制房间号 ${roomCode}`);
    } catch {
      announce('failed', '复制失败，请手动复制房间号');
    }
  }, [announce, roomCode]);

  const handleShareRoomCode = useCallback(async () => {
    if (!roomCode || typeof navigator === 'undefined' || typeof navigator.share !== 'function') {
      return;
    }
    const shareData: ShareData = {
      title: '斗地主房间邀请',
      text: `快来加入我的斗地主房间，房间号：${roomCode}`
    };
    try {
      if (typeof navigator.canShare === 'function' && !navigator.canShare(shareData)) {
        await handleCopyRoomCode();
        return;
      }
      await navigator.share(shareData);
      announce('copied', `已分享房间号 ${roomCode}`);
    } catch (error) {
      if ((error as { name?: string } | null)?.name === 'AbortError') {
        return;
      }
      announce('failed', '分享失败，请复制房间号');
    }
  }, [announce, handleCopyRoomCode, roomCode]);

  useEffect(() => {
    const codeElement = codeRef.current;
    if (!supportsInvokerCommands || !codeElement) {
      return;
    }
    const onCommand = (event: Event) => {
      if ((event as Event & { command?: string }).command === '--copy') {
        void handleCopyRoomCode();
      }
    };
    codeElement.addEventListener('command', onCommand);
    return () => {
      codeElement.removeEventListener('command', onCommand);
    };
  }, [handleCopyRoomCode, supportsInvokerCommands]);

  const waitingHint = !ownerId
    ? `${players.length}/3 人已入座 · ${players.length < 3 ? `还缺 ${3 - players.length} 人` : '等待所有玩家准备'}`
    : hasOffline
      ? `${players.length}/3 人在房 · 等待离线重连`
      : !allGuestsReady
        ? `${players.length}/3 人已入座 · 等待玩家准备`
        : botFillCount > 0
          ? `${players.length}/3 人已就绪 · ${isOwner ? '开局自动补人机' : '等待房主开局'}`
          : `3/3 人已就绪 · ${isOwner ? '可立即开局' : '等待房主开局'}`;

  return (
    <>
      <section className="room-waiting">
        <div className="room-code-panel">
          <span>房间号</span>
          <strong id="waiting-room-code" ref={codeRef}>
            {roomCode || '...'}
          </strong>
          <div className="room-code-tools">
            <button
              type="button"
              className="room-copy-button"
              command="--copy"
              commandfor="waiting-room-code"
              disabled={!roomCode}
              data-copied={copyState === 'copied' ? '' : undefined}
              data-failed={copyState === 'failed' ? '' : undefined}
              onClick={
                supportsInvokerCommands
                  ? undefined
                  : () => {
                      void handleCopyRoomCode();
                    }
              }
            >
              <Icon name={copyState === 'copied' ? 'check' : 'copy'} />
              <span>
                {copyState === 'copied' ? '已复制' : copyState === 'failed' ? '复制失败' : '复制房间号'}
              </span>
            </button>
            {canShare ? (
              <button
                type="button"
                className="room-share-button"
                disabled={!roomCode}
                onClick={() => {
                  void handleShareRoomCode();
                }}
              >
                <Icon name="share" />
                <span>分享房间号</span>
              </button>
            ) : null}
          </div>
          <div className="room-code-footer">
            <p className={copyState !== 'idle' ? 'is-muted-out' : ''}>{waitingHint}</p>
            <div
              className={`room-copy-status ${copyState !== 'idle' ? 'is-visible' : ''} ${copyState === 'failed' ? 'is-error' : ''}`}
              role="status"
              aria-live="polite"
            >
              {statusMessage}
            </div>
          </div>
        </div>
        <div className="seat-list" role="group" aria-label="房间座位">
          {[2, 1, 0].map((offset) => {
            const index = ((me?.seat ?? 0) + offset) % 3;
            const player = players.find((item) => item.seat === index);
            const ready = player?.online && player.id !== ownerId && player.ready;
            return (
              <div
                className={`seat-row${player?.id === playerId ? ' is-me' : ''}${!player ? ' is-empty' : ''}`}
                key={index}
              >
                {player ? (
                  <PlayerAvatar
                    key={player.id}
                    name={String(index + 1)}
                    src={!player.is_bot ? selfAvatar : BOT_AVATARS[offset === 2 ? 0 : 1]}
                  />
                ) : <span className="seat-vacancy" aria-hidden="true" />}
                <strong>{player?.name || '等待加入'}</strong>
                {player ? (
                  <em className={ready ? 'is-ready' : undefined}>
                    {ready && <Icon name="check" />}
                    {!player.online
                      ? '离线'
                      : ownerId && player.id === ownerId
                        ? '房主'
                        : ready
                          ? '已准备'
                          : '未准备'}
                  </em>
                ) : null}
              </div>
            );
          })}
        </div>
        <div className="room-actions">
          {isOwner ? (
            <button
              ref={startButtonRef}
              type="button"
              className="primary-action"
              disabled={!canStart || syncing || Boolean(pending)}
              aria-haspopup="dialog"
              aria-expanded={confirmOpen}
              onClick={() => {
                setConfirmOpen(true);
              }}
            >
              {pending ? `正在${ROOM_REQUEST_LABELS[pending]}…` : '开始游戏'}
            </button>
          ) : (
            <button
              type="button"
              className="primary-action"
              disabled={syncing || Boolean(pending)}
              onClick={() => {
                submitRoomRequest(socket, me?.ready ? MsgType.CancelReady : MsgType.Ready);
              }}
            >
              {pending ? `正在${ROOM_REQUEST_LABELS[pending]}…` : me?.ready ? '取消准备' : '准备开始'}
            </button>
          )}
          <button
            type="button"
            className="secondary-action"
            disabled={syncing || Boolean(pending)}
            onClick={() => {
              if (socket.send(MsgType.LeaveRoom)) {
                useAppStore.getState().leaveLocalRoom();
              } else {
                useAppStore.getState().setError('离房请求未发送，请连接恢复后重试');
              }
            }}
          >
            离开房间
          </button>
        </div>
      </section>
      {confirmOpen ? (
        <div
          className="room-confirm-backdrop"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) {
              closeConfirm();
            }
          }}
        >
          <div
            className="room-confirm-dialog"
            role="dialog"
            aria-modal="true"
            aria-labelledby="start-confirm-title"
            aria-describedby="start-confirm-desc"
          >
            <span className="room-confirm-badge">{botFillCount > 0 ? '人机补位局 · 练习不计分' : '三人真人局 · 正式计分'}</span>
            <h2 id="start-confirm-title">确认开始游戏？</h2>
            <p id="start-confirm-desc">
              {botFillCount > 0
                ? `当前已有 ${players.length} 名真人玩家入座，确认后将自动补齐 ${botFillCount} 名人机玩家并立即开始游戏。`
                : '当前 3 名真人玩家均已准备就绪，确认后将立即发牌开始游戏。'}
            </p>
            <div className="room-confirm-actions">
              <button ref={cancelButtonRef} type="button" className="secondary-action" onClick={closeConfirm}>
                取消
              </button>
              <button
                ref={confirmButtonRef}
                type="button"
                className="primary-action"
                onClick={confirmStartGame}
              >
                确认开始
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </>
  );
}
