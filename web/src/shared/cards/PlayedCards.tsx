import type { CSSProperties } from 'react';
import type { CardInfo } from '../../protocol/types';
import { Card } from './Card';
import { sortPlayedCards } from './cardModel';
import { parseHand, type ParsedHand } from './rules';

/** Props for displaying a player's played hand on the table. */
export interface PlayedCardsProps {
  cards: CardInfo[];
  handType?: string;
  playerName?: string;
  compact?: boolean;
  isTarget?: boolean;
}

function splitPlay(cards: CardInfo[], hand: ParsedHand | null) {
  if (cards.length <= 13) return [cards];
  // Wrap long plays only, keeping each pair or trio intact.
  let split = Math.ceil(cards.length / 2);
  if (hand?.type === '飞机带单' || hand?.type === '飞机带对') split = hand.length * 3;
  else if (hand?.type === '连对') split = Math.ceil(hand.length / 2) * 2;
  else if (hand?.type === '飞机') split = Math.ceil(hand.length / 2) * 3;
  return [cards.slice(0, split), cards.slice(split)];
}

/** Renders a play in rank groups, keeping the original accessible reading order. */
export function PlayedCards({
  cards,
  handType,
  playerName,
  compact = false,
  isTarget = false
}: PlayedCardsProps) {
  if (!cards.length) {
    return <div className="played-cards played-cards--empty">等待出牌</div>;
  }

  const hand = parseHand(cards);
  const lines = splitPlay(sortPlayedCards(cards), hand);
  const longest = Math.max(...lines.map(line => line.length));
  const step = hand?.type === '王炸' ? 1.06 : .52;
  const layout = {
    '--units': 1 + (longest - 1) * step,
    '--single-line-units': 1 + (cards.length - 1) * step,
    '--played-step': step,
    '--played-bias': longest <= 2 ? '21cqw' : longest <= 5 ? '15cqw' : longest <= 9 ? '10cqw' : '6cqw'
  } as CSSProperties;
  const label = handType || hand?.type;
  return (
    <div className={`played-cards ${compact ? 'played-cards--compact' : ''}`} style={layout}>
      <div className="played-cards__meta">
        {isTarget ? <b className="played-cards__target-label">待压过</b> : null}
        {playerName ? <span title={playerName}>{playerName}</span> : null}
        {label ? <strong title={label}>{label}</strong> : null}
        <small>· {cards.length} 张</small>
      </div>
      <div
        className={`played-cards__row${cards.length === 1 ? ' played-cards__row--single' : ''}`}
        data-hand={hand?.type}
        role="region"
        aria-label="已出牌"
      >
        {lines.map(line => (
          <div className="played-cards__line" key={`${line[0].suit}_${line[0].rank}`}>
            {line.map(card => (
              <Card key={`${card.suit}_${card.rank}`} card={card} size="played" />
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}
