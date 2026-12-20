import { MsgType } from '../../protocol/types';
import { CasualDetails } from './CasualDetails';
import { selectPracticeTier, sendMatch, useAppStore } from '../../stores/appStore';
import { Card } from '../../shared/cards/Card';
import { Icon } from '../../shared/ui/Icon';
import { useImeSafeEnter } from '../../shared/ui/imeSafeSubmit';
import { useLobbyRequest } from './useLobbyRequest';
import type { LobbyProps } from './Lobby';
import { submitRoomRequest } from './roomRequest';

const tierNames = ['新手', '入门', '休闲', '进阶', '高手', '大师', '宗师'];

export function LobbyHome({ socket }: LobbyProps) {
  const defaultTier = useAppStore((state) => state.defaultTier);
  const practiceTier = useAppStore((state) => state.practiceTier);
  const { status, retry, requested } = useLobbyRequest(
    socket,
    MsgType.GetRoomList,
    MsgType.RoomListResult,
    false
  );
  const roomCodeInput = useAppStore((state) => state.roomCodeInput);
  const roomList = useAppStore((state) => state.roomList);
  const setRoomCodeInput = useAppStore((state) => state.setRoomCodeInput);
  const setError = useAppStore((state) => state.setError);
  const imeEnter = useImeSafeEnter();
  const pending = useAppStore((state) => state.roomRequest || state.syncing);

  function joinRoom() {
    const roomCode = roomCodeInput.trim();
    if (!roomCode) {
      setError('请输入房间号');
      return;
    }
    submitRoomRequest(socket, MsgType.JoinRoom, roomCode);
  }

  function startMatch(mode: 'online' | 'practice') {
    if (useAppStore.getState().phase === 'matching') {
      return;
    }
    if (sendMatch(socket, mode)) {
      useAppStore.setState({ phase: 'matching', matchMode: mode, error: '' });
    } else {
      setError('匹配请求发送失败，请等待连接恢复后重试');
    }
  }

  function refreshRooms() {
    retry();
  }

  function joinListedRoom(roomCode: string) {
    setRoomCodeInput(roomCode);
    submitRoomRequest(socket, MsgType.JoinRoom, roomCode);
  }

  return (
    <section className="lobby-home">
      <div className="quick-card">
        <div className="quick-card__art" aria-hidden="true">
          <span className="quick-card__back" />
          <Card card={{ rank: 13, suit: 1, color: 1 }} size="played" disabled />
          <Card card={{ rank: 14, suit: 0, color: 0 }} size="played" disabled />
        </div>
        <div className="quick-card__copy">
          <h2>快速开局</h2>
          <p>匹配在线玩家，进入标准三人牌桌。</p>
        </div>
        <button
          className="primary-action"
          disabled={Boolean(pending)}
          onClick={() => {
            startMatch('online');
          }}
        >
          <Icon name="play" /> 快速开局
        </button>
      </div>

      <div className="entry-grid">
        <button
          className="entry-tile"
          disabled={Boolean(pending)}
          onClick={() => {
            submitRoomRequest(socket, MsgType.CreateRoom);
          }}
        >
          <Icon name="room" />
          <strong>{pending === MsgType.CreateRoom ? '正在创建…' : '创建房间'}</strong>
          <span>好友同玩</span>
        </button>
        <div className="practice-entry">
          <button className="entry-tile" disabled={Boolean(pending)} onClick={() => startMatch('practice')}>
            <Icon name="bot" />
            <strong>人机练习</strong>
            <span>{practiceTier === 'casual' ? '推荐 · 自动调级' : '不计战绩与积分'}</span>
          </button>
          {defaultTier && (
            <select
              aria-label="人机难度"
              disabled={Boolean(pending)}
              value={practiceTier}
              onChange={(event) => selectPracticeTier(event.target.value)}
            >
              <option value="casual">休闲模式</option>
              {tierNames.map((name, level) => (
                <option key={name} value={`L${level}`}>L{level} {name}</option>
              ))}
            </select>
          )}
          {defaultTier && practiceTier === 'casual' && <CasualDetails />}
        </div>
      </div>

      <form
        className="join-strip"
        onSubmit={(event) => {
          event.preventDefault();
          joinRoom();
        }}
      >
        <label htmlFor="room-code">加入房间</label>
        <input
          id="room-code"
          name="room_code"
          value={roomCodeInput}
          onChange={(event) => {
            setRoomCodeInput(event.target.value);
          }}
          {...imeEnter}
          maxLength={8}
          placeholder="输入房间号"
          inputMode="numeric"
          enterKeyHint="go"
          autoComplete="off"
          autoCorrect="off"
          autoCapitalize="none"
          spellCheck={false}
        />
        <button type="submit" disabled={Boolean(pending)}>
          {pending === MsgType.JoinRoom ? '正在加入…' : '加入'}
        </button>
      </form>

      <section className="room-browser" aria-label="可加入房间">
        <div className="room-browser__head">
          <strong>可加入房间</strong>
          <button className="secondary-action" disabled={Boolean(pending)} onClick={refreshRooms}>
            刷新
          </button>
        </div>
        <div className="room-browser__list">
          {status ? (
            <p role="status">{status}</p>
          ) : roomList.length ? (
            roomList.map((room) => (
              <button
                className="room-browser__row"
                disabled={Boolean(pending)}
                key={room.room_code}
                onClick={() => {
                  joinListedRoom(room.room_code);
                }}
              >
                <span>{room.room_code}</span>
                <em>
                  {room.player_count}/{room.max_players || 3}
                </em>
              </button>
            ))
          ) : (
            <p className="empty-text">
              {requested
                ? '当前没有可加入的房间，可创建房间邀请好友或刷新重试。'
                : '点击刷新查看可加入房间，也可创建房间邀请好友。'}
            </p>
          )}
        </div>
      </section>
    </section>
  );
}
