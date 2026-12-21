import { useState } from 'react';

/** Props for rendering a player's seat avatar with initial-character fallback. */
export interface PlayerAvatarProps {
  name: string;
  src?: string;
  landlord?: boolean;
}

/** Renders a player's avatar illustration with automatic text-initial fallback on error. */
export function PlayerAvatar({ name, src, landlord }: PlayerAvatarProps) {
  const [failedSrc, setFailedSrc] = useState<string>();
  return (
    <span className="player-avatar" aria-hidden="true">
      {Array.from(name)[0] || '?'}
      {src && src !== failedSrc ? (
        <img
          src={src}
          alt=""
          width={192}
          height={192}
          decoding="async"
          draggable={false}
          onError={() => {
            setFailedSrc(src);
          }}
        />
      ) : null}
      {landlord && (
        <svg className="landlord-crown" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="M11.562 3.266a.5.5 0 0 1 .876 0L15.39 8.87a1 1 0 0 0 1.516.294L21.183 5.5a.5.5 0 0 1 .798.519l-2.834 10.246a1 1 0 0 1-.956.734H5.81a1 1 0 0 1-.957-.734L2.02 6.02a.5.5 0 0 1 .798-.519l4.276 3.664a1 1 0 0 0 1.516-.294z" />
          <path d="M5 21h14" />
        </svg>
      )}
    </span>
  );
}
