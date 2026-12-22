# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primary users are web players who are tired of rigged dealing, pay-to-win beans, and engagement-manipulating matchmaking in commercial card apps, and want to play a few fair rounds of classic 3-player Dou Dizhu anytime on desktop or mobile browsers—whether practicing solo against AI, opening a private room with friends, or joining quick online matchmaking.

## Product Purpose

Fight the Landlord (斗地主) provides a lightweight, browser-based classic 3-player Dou Dizhu game with online matchmaking, private friend rooms, tiered AI practice, persistent reconnect, and passwordless cross-device accounts.

It exists to return Dou Dizhu to pure luck and skill—no deck rigging, no algorithmic win/loss steering, no ads, and no in-app purchases.

Success means delivering a zero-friction, distraction-free fair card-table experience: players can open the site and start playing immediately, never lose an in-progress game to page refreshes, network drops, or server restarts, and play just as comfortably on mobile as on desktop.

## Positioning

An open-source (GPL-3.0), verifiably fair web Dou Dizhu that commercial card platforms cannot truthfully copy without abandoning their monetization model:

- True random dealing and pure matchmaking with zero deck-rigging or retention algorithms.
- Permanently free of ads, in-app purchases, and paid virtual currency.
- Zero-registration guest play with cross-device login via 6-digit pairing codes or QR scan and one-time recovery codes.
- Classic 3-player rules aligned across Go, TypeScript, and Python against a single shared test corpus (`testdata/classic-rules.json`), paired with 7-tier neural AI (L0–L6) and an adaptive Casual mode that adjusts opponent skill only between games while preserving fair random dealing.

## Operating Context

- **Environment**: Desktop and mobile browsers (portrait and landscape, installable as a PWA) served alongside a single-instance Go HTTP/WebSocket backend with SQLite WAL persistence. Legacy CLI clients are retired.
- **Core workflows**:
  - **Quick match (快速开局)**: Join the online 3-player matchmaking queue (optional bot fill after wait timeout).
  - **Friend rooms (创建房间 / 加入房间 / 可加入房间)**: Create a room, share or copy the 6-digit room code (Clipboard API / Web Share), and play with friends.
  - **AI practice (人机练习)**: Play immediately against two AI opponents using either adaptive Casual mode (休闲模式, calibrated over the last 20 valid games) or a fixed difficulty from L0 新手 through L6 宗师.
  - **Cross-device continuity**: Automatic guest identity on first visit; link up to 5 browser sessions via 6-digit pairing code or QR code, recover accounts with a single-use recovery code, confirm intentional multi-tab takeover (`4001`), and recover active games across refreshes, disconnects, and server restarts.
  - **Optional anonymous data collection**: When enabled by the host (`COLLECT_TRAINING_DATA`), the app displays a transparent notice banner stating that anonymous game actions and outcomes are logged for AI training without nicknames, chat, or reconnect tokens.

## Capabilities and Constraints

- **Confirmed gameplay & feature scope**:
  - Classic 3-player Dou Dizhu rules: 17/17/17 + 3 bottom cards, random first bidder, 叫地主 / 抢地主 / 反抢 / 流局重发, multipliers for 抢地主, bombs, rocket, spring (春天), and anti-spring (反春天), and zero-sum scoring (`docs/classic-rules.md`).
  - Ranked vs. practice separation: any table with a bot (including bot-filled quick match) is treated as practice—scores display normally for the round without updating leaderboard score, win rate, or streaks. All-human games update personal stats (我的战绩) and HKT daily/weekly leaderboards (战绩榜).
  - In-game utilities & audio: card counter (记牌器), action history (历史), rules panel (规则), basic play hints (提示) alongside unrestricted manual card selection, plus 67 game sound effects and lobby background music with persisted mute preference and real-time-only playback (no audio replay on reconnect).
  - Resilient session timers: 30s turn timeout, 15s bid timeout, cumulative offline reconnect grace window before automated托管, 2-minute post-game settlement retention, and SQLite WAL restart recovery.
- **Binding constraints**:
  - Permanently no deck rigging, no algorithmic win/loss manipulation, no ads, and no in-app purchases or monetization walls.
  - Permanently preserve the zero-registration guest + 6-digit pairing / QR / one-time recovery-code account model.
  - Server-authoritative game state and rule validation; `internal/protocol/proto/*.proto` is the single protocol source of truth across Go and Web.
  - Explicit rule exclusions: no 明牌 (open cards), no extra doubling (加倍), no 癞子 (wildcards), no 4-player mode, and no CLI client.
- **Terminology**: 斗地主, 地主, 农民, 叫地主, 抢地主, 反抢, 流局, 底牌, 春天, 反春天, 记牌器, 人机练习, 休闲模式, L0 新手–L6 宗师, 配对码, 恢复码, 战绩榜, 我的战绩.
- **Undecided / open decisions**:
  - Multi-language support beyond Simplified Chinese (`zh-CN`) is undecided (currently `zh-CN` only).
  - Whether the existing "地中海航海俱乐部" (Riviera) visual theme is a permanent brand constraint or open to future visual evolution is not formally locked.

## Brand Commitments

- **Name**: 斗地主 (`fight-the-landlord`).
- **License & voice**: GPL-3.0 open-source; plainspoken, direct Simplified Chinese UX copy focused on clarity, rule transparency, and trust rather than promotional hype.
- **Existing brand & media assets**:
  - Logo source and runtime asset: `docs/logo.png`, `web/src/assets/landlord-logo.png`, `web/src/assets/landlord-logo-176.webp`.
  - Scene background masters and responsive AVIF/WebP sets: `docs/riviera/`, `web/src/assets/scene-*`.
  - Seat and bot portraits: `web/src/assets/riviera-01.webp`, `riviera-02.webp`, `riviera-09.webp`, `web/src/assets/bot-avatars/`.
  - Audio masters and runtime assets: `docs/riviera/Seaside-loop-19.2LUFS.wav`, `docs/riviera/Deal-G-Light.wav`, `web/src/assets/audio/`.

## Evidence on Hand

- **Product & architecture documentation**: `README.md`, `docs/classic-rules.md`, `docs/web-play.md`, `docs/restart-recovery.md`, `docs/persistent-reconnect.md`, `docs/ggml-sqlite-acceptance.md`, `docs/marvel-v1.3-acceptance.md`.
- **Shared cross-language rules corpus**: `testdata/classic-rules.json` (verified across Go `internal/game/rule`, Web `web/src/shared/cards/rules.ts`, and Python `douzero/`).
- **Working web app & built-in preview states**: `web/` supports offline UI preview query parameters (`?demo=lobby`, `?demo=bidding`, `?demo=table`, `?demo=result`, `?demo=practice`), plus reference screenshot `docs/web-table.png` and mockups in `docs/riviera/`.
- **Automated verification suites**: `web/tests/` (Vitest unit, component, audio, accessibility, and socket tests) and `web/tests/e2e/` (Playwright E2E specs).
- **Absences (do not fabricate)**: No user testimonials, press quotes, player-count marketing claims, commercial pricing, or Git-tracked AI model weights (`.pt`/`.gguf` are user-provided at deploy time).

## Product Principles

1. **Verifiable fairness over engagement tricks**: True random dealing, transparent scoring, and open rules are non-negotiable; adaptive AI adjusts only between games and never touches the deck.
2. **Zero-friction entry and unbroken continuity**: Guests play immediately without sign-up walls, pair devices without passwords, and recover live games across refreshes, drops, and restarts.
3. **Calm, distraction-free play**: No ads, monetization nags, or unnecessary audio interruptions—keep state, turn timers, and optional table tools clear and out of the way.
4. **Desktop and mobile parity**: Lobby, bidding, hand selection, utility drawers, and settlement must remain equally legible and operable across desktop and mobile portrait/landscape viewports.
5. **Honest boundaries**: Keep bot/practice games strictly separate from ranked standings, document unconfirmed rule edge cases transparently, and disclose optional training telemetry clearly.

## Accessibility & Inclusion

- **Established codebase baseline**: Automated `axe-core` checks (`web/tests/accessibility.test.tsx`), semantic `listbox`/`option` hand navigation with roving `tabindex` and Arrow/Enter/Space keyboard interaction, `aria-live` status announcements (room-code copy, casual stats, connection/error states), `zh-CN` IME-safe form submission, visual countdown timers independent of audio mute, and mobile `visualViewport` keyboard handling.
- **Formal standard target**: Undecided (no formal WCAG conformance level explicitly mandated yet; preserve existing automated checks and accessible interaction patterns).
