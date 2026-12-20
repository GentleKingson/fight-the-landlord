import { MsgType } from '../../protocol/types';
import type { GameSocket } from '../../transport/wsClient';
import { useAppStore } from '../../stores/appStore';

export const ROOM_REQUEST_LABELS = {
  create_room: '创建房间',
  join_room: '加入房间',
  ready: '准备',
  cancel_ready: '取消准备',
  start_game: '开始游戏'
} as const;

export function submitRoomRequest(socket: GameSocket, type: keyof typeof ROOM_REQUEST_LABELS, roomCode?: string) {
  const state = useAppStore.getState();
  if (state.roomRequest) {
    return;
  }
  const label = ROOM_REQUEST_LABELS[type];
  if (socket.send(type, roomCode ? { room_code: roomCode } : undefined)) {
    useAppStore.setState({
      roomRequest: type,
      error: '',
      matchMode: type === MsgType.CreateRoom || type === MsgType.JoinRoom ? 'online' : state.matchMode
    });
  } else {
    state.setError(`${label}请求未发送，请连接恢复后重试`);
  }
}
