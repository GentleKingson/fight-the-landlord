import { useContext } from 'react';
import { OpenAccount } from '../../account/entry';
import type { LobbyPanel } from '../../stores/types';
import type { GameSocket } from '../../transport/wsClient';
import { useAppStore } from '../../stores/appStore';
import { SoundToggle } from '../../audio/SoundToggle';
import { RulesPanel } from '../../shared/ui/RulesPanel';
import avatar from '../../assets/riviera-09.webp';
import landlordLogo from '../../assets/landlord-logo-176.webp';
import { LobbyHome } from './LobbyHome';
import { MatchingPanel } from './MatchingPanel';
import { RoomWaiting } from './RoomWaiting';
import { LeaderboardPanel } from './LeaderboardPanel';
import { StatsPanel } from './StatsPanel';

/** Props for lobby components that communicate over the game socket. */
export interface LobbyProps {
  socket: GameSocket;
}

interface LobbySubPanelProps extends LobbyProps {
  panel: LobbyPanel;
}

const NAV_ITEMS = [
  ['home', '大厅'],
  ['leaderboard', '战绩榜'],
  ['stats', '我的战绩'],
  ['rules', '规则']
] as const;

/** Renders the main lobby screen, matchmaking status, room waiting room, and sub-panels. */
export function Lobby({ socket }: LobbyProps) {
  const openAccount = useContext(OpenAccount);
  const phase = useAppStore((state) => state.phase);
  const panel = useAppStore((state) => state.lobbyPanel);
  const roomCode = useAppStore((state) => state.roomCode);
  const players = useAppStore((state) => state.players);
  const onlineCount = useAppStore((state) => state.onlineCount);
  const playerName = useAppStore((state) => state.playerName);
  const setLobbyPanel = useAppStore((state) => state.setLobbyPanel);
  const roomRequest = useAppStore((state) => state.roomRequest);
  const activeSession = phase === 'matching' || phase === 'waiting';
  const panelIndex = NAV_ITEMS.findIndex(([key]) => key === panel);

  return (
    <main className="lobby-screen">
      <header className="lobby-header">
        <div className="brand-lockup">
          {openAccount ? (
            <button className="account-trigger" aria-label="账号管理" onClick={() => openAccount('home')}>
              <img src={avatar} alt="" />
            </button>
          ) : <img className="brand-mark" src={landlordLogo} alt="" width={44} height={44} />}
          <div>
            <h1>斗地主</h1>
            <p>{playerName ? `${playerName}，准备开局` : '轻量牌桌，快速开局'}</p>
          </div>
        </div>
        <div className="lobby-header-tools">
          <SoundToggle />
          <div className="lobby-status">
            <span className="status-dot" />
            在线 {onlineCount || 0}
          </div>
        </div>
      </header>

      {phase === 'matching' ? <MatchingPanel socket={socket} /> : null}
      {phase === 'waiting' ? <RoomWaiting socket={socket} roomCode={roomCode} players={players} /> : null}
      {!activeSession ? (
        panel === 'home' ? (
          <LobbyHome socket={socket} />
        ) : (
          <LobbySubPanel socket={socket} panel={panel} />
        )
      ) : null}

      <nav className={`bottom-nav${activeSession ? ' is-locked' : ''}`} aria-label="大厅导航">
        {!activeSession && (
          <span
            className="bottom-nav__highlight"
            aria-hidden="true"
            style={{ transform: `translateX(calc(${panelIndex} * (100% + var(--nav-gap))))` }}
          />
        )}
        {activeSession && (
          <span className="nav-session" id="lobby-nav-reason">
            {phase === 'waiting'
              ? '房间等待中 · 离开房间后可使用大厅导航'
              : '匹配中 · 匹配结束后可使用大厅导航'}
          </span>
        )}
        {NAV_ITEMS.map(([key, label]) => (
          <button
            key={key}
            disabled={activeSession || Boolean(roomRequest)}
            aria-current={!activeSession && panel === key ? 'page' : undefined}
            aria-describedby={activeSession ? 'lobby-nav-reason' : undefined}
            className={!activeSession && panel === key ? 'is-active' : ''}
            onClick={() => {
              setLobbyPanel(key);
            }}
          >
            {label}
          </button>
        ))}
      </nav>
    </main>
  );
}

function LobbySubPanel({ socket, panel }: LobbySubPanelProps) {
  if (panel === 'leaderboard') {
    return <LeaderboardPanel socket={socket} />;
  }
  if (panel === 'stats') {
    return <StatsPanel socket={socket} />;
  }
  return (
    <section className="sub-panel sub-panel--rules">
      <header className="sub-panel__head">
        <div className="rules-head-row">
          <h2>玩法说明</h2>
          <p>标准三人斗地主 · 分章速览</p>
        </div>
      </header>
      <RulesPanel />
    </section>
  );
}
