# 网页部署、真人数据采集与双权重推理

网页客户端基于 [PR #65](https://github.com/palemoky/fight-the-landlord/pull/65)
的 `ff667761eda2a0875024b5e3f8a950ebdda08e0a`（作者 anby-jp），沿用项目 GPL-3.0
许可。在此基础上使用服务端同一份 protobuf 定义，并补齐静态托管、重连和结算后再开局。

同一账号在其他页面在线时，新页面需确认接管。确认后旧页面收到 WebSocket
关闭码 `4001` 后停止自动重连并显示提示。普通网络断线仍自动重连。
人机/真人模式保存在当前标签页的 `sessionStorage`，刷新恢复后“再来一局”沿用该模式。
服务端在准备完成后锁定三个座位，牌局中拒绝退出、切换房间和重复匹配；断线仍可重连。
结算快照保留 2 分钟，随后由每分钟清理任务回收房间、会话及计时器（最迟约 3 分钟）。
清理旧牌局不会影响已经加入的新房间，也不会删除训练记录。没有机器人且全员断线的房间立即
终止并记录 `aborted`；人机房间中的机器人仍在线时，按原有离线托管规则继续。
网页允许手动提交所选牌，由服务端判定合法性；“提示”目前仅生成基础牌型，缺少提示时仍可手动选牌。

七档推理性能、默认 SQLite 两容器部署及数据回退边界见[上线验收记录](ggml-sqlite-acceptance.md)。

## Docker 一键部署

需要 Docker Compose v2。首次构建需要访问 npm、Go、PyTorch 和 GitHub。
MARVEL 首次源码构建会下载并编译上游 C++ 依赖；Docker Desktop 至少分配 4 GB 内存。
镜像默认使用单任务编译，可通过构建参数 `NANOPOKERLIB_BUILD_JOBS` 调整。

1. 克隆本仓库并进入根目录。
2. 将两个权重放到以下位置（自行提供，Git 不追踪权重）：

   ```text
   douzero/models/landlord.pt
   douzero/models/farmers.pt
   ```

3. 确保容器内用户能够只读访问模型，再启动：

   ```bash
   chmod 755 douzero/models
   chmod 644 douzero/models/landlord.pt douzero/models/farmers.pt
   docker compose up -d --build
   ```

4. 浏览器打开 `http://localhost:1780`，或 `http://服务器IP:1780`。
   可以创建房间邀请好友、快速匹配，或立即开始人机练习。

上述命令从源码构建包含网页的 Go 游戏服务和 AI 服务。使用已发布镜像时，将 `SERVER_IMAGE` 设为支持 SQLite 的游戏版本，另用 `AI_IMAGE` 指定 AI 版本。
网页和 `/ws` 共用 Go 服务的端口。AI 只在内部网络提供服务，模型目录以只读方式挂载。
普通 `docker compose down` 保留数据，`down -v` 会删除持久卷。

自定义端口、来源和采集开关示例：

```bash
SERVER_PORT=8080 SECURITY_ALLOWED_ORIGINS=https://ddz.example.com \
COLLECT_TRAINING_DATA=true docker compose up -d
```

域名部署时，将 HTTPS 反向代理指向容器的 1780 端口，并支持 `/ws` 的 WebSocket Upgrade。
网页自动选择 `ws://` 或 `wss://`。`SECURITY_ALLOWED_ORIGINS` 支持逗号分隔的完整 Origin。

## 跨设备登录

点击大厅左上角头像，选择「账号恢复码」并保存。再选择「连接新设备」，生成六位码。新设备选择「登录已有账号」，确认保留原账号的找回方式后输入配对码。两端核对请求标识，在旧端允许，新端确认登录。配对码 3 分钟有效。也可以在新设备显示二维码，用已登录手机的系统相机或游戏内「扫一扫」授权。游戏内摄像头需要 HTTPS 或本机安全环境。若系统相机打开的是未登录浏览器，请改用游戏内扫码或数字码。

每账号最多 5 个有效浏览器会话。切换不会合并积分。点牌桌自己的头像可以添加设备，授权不会暂停计时。接管会取消原匹配，已有牌局按服务器实际进度恢复。找回账号会退出所有旧设备并更换恢复码。没有有效设备也没有恢复码时，无法凭昵称或 UID 自助找回。

## 默认存储与备份

**升级前先备份。** 新版首次启动会在事务内升级 SQLite 表结构，原游客 UUID、战绩和仍有效的登录凭证保留。前后端请一起更新，旧程序不能直接使用升级后的设备表。回退到备份会丢失备份之后的记录，请先停服保存现场。

直接运行游戏服务会在工作目录创建 `data/game.sqlite`。可用 `SQLITE_PATH` 或 `config.yaml` 的 `sqlite_path` 指定其他私有路径。Docker 默认使用 `sqlite-data` 卷内的 `/app/data/game.sqlite`，训练记录仍使用独立的 `training-data` 卷。单个数据库只运行一个游戏实例，使用本地可写磁盘。停服后备份整个 SQLite 目录，或使用 SQLite 在线备份接口。运行时单独复制主文件可能漏掉 WAL 中的提交。

**旧 Redis 数据不会自动导入。** 首次使用空库会生成新身份和训练匿名密钥，积分从零开始，旧对局不再续接。旧卷仅供旧版本使用。切换前应结束现有对局并停止原服务。同一域名下的新身份 Cookie 可能覆盖旧凭据。

在线备份和恢复步骤见[重启恢复](restart-recovery.md)。存储打开失败时服务停止启动，不会自动切换数据库。

## 本地运行

Go 版本见 `go.mod`；Node 22+；MARVEL 推理使用 Python 3.12，依赖由 uv.lock 锁定。

```bash
# 网页构建
cd web
npm ci
npm run build
cd ..

# Python 环境和 CPU 推理依赖
bash scripts/setup-marvel.sh

# 单独终端启动 AI，两个 .pt 文件须已放在 douzero/models
douzero/.venv/bin/python douzero/server.py

# 单独终端启动游戏与网页
WEB_DIR=web/dist COLLECT_TRAINING_DATA=true go run ./cmd/server
```

开发网页可在 `web/` 下执行 `npm run dev`，打开 `http://localhost:5174`。
`web/.env.example` 中的 `VITE_WS_TARGET` 同时控制 `/ws` 和 `/api` 的开发代理。
由 Vite 或外部静态服务器托管网页时，可以不设置 `WEB_DIR`；WebSocket 握手仍须携带有效 Origin。

网页大厅、牌桌和结算按当前可视窗口分配高度；手机竖屏使用两行手牌，横屏使用全宽手牌。
中央显示当前需要跟的牌，左右保留玩家身份、余牌和叫抢／不出标记；完整动作可从“历史”查看。
记牌器和历史按需展开，长列表与结算的“剩余手牌”在面板内滚动，主要操作保持可见。
仅预览界面时，可在开发地址后加 `?demo=lobby`、`?demo=bidding`、`?demo=table` 或 `?demo=result`；
演示状态不连接游戏服务，不能用来验证真实对局。`?demo=practice` 可预览人机头像。

启用 V3 七档配置后，大厅的「人机难度」可选 L0 新手至 L6 宗师。同桌两名机器人使用同一档，刷新、重连、重启恢复及「再练一局」均保留难度。快速匹配和好友房补位使用服务默认档。难度控制机器人出牌，叫分沿用原有规则。

人机练习使用六款统一风格头像，每桌两个机器人由随机 ID 稳定分配不同头像。
刷新、重连、叫抢身份变化和流局重发不换头像；新练习桌重新分配。桌面和手机横竖屏
均显示头像，加载失败回退昵称首字，真人对手保留首字头像。头像共约 59 KB，每桌只加载
所选的两张。服务端和网页需同步更新以传递 `is_bot` 字段；旧服务端仍显示首字。

![网页牌桌（1366×768，演示数据）](web-table.png)

### 对局音效

桌面和手机牌桌工具栏提供音效开关，首次访问默认开启，偏好保存到 `localStorage`。
关闭后刷新页面或重新打开同一网站仍保持关闭，再次开启则保存为开启；
清除网站数据后恢复默认开启。浏览器禁用存储时，选择仅在当前页面生效。
开启后播报自己和对手经服务器确认的出牌；单张（含大小王）、对子和三张报点数，
组合牌报牌型，飞机、炸弹和王炸各自追加专属特效，未知牌型使用普通出牌声。
叫地主／不叫／抢地主／不抢和过牌也只在服务器确认后播报。出牌后剩一张／两张时，
按服务端余牌数接在本次报牌及特效后播报，避免人声重叠。
自己的叫／抢／反抢及出牌回合开始时均不播放提示音（不调用 `turn.mp3`，保留音频资源）；
两种回合都在剩 5 秒时提醒一次（`warning.mp3`），报牌和服务器确认后的叫抢语音照常播放。
回合结束或超时立即取消待播及正在播放的回合提示，视觉倒计时不受静音影响。
回合提示使用 30% 增益，发牌 45%，结算 60%。
每局初始 17 张手牌发牌时播放一次，地主补到 20 张不重复播放；胜负按服务端阵营判断，
农民队友出完牌也播放胜利音效。结算前保留最后一手报牌及特效，丢弃更早的待播动作。
大厅、匹配和等候房间共用大厅背景音乐，进入对局时停止播放。

网页的 67 个对局音效文件和 1 首大厅背景音乐位于 `web/src/assets/audio/`。
Vite 将它们输出为 `dist/assets/` 下带内容哈希的 MP3 文件，由 Go 静态服务提供。
音频开启后按需加载并缓存，加载或播放失败不会阻塞对局。

仅实时服务器事件触发音效，刷新、重连快照和组件重挂载不会补播历史。
重连后补发的当前回合通知（含倒计时）和已结束牌局的结算也不补播。
事件串行播放，最多保留 3 组待播，超过 3 秒尚未开始的普通事件丢弃；已开始的报牌、
特效和余牌语音按顺序完成。回合提示以服务器回合截止时间为限，不会因等待发牌音而
在 3 秒后提前过期；回合提前结束仍立即取消。结算最多等待 10 秒，以便最后一手牌在进入结算页后播完。
加载超时与播放时长分别限制，正常的发牌／胜负长音效不会被 3 秒队列时限截断。
静音、离桌、断线、切后台会停止当前音效、清空队列并取消回合提醒；恢复后不补播。
刷新后已开启的偏好需要再次点击或按键才能解锁声音；iOS Safari 切后台或锁屏后，
若浏览器挂起音频，需要回到页面再交互一次。解锁期间收到的旧出牌不会补播。

验收时除自动测试外，需在 iOS Safari、Android 和桌面浏览器实际听测：各点数与牌型、
自己和对手出牌、非法出牌被拒绝、快速连续出牌、开关与偏好恢复、刷新和重连不补播，
以及锁屏／切后台后停止与恢复。新增事件还应听测四种叫抢、过牌、余牌串接、
叫／抢／反抢及出牌回合开始时无提示音、
5 秒单次提醒、回合结束停止、初始发牌与补底牌、农民队友获胜和最后一手后的结算。
尤其需要根据真机音量和听感复核提示音的增益与频率。开发环境和生产 Go 服务均应确认 MP3 返回 200。
浏览器模拟和自动测试不能替代手机真机听测。

## MARVEL v1.3 权重与角色适配

模型使用 [GentleKingson/doudizhu](https://github.com/GentleKingson/doudizhu)
的 MARVEL `v1.3` checkpoint，架构参数由 checkpoint 配置读取并校验。
适配器固定使用训练仓库版本 `81218773c12d5de4fd27d14309831c766429c6d4`，
调用原始 `Agent`、nanopokerlib 观测编码和 Kagami direct-policy 解码。
两个角色权重直接使用原训练仓库的编码与模型加载。

- 地主加载 `landlord.pt`；下家农民与上家农民共用 `farmers.pt`，角色路由保持不变。
- 统一发行包的 `policy.pt`（L4）可同时放到两个角色路径；相同 SHA-256 只加载一份 Agent。
  该发行策略为 history_dim=256、feature_dim=384、6 层 decoder、8 头，iteration=1312。
  原生产角色权重的实际架构与迭代以 `/health.models` 为准，不用 L4 元数据替代。
- 使用 `torch.load(weights_only=True, map_location="cpu")`，严格校验全部参数。
- 构造输入时只使用自己的手牌、公开底牌和完整出牌历史，保留 PASS。
- 地主初始私有 17 张牌通过“当前手牌 + 已出牌 − 三张底牌”恢复。
- 直接策略使用 `action_temp=0`。可选 `yomi.pt` 启用现有 Yomi 残局搜索：总剩牌不超过 24，
  8 粒子、150000 节点、4 线程、无 critic、KL anchored（beta=2.0、win_reward_weight=0.5）；
  多步动作共享粒子。缺少 belief 权重时走纯策略，唯一合法动作直接返回。
- 启动时缺少权重、架构不符或参数不匹配会明确失败。
- 运行时模型返回值经过合法动作校验；服务异常时 Go 保留原有规则机器人回退并记录日志。

L1–L4 的发行文件、SHA-256 与有效配置固定于 `douzero/tests/tiers_manifest.json`；
分级验收和离线黄金参考导出见 [推理服务说明](../douzero/README.md#离线黄金参考导出)。
导出工具不切换生产权重，不提供难度 UI，不调用 Yomi 搜索。

`GET /health` 返回 backend、三个座位、角色模型的 SHA-256、训练迭代、有效配置与参数量，
以及 `models.yomi.loaded`（加载时包含摘要与架构）。
Compose 中可在 AI 容器里读取：

```bash
docker compose exec ai python -c \
  "import urllib.request; print(urllib.request.urlopen('http://localhost:2021/health').read().decode())"
```

默认推理后端为 MARVEL。V3 七档使用[可选 GGML 镜像与独立验收配置](../douzero/README.md#可选-v3-ggml-验收)。
`DOUZERO_URL` 是 Go 到 AI 的兼容 HTTP 地址，也可指向 MARVEL 后端。
叫/抢地主仍使用原有规则策略，这两个权重用于出牌决策。

## 真人牌局采集

配置文件默认关闭采集；`docker-compose.yml` 默认开启。启用时网页顶部显示采集说明。
网页通过 `/api/config` 获取采集开关，并按实际配置显示提示。

| 配置 | 用途 |
| --- | --- |
| `COLLECT_TRAINING_DATA` | `true` 开启，`false` 关闭 |
| `TRAINING_DATA_DIR` | 本地默认 `data/games`，容器为 `/app/data/games` |
| `WEB_DIR` | 网页构建目录，容器为 `/app/web` |

每次发牌生成独立随机 `game_id` 和文件：`日期/game_id.jsonl`。
写入期间后缀为 `.jsonl.partial`；结束记录成功写入、同步后才重命名。
异常退出或磁盘写入失败留下 partial，不进入正常导出。
写入失败有服务端日志，不中断玩家对局；目录不可写则在服务器启动时明确报错。

记录结构（`schema_version=1`）：

- `deal`：三个座位的初始手牌、机器人标记、底牌、流局次数；真人座位附 `anonymous_player_id`（64 位小写十六进制）。
- `bid`：动作前手牌、是否叫/抢、决策来源、用时。
- `landlord`：最终地主座位与叫抢倍数。
- `play` / `pass`：动作前手牌、上手牌、剩余数量、地主座位、必须出牌标记、倍数、动作与用时。
- `end`：`completed`、`redeal` 或 `aborted`；正常结束附获胜座位、三个座位的团队胜负标签（±1）、得分、最终倍数。

所有事件均包含时间、game_id、连续递增 seq。`source` 分为 `human`、`bot`、`timeout`、`offline`。
仅在服务端校验通过后记录动作。纯机器人对局不采集。
牌采用 DouZero 点数：3–14 表示 3–A，17 表示 2，20/30 为小王/大王，空数组为 PASS。

记录不含原始玩家 ID、昵称、IP、聊天或重连令牌。匿名 ID 只用于训练数据，不发给客户端；同一游客身份换房、换座或重连后仍用同一个 ID。
清除 Cookie 后可通过配对或恢复码找回原账号，另建游客时新身份与旧记录分开。匿名 ID 依赖同一存储中的持久化密钥。迁移时须保留该密钥，勿把密钥随训练文件导出。
密钥暂不可用时，本局仍采集但不附匿名 ID。
完整初始发牌属于训练用私有信息，只保存在服务端目录；网页没有数据下载接口。
文件权限为 0600，目录 0700。管理员负责备份、保留期限和清理。

## 导出可用于训练的真人动作样本

从 Compose 取出数据（容器需要运行）：

```bash
mkdir -p data
docker compose cp server:/app/data/games ./data/games
python3 scripts/export-training.py data/games --output data/human-decisions.jsonl
```

导出器只接受带正常结束记录的完整牌局，验证初始 54 张牌、事件顺序、回合、手牌变化及终局，
只输出 `source=human` 的出牌/过牌。流局、中断、partial、机器人、超时及离线代打不作为真人标签。
历史中仍保留所有人的合法动作，确保上下文可重建。叫地主决策保留在原始日志，当前导出专用于出牌训练。

每行包含 `game_id`、`seq`、`observation`、`action`、`reward`、`score`、`elapsed_ms`。
若发牌记录有匿名 ID，导出行会在顶层附对应动作玩家的 `anonymous_player_id`，可据此跨局汇总；旧记录仍能导出，缺字段的样本视为身份未知，不归到同一玩家。
`observation` 与 AI `/decide_play` 请求格式一致，包含自己的牌和公开信息，不含对手私有手牌。
可以用 `douzero/src/marvel_backend.py` 的 `build_infoset_string` 转为训练仓库的语义 infoset。
训练/验证集应按 `game_id` 分组切分，防止同一局的相邻决策进入不同集合。
这是一套采集与导出流程，不会自动修改或重新训练上传权重。

## 汇总玩家完局数和胜率

输入原始牌局目录，不是动作导出文件。输出每个匿名玩家一行 JSONL：`anonymous_player_id`、`completed_games`、`wins`、`win_rate`（0–1）。

```bash
python3 scripts/summarize-players.py data/games > data/player-stats.jsonl
```

只统计正常完局，同一 `game_id` 只计一次。胜负按终局团队结果，农民方获胜时两位农民都记胜。
有匿名 ID 的真人座位即使全程代打也计入；机器人和没有匿名 ID 的座位不计。可用匿名 ID 将汇总结果与动作样本关联。

## 检查

```bash
go test -race ./...
cd web && npm test && npm run build
npx playwright install chromium
npm run test:e2e
# 已启动真实服务时，覆盖人机关页续局及三位独立游客联机/刷新
DDZ_LIVE_URL=http://localhost:1780 npm run test:e2e
cd ../douzero
.venv/bin/python -m unittest discover -s tests -v
MARVEL_INTEGRATION=1 .venv/bin/python -m unittest discover -s tests -v
```

MARVEL 训练仓库使用 MIT 许可；镜像保留其源码及 LICENSE，安装脚本固定版本。

### 发牌与叫地主时序

首次开局和每次无人叫地主重发，均先进入服务端 `dealing` 阶段，固定等待
`session.DealDuration`（初值 3870 毫秒）后才发送 `bid_turn`，启动完整叫牌倒计时。
不等待客户端回执，掉线、静音、音频加载失败不会暂停这一阶段。调整试听时长时修改该常量；
Web 的动画时长直接取协议字段，无需另改前端常量。

`deal_cards` 与重连 `GameStateDTO` 增加 `deal_id`、`deal_start_at`、`deal_end_at`、
`server_time`（后三者为 Unix 毫秒）。客户端以消息中的服务端时间换算剩余进度；
网络延迟可能使展示略晚，正式 `bid_turn` 到达时立即停止发牌动画和音效。
本地播放结束仍等待正式通知，不能自行开放操作。发牌期间重连不重置服务端时间，底牌保持隐藏。
地主取得底牌时的手牌更新不带发牌时间字段，不重复播放。

`bid_turn` 新增 `bid_token`，Web 必须在 `bid` 请求中原样带回；服务端在会话锁内严格校验，
拒绝缺失或过期令牌。令牌每次叫/抢通知更新，重连补发保留原令牌。
**服务端与 Web 应同步升级**：旧客户端不携带令牌，其叫牌请求会被拒绝。

Web 将完整手牌一次存入游戏状态，但画面从 0 张开始：牌背从中央牌堆飞向实际手牌槽位，
每张落地后显示牌面并递增底部数量，最后一张在协议的结束时间落地。布局始终按完整手牌预留，
手机横竖屏切换时重新测量落点；发牌期间不允许选牌。无人叫地主重发从 0 张开始，
发牌中重连按剩余进度恢复，普通重连与地主补牌直接显示完整手牌。正式回合通知提前到达时，
立即显示全部手牌并移除飞牌，不等待本地动画。

Web 在减少动态效果模式下直接显示全部手牌，保留静态牌堆和等待提示；静音、浏览器尚未解锁音频、加载失败时仍正常发牌。
音频加载较慢或发牌中途重连时，跳到剩余片段，不从头重播。

## 持久身份与断线续局

配置、托管/保留策略、SQLite 故障行为和验收方法见 [持久身份与断线续局](persistent-reconnect.md)。HTTPS 反向代理部署需设置 `COOKIE_SECURE=true` 和精确的 `SECURITY_ALLOWED_ORIGINS`。
