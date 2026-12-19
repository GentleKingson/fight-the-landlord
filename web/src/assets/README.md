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

Each scene provides three viewport variants in two formats: **AVIF 4:4:4** (`yuv444p`, full-range BT.709/sRGB `nclx`) as the primary asset and **WebP** (`sharp-yuv`, `method=6`) as fallback, selected via CSS `image-set()`. Filenames keep the legacy `-960` / `-1600` / `-portrait-900` suffixes while storing native master crops without upscaling or distortion:

- `lobby`, `settlement`, `defeat`: `1520 × 439` (`1600`), `960 × 277` (`960`), `816 × 439` (`portrait-900`).
- `matching`: `1400 × 439` (`1600`), `960 × 301` (`960`), `960 × 439` (`portrait-900`).
- `waiting`: `1774 × 439` (`1600`), `960 × 238` (`960`), `852 × 1847` (`portrait-900`, full height preserved).
- `table`: `1672 × 941` (`1600`), `960 × 540` (`960`), `853 × 1844` (`portrait-900`, original 9:19.5 ratio preserved).

Non-table banner crops omit the solid `#052449` lower canvas; `app.css` fills below the image with `background-color: var(--sea)` and matches each artwork height via `--shore`. Encode parameters in `docs/riviera/masters/export.sh`:

- `table`: AVIF 4:4:4 `crf=22` (`cpu-used 4`), WebP `q=78` `sharp-yuv`.
- Other scenes: AVIF 4:4:4 `crf=26` (`cpu-used 4`), WebP `q=75` `sharp-yuv`.

Regenerate all 36 runtime files from the repository root:

```sh
bash docs/riviera/masters/export.sh web/src/assets
```

`@media` rules in `app.css`, `index.html`, and `App.tsx` switch to the `wide` variant on `(min-width: 961px)` or high-density landscape screens `(orientation: landscape) and (min-resolution: 2dppx)`. `.app-shell::before` adds the edge-contrast veil behind content (`pointer-events: none; z-index: -1`). Each browser downloads only the single matching AVIF (or WebP fallback) per active scene.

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
