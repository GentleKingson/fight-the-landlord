# Lobby logo

- `landlord-logo.png` is the original, unmodified 1254 × 1254 transparent design source.
- `landlord-logo-176.webp` is the runtime asset: 176 × 176 with lossless WebP encoding and transparency. This supports up to 4× pixel density at the largest 44px display size. The header also uses 36px and 32px sizes on smaller viewports.
- Only import the WebP in application code, so Vite does not include the full-size source in the production assets.

Regenerate from the repository root with ImageMagick:

```sh
magick web/src/assets/landlord-logo.png -filter Lanczos -resize 176x176 -strip -define webp:lossless=true web/src/assets/landlord-logo-176.webp
```

The runtime asset is 26,300 bytes versus 1,073,837 bytes for the source (97.6% smaller). The browser regression test enforces a 32 KiB payload budget and checks its decoded dimensions and responsive layout.

## 地中海航海俱乐部 scene backgrounds

The outer `.app-shell` switches `data-scene` with the game phase:

- `lobby`: terrace card game for the lobby, leaderboard, stats and rules.
- `matching`: departing ocean liner.
- `waiting`: harbor terrace while waiting for other players.
- `table`: Riviera compass and coastline throughout dealing, bidding, play, reveal and review.
- `settlement`: sunset terrace for victory. The defeat outcome selects the blue-hour `scene-defeat` set.

Each scene provides three metadata-free lossy VP8 WebP runtime variants:

- `scene-*-960.webp`: 960 × 540 (40 KiB budget), for landscape viewports up to 960 CSS pixels wide.
- `scene-*-1600.webp`: 1600 × 900 (72 KiB budget), for wider desktop/landscape viewports.
- `scene-*-portrait-900.webp`: 900 × 1600 (60 KiB budget), for portrait viewports (`orientation: portrait`).

`.app-shell::before` adds an isolated, non-interactive (`pointer-events: none; z-index: -1`) edge-contrast veil behind content so headers, navigation bars, and panels remain legible across aspect ratios without layout boxes or input interception. Each viewport requests only the single variant matching the active scene and orientation; Vite emits hashed `/assets/` URLs compatible with the Go static server.

For the Riviera table, use full-frame resizing (`-resize 1600x900!` at quality 56, `960x540!` at quality 68 and `900x1600!` at quality 66) to keep the compass and edge markings visible.

For the other scenes, use illustration-only crops without UI. Resize to the target width and extend the canvas downwards with navy (`-gravity north -background '#052449' -extent WIDTHxHEIGHT`). Match the artwork height to `--shore` in app.css. Encode with `-strip -quality 82 -define webp:method=6 -define webp:pass=5 -define webp:target-size=BYTES` using the variant budget minus 2048 bytes.

Check decoded dimensions, payload budgets and scene selection when replacing artwork. Browser and device-specific presentation remains part of manual acceptance.

## Table portraits

The live table uses 192 × 192 WebP portraits (quality 80, method 6) by seat. The left and right
opponents use `riviera-01` and `riviera-02`, and the local player uses
`riviera-09`. The role label changes after bidding while portraits stay fixed.
A failed image falls back to the first Unicode character of the name.
The waiting room uses seat numbers as fallbacks. Stats and rankings reuse the local portrait. Other ranking portraits are decorative placeholders based on player IDs.
Use `PlayerInfo.is_bot` to identify bots, never the name or portrait.

## Lobby music

The master is `docs/riviera/Seaside-loop-19.2LUFS.wav`. Generate the two
runtime files from the repository root with FFmpeg. The MP3 gain compensates
for the measured encoder level change. Both decoded files measure −19.2 LUFS
and contain 1,582,848 samples per channel at 48 kHz.

```sh
ffmpeg -i docs/riviera/Seaside-loop-19.2LUFS.wav -map_metadata -1 -c:a libopus -b:a 80k -vbr constrained -application audio web/src/assets/audio/lobby/bgm_welcome.ogg
ffmpeg -i docs/riviera/Seaside-loop-19.2LUFS.wav -map_metadata -1 -af volume=0.4dB -c:a libmp3lame -b:a 96k -write_xing 1 web/src/assets/audio/lobby/bgm_welcome.mp3
```
