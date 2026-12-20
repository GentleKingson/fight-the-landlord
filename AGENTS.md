## Grill Me Workflow

When the user explicitly requests "grill-me" or "使用 grill-me":

1. Locate the root of the selected Git repository.
2. Read `.agents/skills/grilling/SKILL.md` directly.
3. Follow its complete instructions as the active workflow.
4. Use repository evidence to resolve factual questions.
5. Wait for the user's decisions between rounds.
6. Do not modify project files until the user explicitly
   approves implementation.

This workflow must work without native skill registration,
skill discovery, slash commands, or the Skill tool. Regular
development, debugging, and refactoring requests without an
explicit "grill-me" trigger do not enter this workflow and
proceed directly under the global `AGENTS.md` rules.

## 日常开发与验证

- 按风险分层补测（废除旧版“默认零新增测试”）：纯静态样式、文案、音效或图片微调不新建测试；但凡修改或修复并发锁、连接生命周期、匹配队列、房间/对局状态机、SQLite 持久化、协议编解码、跨端牌型或推理服务逻辑，必须新建或扩写最小靶向回归测试（覆盖主路径与本次异常/并发交错）。日常仅运行受影响包或文件的定向测试，不盲跑全仓慢速套件或全量 E2E。
- 静态门禁：代码修改完成后必跑 `make check-fast`（串联 Go `build`/`vet`/增量 `golangci-lint`、严格 TypeScript `typecheck`、Python `ruff` 与协议生成一致性约束）。缺工具（环境冷启动可参考 `.agents/setup`）或检查失败要如实报告，不能跳过后声称通过。`make lint` 用于全量 Go 静态检查；`CHECK_BASE` 可覆盖默认的 `origin/main` 增量基线。
- 入口校验与锁粒度红线：
  - 修改外部输入、WebSocket 解码（`internal/protocol/convert/`）或房间/对局状态转换时，在所改入口先校验参数、目标类型、身份令牌（`bid_token` / `turn_token`）和合法阶段，失败立即返回明确协议错误（未知消息类型严禁静默回退 `json.Unmarshal`），不以静态检查代替运行时边界校验。
  - `server.connectionMu` 仅保护连接表读写、顶号替换与会话路由这一微秒级临界区，严禁持 `connectionMu` 跨越 SQLite 读写（如 `SaveGame`、`CasualTier`）或外部 HTTP 推理请求；后台定时协程与计时器（限流清理、状态监控、重连/补位 `Timer`）必须绑定 `Stop`/`Shutdown` 退出，切片出队时清空旧连接指针引用。
- 定向测试矩阵（按改动命中的模块执行）：
  - 并发、连接、匹配、状态机与存储（`internal/server/`、`internal/game/`、`internal/storage/`、`internal/bot/`）：对所改子包执行 `go test -race`（触及重连、重启恢复或牌局流转必跑 `go test -race ./internal/game/session ./internal/server`）。
  - 跨语言牌型契约（`testdata/classic-rules.json`、`internal/game/rule/`、`web/src/shared/cards/rules.ts`、`douzero/src/move_*.py`）：以 `testdata/classic-rules.json` 为唯一共享基准，同步跑通 `go test ./internal/game/rule`、`npm --prefix web test -- tests/rules.test.ts` 与 `uv run --project douzero --locked --only-group dev python -m unittest discover -s douzero/tests -p test_classic_rules.py`。
  - 前端状态、编解码与组件（`web/src/`）：定向执行 `npm --prefix web test -- tests/<对应测试>.test.ts(x)`。
  - Python 推理服务（`douzero/`）：开发快照默认仅装 `--only-group dev`（不含 `torch` 与本地模型权重），执行 `uv run --project douzero --locked --only-group dev python -m unittest discover -s douzero/tests` 验证 HTTP 协议与纯逻辑，不擅自联网全量拉取 PyTorch。
  - 发版或大改前，用户可显式调用 `make test-core` 运行共享牌型联调和界面 E2E 冒烟；CI 继续全量测试。
- 协议三方同步：`internal/protocol/proto/*.proto` 是唯一协议源；修改后执行 `make proto` 重新生成 `internal/protocol/pb/` 和 `web/src/protocol/proto.generated.ts`（禁止手改生成产物），同步更新 `internal/protocol/payloads.go`、`internal/protocol/convert/` 与 `web/src/protocol/types.ts`，并用 `make check-proto` 强制核对零漂移。
- 界面渲染与沙盒保留目录：前端样式服从 `web/src/styles/tokens.css` 既有 Riviera 海滨与绿绒牌桌视觉体系，新增或重构样式时把重复硬编码十六进制色值收敛回语义 Token，积分、倍数与倒计时开启 `tabular-nums`；UI 外观与交互改动优先用环境预置的 Playwright Chromium 按桌面端（`1440×900`）与移动端（`390×844`）或 `tests/e2e/smoke.spec.ts` 检查真实渲染与操作。临时验证脚本与截图用完清理，不提交；但必须完整保留 `.amp/` 目录（含 `.amp/box.yaml`、`.amp/box-deploy.json` 及 `.amp/in/orb-backup/` 沙盒缓存），清理工作区时严禁误删。
- 交付验证记录：每次提交或交付前基于 `git diff` 用 3–5 行说明 `make check-fast` 与定向单测/`-race` 实测证据、并发/状态机/重连风险和受环境限制未验证的部分（如未挂载 `.pt`/`.gguf` 权重时的真实模型推理）。
