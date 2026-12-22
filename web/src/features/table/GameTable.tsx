import { OpenAccount } from '../../account/entry';
import { EndBoard, GameEnd } from './GameEnd';
import { UtilityDrawerPanel } from './UtilityDrawer';
import { useContext, useEffect, useMemo, useRef, useState } from 'react';
import { SoundToggle } from '../../audio/SoundToggle';
import { MsgType, type CardInfo, type PlayerInfo } from '../../protocol/types';
import type { Phase, UtilityDrawer } from '../../stores/types';
import { Card } from '../../shared/cards/Card';
import { Hand } from '../../shared/cards/Hand';
import { PlayedCards } from '../../shared/cards/PlayedCards';
import { cardKey, generateSimpleSuggestions, summarizeHand } from '../../shared/cards/cardModel';
import { canBeat, handSignature, parseHand } from '../../shared/cards/rules';
import { Icon } from '../../shared/ui/Icon';
import { isReady, useAppStore } from '../../stores/appStore';
import { warningSeconds } from '../../transport/clock';
import type { AppState, SeatAction } from '../../stores/types';
import type { GameSocket } from '../../transport/wsClient';
import { DealAnimation } from './DealAnimation';
import { PlayerAvatar } from './PlayerAvatar';
import { BOT_AVATARS } from './botAvatars';
import { useDealPresentation } from './useDealPresentation';
import selfAvatar from '../../assets/riviera-09.webp';

/** Props for the main live game table view. */
export interface GameTableProps {
  socket: GameSocket;
}

interface HintSession {
  context: string;
  suggestions: CardInfo[][];
}

interface SeatPlayedCardsProps {
  player?: PlayerInfo;
  action?: SeatAction;
  side: 'left' | 'me' | 'right';
  focusPlayerId: string;
}

interface BottomCardsProps {
  cards: CardInfo[];
  revealed: boolean;
}

interface ToolButtonProps {
  drawer: UtilityDrawer;
  label: string;
  icon: 'counter' | 'history' | 'rules';
}

interface SeatPanelProps {
  player?: PlayerInfo;
  side: 'left' | 'right';
  active: boolean;
  played: boolean;
  action?: SeatAction;
}

interface PlayerBadgeProps {
  side: SeatPanelProps['side'];
  player: PlayerInfo;
  active: boolean;
  action?: SeatAction;
}

interface ActionBarProps extends GameTableProps {
  isMyTurn: boolean;
  phase: Phase;
}

interface ActionSummaryProps {
  selectedCount: number;
  summary: string;
  reason?: string;
  blocked?: boolean;
}

interface ArrangedSeats {
  me?: PlayerInfo;
  left?: PlayerInfo;
  right?: PlayerInfo;
}

function selectTargetPlayerId(state: AppState): string {
  return state.phase === 'playing' && !state.mustPlay && state.lastPlayed.length > 0
    ? state.lastPlayedBy
    : '';
}

function seatActionLabel(action?: SeatAction): string {
  return action?.type === 'bid' ? action.label || '' : action?.type === 'pass' ? '不出' : '';
}

/** Renders the active Dou Dizhu table across dealing, bidding, and card-play phases. */
export function GameTable({ socket }: GameTableProps) {
  const end = useAppStore((state) => state.endSnapshot);
  const playerId = useAppStore((state) => end?.playerId ?? state.playerId);
  const players = useAppStore((state) => end?.players ?? state.players);
  const openAccount = useContext(OpenAccount);
  const phase = useAppStore((state) => state.phase);
  const currentTurn = useAppStore((state) => state.currentTurn);
  const bottomCards = useAppStore((state) => state.bottomCards);
  const bottomCardsRevealed = useAppStore((state) => state.bottomCardsRevealed);
  const seatActions = useAppStore((state) => state.seatActions);
  const targetPlayerId = useAppStore(selectTargetPlayerId);
  const baseScore = useAppStore((state) => end?.baseScore ?? state.baseScore);
  const multiplier = useAppStore((state) => end?.finalMultiplier ?? state.multiplier);
  const tier = useAppStore((state) => state.matchMode === 'practice' && state.defaultTier && state.practiceTier);
  const roomCode = useAppStore((state) => end?.roomCode ?? state.roomCode);
  const connected = useAppStore(isReady);
  const syncing = useAppStore((state) => state.syncing);
  const probing = useAppStore((state) => state.probing);
  const latency = useAppStore((state) => state.latency);
  const quality = !connected ? 'offline' : probing || latency >= 1000 ? 'poor' : latency >= 500 ? 'slow' : latency >= 250 ? 'fair' : 'good';
  const drawer = useAppStore((state) => state.drawer);
  const setDrawer = useAppStore((state) => state.setDrawer);
  const turnPaused = useAppStore((state) => state.turnPaused);
  const isMyTurn = !turnPaused && (phase === 'bidding' || phase === 'playing') && currentTurn === playerId;
  const seats = useMemo(() => arrangeSeats(players, playerId), [players, playerId]);
  const mustPlay = useAppStore((state) => state.mustPlay);
  const isGrabTurn = useAppStore((state) => state.isGrabTurn);
  const focusPlayerId = end?.winnerId ?? targetPlayerId;
  const bothOpponents = seats.left && seats.right &&
    (targetPlayerId === seats.left.id || targetPlayerId === seats.right.id) &&
    seatActions[seats.left.id]?.type === 'play' && seatActions[seats.right.id]?.type === 'play';
  const isBidding = phase === 'bidding' || phase === 'dealing';
  const myAvatar = <PlayerAvatar name={seats.me?.name || '我'} src={selfAvatar} landlord={!isBidding && seats.me?.is_landlord} />;

  return (
    <main className="table-screen live-table">
      <header className="table-topbar" aria-label="牌桌状态">
        <div className="table-island table-island--left">
          <div className="table-brand">
            <span className="table-brand__logo">{tier === 'casual' ? '休闲模式' : tier ? `练习局 ${tier}` : players.some((p) => p.is_bot) ? '练习局' : '斗地主'}</span>
            {roomCode && <span aria-label={`房间号 ${roomCode}`}><span className="room-prefix">房间号 </span>{roomCode}</span>}
          </div>
          <span className="table-island__sep" aria-hidden="true" />
          <div className="table-score-strip">
            <span>底分 {baseScore || '—'}</span>
            <strong key={multiplier}>倍数 {multiplier ? `x${multiplier}` : '—'}</strong>
          </div>
        </div>

        <div className="table-island table-island--center">
          <BottomCards cards={bottomCards} revealed={bottomCardsRevealed} />
        </div>

        <div className="table-island table-island--right">
          <div className={`table-network is-${quality}`} role="status">
            <span className="network-dot" />
            <span>{syncing ? '同步牌局' : !connected ? '连接中断' : probing ? '检测网络' : latency ? `${latency}ms` : '已连接'}</span>
          </div>
          <div className="table-tools">
            {tier === 'casual' && phase !== 'game_over' && (
              <button className="casual-leave" disabled={!connected} onClick={() => {
                if (window.confirm('退出休闲模式？本局不计战绩，也不会调整难度。') && !socket.send(MsgType.LeaveRoom)) {
                  useAppStore.getState().setError('退出失败，请等待连接恢复后重试');
                }
              }}>退出</button>
            )}
            <SoundToggle />
            <ToolButton drawer="counter" label="记牌器" icon="counter" />
            <ToolButton drawer="history" label="历史" icon="history" />
            <ToolButton drawer="rules" label="规则" icon="rules" />
          </div>
        </div>
      </header>

      <section className="live-arena" aria-label="斗地主牌桌">
        <OpponentRow seats={seats} focusPlayerId={focusPlayerId} />

        {end ? <EndBoard left={seats.left} right={seats.right} snapshot={end} /> : phase !== 'game_over' && (
          <div className={`felt-table${bothOpponents ? ' felt-table--both' : ''}`}>
            {phase === 'dealing' ? (
              <div className="deal-origin" />
            ) : phase === 'bidding' ? (
              <div className="table-center-hint">{isMyTurn ? '轮到你' : '等待其他玩家'}{isGrabTurn ? '抢' : '叫'}地主</div>
            ) : (
              <>
                {mustPlay && <div className="table-center-hint">{isMyTurn ? '请首出' : '等待首出'}</div>}
                <SeatPlayedCards
                  player={seats.left}
                  action={seats.left ? seatActions[seats.left.id] : undefined}
                  side="left"
                  focusPlayerId={focusPlayerId}
                />
                <SeatPlayedCards
                  player={seats.me}
                  action={seats.me ? seatActions[seats.me.id] : undefined}
                  side="me"
                  focusPlayerId={focusPlayerId}
                />
                <SeatPlayedCards
                  player={seats.right}
                  action={seats.right ? seatActions[seats.right.id] : undefined}
                  side="right"
                  focusPlayerId={focusPlayerId}
                />
              </>
            )}
          </div>
        )}
      </section>

      <PlayerHand phase={phase} active={isMyTurn} played={focusPlayerId === playerId}>
        {
          openAccount ? <button className="account-trigger" aria-label="连接新设备" onClick={() => openAccount('connect')}>
            {myAvatar}
          </button> : myAvatar
        }
        <strong>{seats.me?.name || '我'} · {isBidding ? '待定' : seats.me?.is_landlord ? '地主' : '农民'}</strong>
      </PlayerHand>
      {phase === 'game_over' ? <GameEnd /> : phase !== 'dealing' && (
        <ActionBar socket={socket} isMyTurn={isMyTurn} phase={phase} />
      )}
      <UtilityDrawerPanel
        key={roomCode}
        drawer={drawer}
        onClose={() => {
          setDrawer('none');
        }}
      />
    </main>
  );
}

function PlayerHand({ phase, active, played, children }: {
  phase: Phase;
  active: boolean;
  played: boolean;
  children: React.ReactNode;
}) {
  const turnToken = useAppStore((state) => state.turnToken);
  const end = useAppStore((state) => state.endSnapshot);
  const remaining = end?.playerHands.find((item) => item.player_id === end.playerId);
  const hand = useAppStore((state) => remaining?.cards ?? state.hand);
  const deal = useAppStore((state) => state.deal);
  const presentation = useDealPresentation(phase === 'dealing' ? deal : null, hand.length);
  const selectedCards = useAppStore((state) => state.selectedCards);
  const toggleCard = useAppStore((state) => state.toggleCard);
  const setSelection = useAppStore((state) => state.setSelection);
  return (
    <>
      <div className={`hand-heading${active ? ' is-active' : ''}${played ? ' has-played' : ''}`}>
        {children}
        <span className={phase === 'playing' && hand.length <= 2 ? 'cards-warning' : undefined}>
          {end?.winnerId && end.winnerId === end.playerId ? '已出完' : (
            <>{phase === 'playing' && hand.length <= 2 ? '⚠ ' : ''}手牌 {presentation.visibleCount} 张</>
          )}
        </span>
      </div>
      <section className="hand-zone" aria-label={end ? '我剩余手牌' : undefined}>
        <Hand
          cards={hand}
          turnToken={turnToken}
          visibleCount={presentation.visibleCount}
          selected={selectedCards}
          disabled={phase !== 'playing'}
          revealed={phase === 'game_over'}
          onToggle={toggleCard}
          onRangeSelect={setSelection}
        />
      </section>

      {phase === 'dealing' && (
        <>
          <section className="action-bar action-bar--dealing" role="status">
            <small>{presentation.finished ? '等待叫地主通知…' : '正在发牌…'}</small>
          </section>
          <DealAnimation deal={deal} count={hand.length} {...presentation} />
        </>
      )}
    </>
  );
}

function SeatPlayedCards({ player, action, side, focusPlayerId }: SeatPlayedCardsProps) {
  const targetPlayerId = useAppStore(selectTargetPlayerId);
  const cards = action?.type === 'play' ? action.cards : undefined;
  const isTarget = Boolean(cards?.length && targetPlayerId && player?.id === targetPlayerId);
  const isFocus = Boolean(cards?.length && focusPlayerId && player?.id === focusPlayerId);
  return (
    <section
      className={`played-seat played-seat--${side}${isTarget ? ' played-seat--target' : ''}${isFocus ? ' played-seat--focus' : ''}`}
      aria-label={player && cards?.length ? `${player.name}的出牌` : undefined}
    >
      {cards?.length ? (
        <PlayedCards
          key={cards.map(cardKey).join(',')}
          cards={cards}
          handType={action?.hand_type}
          playerName={player?.name}
          isTarget={isTarget}
        />
      ) : null}
    </section>
  );
}

function BottomCards({ cards, revealed }: BottomCardsProps) {
  return (
    <div className={`bottom-cards ${revealed ? 'is-revealed' : 'is-hidden'}`} aria-label="底牌">
      <span>{revealed ? '底牌' : '底牌未揭'}</span>
      <div>
        {revealed && cards.length ? (
          cards.map((card, index) => (
            <Card key={`${card.suit}_${card.rank}_${index}`} card={card} size="mini" />
          ))
        ) : (
          <>
            <span className="mini-card-placeholder" />
            <span className="mini-card-placeholder" />
            <span className="mini-card-placeholder" />
          </>
        )}
      </div>
    </div>
  );
}

function ToolButton({ drawer, label, icon }: ToolButtonProps) {
  const setDrawer = useAppStore((state) => state.setDrawer);
  const open = useAppStore((state) => state.drawer === drawer);
  return (
    <button
      type="button"
      className="tool-button"
      data-drawer={drawer}
      onClick={() => {
        setDrawer(open ? 'none' : drawer);
      }}
      title={label}
      aria-label={label}
      aria-expanded={open}
      aria-controls={open ? 'table-utility-drawer' : undefined}
    >
      <Icon name={icon} />
      <span>{label}</span>
    </button>
  );
}

function SeatPanel({ player, side, active, action, played }: SeatPanelProps) {
  if (!player) {
    return <aside className={`seat-panel seat-panel--${side}`} aria-hidden="true" />;
  }
  return (
    <aside className={`seat-panel seat-panel--${side} ${played ? 'has-played' : ''}`}>
      <PlayerBadge side={side} player={player} active={active} action={action} />
    </aside>
  );
}

function PlayerBadge({ side, player, active, action }: PlayerBadgeProps) {
  const phase = useAppStore((state) => state.phase);
  const pendingRole = phase === 'dealing' || phase === 'bidding';
  const landlord = !pendingRole && player.is_landlord;
  const low = phase === 'playing' && player.cards_count > 0 && player.cards_count <= 2;
  const actionLabel = seatActionLabel(action);
  return (
    <div className={`player-badge ${active ? 'is-active' : ''} ${landlord ? 'is-landlord' : ''}`}>
      <PlayerAvatar name={player.name} src={player.is_bot ? BOT_AVATARS[side === 'left' ? 0 : 1] : selfAvatar} landlord={landlord} />
      <div className="player-info">
        <div className="player-identity">
          <strong title={player.name}>{player.name}</strong>
          <span>
            {pendingRole ? '身份待定' : player.is_landlord ? '地主' : '农民'}
            {active ? ' · 行动中' : ''}
          </span>
        </div>
        <span className={low ? 'cards-warning' : 'cards-remaining'} role={low ? 'status' : undefined}>
          {low ? '⚠ ' : ''}剩余 <b key={player.cards_count}>{player.cards_count || 0}</b> 张
        </span>
      </div>
      {actionLabel ? (
        <em key={actionLabel} className="player-action" title={actionLabel}>
          {actionLabel}
        </em>
      ) : null}
      {!player.online ? <em className="player-offline">离线</em> : null}
    </div>
  );
}

function OpponentRow({ seats, focusPlayerId }: { seats: ArrangedSeats; focusPlayerId: string }) {
  const actions = useAppStore((state) => state.seatActions);
  const currentTurn = useAppStore((state) => state.currentTurn);
  const timeout = useAppStore((state) => state.timeout);
  const paused = useAppStore((state) => state.turnPaused);
  const timerStart = useAppStore((state) => state.timerStart);
  const phase = useAppStore((state) => state.phase);
  const running = !paused && (phase === 'playing' || phase === 'bidding');
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (phase === 'game_over') return;
    const id = window.setInterval(() => {
      setNow(Date.now());
    }, 400);
    return () => {
      window.clearInterval(id);
    };
  }, [phase]);

  const seconds = Math.max(0, timeout - Math.max(0, now - timerStart) / 1000);
  function seat(side: 'left' | 'right') {
    const player = seats[side];
    return (
      <SeatPanel
        player={player}
        side={side}
        played={focusPlayerId === player?.id}
        active={running && currentTurn === player?.id}
        action={phase !== 'game_over' && player ? actions[player.id] : undefined}
      />
    );
  }

  return (
    <div className="opponent-row" style={{ '--turn-arc': `${timeout ? seconds / timeout : 0}turn` } as React.CSSProperties}>
      {seat('left')}
      <TurnBanner remaining={Math.ceil(seconds)} />
      {seat('right')}
    </div>
  );
}

function TurnBanner({ remaining }: { remaining: number }) {
  const playerId = useAppStore((state) => state.playerId);
  const players = useAppStore((state) => state.players);
  const currentTurn = useAppStore((state) => state.currentTurn);
  const paused = useAppStore((state) => state.turnPaused);
  const warning = useAppStore((state) => warningSeconds(state.latency));
  const phase = useAppStore((state) => state.phase);
  const isGrabTurn = useAppStore((state) => state.isGrabTurn);
  const recentActions = useAppStore((state) => state.recentActions);
  const winnerName = useAppStore((state) => state.endSnapshot?.winnerName);
  const targetPlayerId = useAppStore(selectTargetPlayerId);
  const lastPlayedName = useAppStore((state) => state.lastPlayedName);
  const mustPlay = useAppStore((state) => state.mustPlay);

  if (phase === 'game_over') {
    return (
      <div className="turn-banner" role="status">
        <div className="turn-banner__copy">
          <strong>{winnerName ? `${winnerName} 获胜` : '等待结算'}</strong>
          <span>本局已结束</span>
        </div>
      </div>
    );
  }

  const actor = players.find((player) => player.id === currentTurn);
  const isMe = currentTurn === playerId;
  const lastBid = [...recentActions].reverse().find((action) => action.type === 'bid');
  const title = isMe ? '轮到你' : `等待 ${actor?.name || '玩家'}`;
  const subtitle =
    phase === 'bidding'
      ? lastBid?.label
        ? `${lastBid.player_name || '玩家'}：${lastBid.label}`
        : isGrabTurn
          ? '抢地主阶段'
          : '叫地主阶段'
      : mustPlay
        ? '新一轮，请出牌'
        : targetPlayerId
          ? `跟牌目标：${players.find((player) => player.id === targetPlayerId)?.name || lastPlayedName || '玩家'}`
          : '出牌阶段';

  return (
    <div
      className={`turn-banner ${isMe ? 'is-mine' : ''} ${isMe && remaining > 0 && remaining <= warning ? 'is-urgent' : ''}`}
    >
      {phase !== 'dealing' && !paused ? <time>{remaining || 0}</time> : null}
      <div className="turn-banner__copy" role="status" aria-atomic="true">
        <strong>{paused ? `等待${actor?.name || '玩家'}重连` : phase === 'dealing' ? '准备叫地主' : title}</strong>
        <span className={phase === 'playing' ? 'turn-banner__play-hint' : undefined}>
          {paused ? '回合计时已暂停' : phase === 'dealing' ? '发牌结束后开始叫地主' : subtitle}
        </span>
      </div>
    </div>
  );
}

function ActionBar({ socket, isMyTurn, phase }: ActionBarProps) {
  const hintSession = useRef<HintSession | null>(null);
  const hand = useAppStore((state) => state.hand);
  const selectedCards = useAppStore((state) => state.selectedCards);
  const lastPlayed = useAppStore((state) => state.lastPlayed);
  const mustPlay = useAppStore((state) => state.mustPlay);
  const isGrabTurn = useAppStore((state) => state.isGrabTurn);
  const clearSelection = useAppStore((state) => state.clearSelection);
  const selected = hand.filter((card) => selectedCards.has(cardKey(card)));
  const summary = summarizeHand(selected);
  const parsedHand = parseHand(selected);
  const connected = useAppStore(isReady);
  const syncing = useAppStore((state) => state.syncing);
  // The server sends the bid token in bid_turn immediately after the snapshot.
  const waitingForBid = useAppStore((state) => phase === 'bidding' && isMyTurn && !state.bidToken);
  const submission = useAppStore((state) => state.submission);
  const blocked = !connected || waitingForBid || submission === 'pending' || submission === 'unknown';
  const target = parseHand(lastPlayed);
  const reason =
    submission === 'unknown'
      ? '操作结果待核对，请勿重复提交'
      : submission === 'pending'
        ? '等待服务器确认，请勿重复提交'
        : !connected
          ? syncing ? '正在恢复牌局，请稍候' : '网络已断开，请等待连接恢复'
          : !isMyTurn
            ? '未轮到自己，可提前选牌'
            : !selected.length
              ? '请选择要出的牌'
              : !parsedHand
                ? '牌型错误，请重新选牌'
                : !mustPlay && lastPlayed.length > 0 && !canBeat(parsedHand, target)
                  ? target && parsedHand.type === target.type && parsedHand.length === target.length
                    ? '点数不足，需要大于当前出牌'
                    : '牌型不匹配，无法压过当前出牌'
                  : '';
  const canPlay = phase === 'playing' && !reason;

  function play() {
    if (!canPlay) {
      useAppStore.setState({ tableMessage: reason });
      return;
    }
    socket.send(MsgType.PlayCards, { cards: selected, turn_token: useAppStore.getState().turnToken });
  }

  function pass() {
    if (mustPlay) {
      useAppStore.setState({ tableMessage: '本轮必须出牌' });
      return;
    }
    socket.send(MsgType.Pass, { turn_token: useAppStore.getState().turnToken });
  }

  function hint() {
    const state = useAppStore.getState();
    if (state.phase !== 'playing' || state.currentTurn !== state.playerId) return;
    if (state.submission === 'rejected') {
      useAppStore.setState({ submission: 'idle', submissionMessage: '' });
    }
    const context = JSON.stringify([
      state.roundId,
      state.playerId,
      state.currentTurn,
      state.turnToken,
      state.hand.map((card) => cardKey(card)).sort(),
      state.lastPlayedBy,
      handSignature(state.lastPlayed),
      state.mustPlay
    ]);
    let session = hintSession.current;
    const isNewContext = session?.context !== context;
    if (!session || isNewContext) {
      session = {
        context,
        suggestions: generateSimpleSuggestions(state.hand, state.lastPlayed, state.mustPlay)
      };
      hintSession.current = session;
    }
    const suggestions = session.suggestions;
    if (!suggestions.length) {
      useAppStore.setState({ tableMessage: '暂无提示，请手动选牌' });
      return;
    }
    const selection = handSignature(state.hand.filter((card) => state.selectedCards.has(cardKey(card))));
    const current = isNewContext ? -1 : suggestions.findIndex((cards) => handSignature(cards) === selection);
    const index = (current + 1) % suggestions.length;
    useAppStore.setState({
      selectedCards: new Set(suggestions[index].map((card) => cardKey(card))),
      tableMessage: `提示 ${index + 1}/${suggestions.length}：${summarizeHand(suggestions[index])}${suggestions.length > 1 ? ' · 再点切换' : ''}`
    });
  }

  if (phase === 'bidding') {
    return (
      <section className="action-bar action-bar--bidding" aria-label="叫地主操作">
        {isMyTurn ? (
          <>
            <button
              className="secondary-action secondary-action--muted"
              disabled={blocked}
              onClick={() => {
                socket.send(MsgType.Bid, { bid: false, bid_token: useAppStore.getState().bidToken });
              }}
            >
              {isGrabTurn ? '不抢' : '不叫'}
            </button>
            <button
              className="primary-action"
              disabled={blocked}
              onClick={() => {
                socket.send(MsgType.Bid, { bid: true, bid_token: useAppStore.getState().bidToken });
              }}
            >
              {isGrabTurn ? '抢地主' : '叫地主'}
            </button>
          </>
        ) : (
          <span>等待其他玩家{isGrabTurn ? '抢地主' : '叫地主'}...</span>
        )}
        <ActionSummary selectedCount={0} summary="" blocked={blocked}
          reason={connected && waitingForBid ? '等待叫地主通知…' : blocked ? reason : ''} />
      </section>
    );
  }

  return (
    <section className="action-bar" aria-label="出牌操作">
      <button
        className="secondary-action secondary-action--blue"
        disabled={blocked || !isMyTurn || mustPlay}
        onClick={pass}
      >
        不出
      </button>
      <button
        className="secondary-action secondary-action--muted"
        disabled={!selectedCards.size}
        onClick={clearSelection}
      >
        重选
      </button>
      <button className="secondary-action secondary-action--green" disabled={!isMyTurn} onClick={hint}>
        提示
      </button>
      <button
        className="primary-action"
        disabled={!canPlay}
        aria-describedby="play-action-summary"
        onClick={play}
      >
        出牌
      </button>
      <ActionSummary selectedCount={selected.length} summary={summary} reason={reason} blocked={blocked} />
    </section>
  );
}

function ActionSummary({ selectedCount, summary, reason, blocked }: ActionSummaryProps) {
  const tableMessage = useAppStore((state) => state.tableMessage);
  const submissionMessage = useAppStore((state) => state.submissionMessage);
  const phase = useAppStore((state) => state.phase);
  const message = submissionMessage || tableMessage;
  const feedback = blocked
    ? submissionMessage || reason
    : message && reason && selectedCount > 0 && message !== reason
      ? `${message} · ${reason}`
      : message || reason;
  return (
    <small
      id="play-action-summary"
      role="status"
      aria-live="polite"
      aria-atomic="true"
      className={reason || tableMessage ? 'is-warning' : ''}
    >
      {feedback ||
        (phase === 'bidding'
          ? '请选择叫抢操作'
          : selectedCount
            ? `已选 ${selectedCount} 张 · ${summary}`
            : '选择手牌后出牌')}
    </small>
  );
}

function arrangeSeats(players: PlayerInfo[], playerId: string): ArrangedSeats {
  const me = players.find((player) => player.id === playerId);
  if (!me) return { left: players[2], right: players[1], me: players[0] };
  // Turns advance by seat + 1: the previous player sits left, the next sits right.
  const left = players.find((player) => player.seat === (me.seat + 2) % 3);
  const right = players.find((player) => player.seat === (me.seat + 1) % 3);
  return { me, left, right };
}
