# Lobby logo

- `landlord-logo.png` is the original, unmodified 1254 × 1254 transparent design source.
- `landlord-logo-176.webp` is the runtime asset: 176 × 176 with lossless WebP encoding and transparency. This supports up to 4× pixel density at the largest 44px display size. The header also uses 36px and 32px sizes on smaller viewports.
- Only import the WebP in application code, so Vite does not include the full-size source in the production assets.

Regenerate from the repository root with ImageMagick:

```sh
magick web/src/assets/landlord-logo.png -filter Lanczos -resize 176x176 -strip -define webp:lossless=true web/src/assets/landlord-logo-176.webp
```

The runtime asset is 26,300 bytes versus 1,073,837 bytes for the source (97.6% smaller). The browser regression test enforces a 32 KiB payload budget and checks its decoded dimensions and responsive layout.

## 晴空小镇 scene backgrounds

The outer `.app-shell` switches `data-scene` with the game phase:

- `lobby`: sunny bay for the lobby, leaderboard, stats, rules and matchmaking.
- `waiting`: striped terrace awning while waiting for other players.
- `table`: muted blue water and a sailboat throughout dealing, bidding and play.
- `settlement`: sunset terrace for hand reveal, review and results.

Each scene provides three metadata-free lossy VP8 WebP runtime variants:

- `scene-*-960.webp`: 960 × 540 (40 KiB budget), for landscape viewports up to 960 CSS pixels wide.
- `scene-*-1600.webp`: 1600 × 900 (72 KiB budget), for wider desktop/landscape viewports.
- `scene-*-portrait-900.webp`: 900 × 1600 (60 KiB budget), for portrait viewports (`orientation: portrait`).

`.app-shell::before` adds an isolated, non-interactive (`pointer-events: none; z-index: -1`) edge-contrast veil behind content so headers, navigation bars, and panels remain legible across aspect ratios without layout boxes or input interception. Each viewport requests only the single variant matching the active scene and orientation; Vite emits hashed `/assets/` URLs compatible with the Go static server.

To regenerate any scene's runtime variants from its landscape and portrait masters with ImageMagick:

```sh
convert "$LANDSCAPE_SRC" -filter Lanczos -resize 960x540^ -gravity center -extent 960x540 -strip -quality 80 -define webp:method=6 web/src/assets/scene-NAME-960.webp
convert "$LANDSCAPE_SRC" -filter Lanczos -resize 1600x900^ -gravity center -extent 1600x900 -strip -quality 80 -define webp:method=6 web/src/assets/scene-NAME-1600.webp
convert "$PORTRAIT_SRC" -filter Lanczos -resize 900x1600^ -gravity center -extent 900x1600 -strip -quality 80 -define webp:method=6 web/src/assets/scene-NAME-portrait-900.webp
```

Check decoded dimensions, payload budgets and scene selection when replacing artwork. Browser and device-specific presentation remains part of manual acceptance.

## Table portraits

All seats use `farmer.svg` while dealing and bidding. Once roles are known,
the landlord switches to `lord.svg`, including in `?demo=practice` and after
reconnect. A failed image falls back to the first Unicode character of the name.
Use `PlayerInfo.is_bot` to identify bots, never the name or portrait.
