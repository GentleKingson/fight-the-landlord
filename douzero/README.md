# Marvel 推理服务

使用 MARVEL v1.3 的 CPU 策略，通过现有 DouZero HTTP 协议为 Go 游戏服务提供出牌决策。通用 `policy.pt` 同时部署为 `landlord.pt` 和 `farmers.pt`，相同 SHA-256 的权重只加载一份 Agent。

## 本地运行

使用 Python 3.12 和 uv 0.13.5。在仓库根目录运行：

```bash
bash scripts/setup-marvel.sh
douzero/.venv/bin/python douzero/server.py
```

安装脚本从 `pyproject.toml` 和 `uv.lock` 安装 CPU 依赖，并编译固定提交的 nanopokerlib；需要 Git、C++ 编译器和 make。模型由部署者提供，放入 `douzero/models/landlord.pt` 与 `douzero/models/farmers.pt`。来源为 [GentleKingson/doudizhu](https://github.com/GentleKingson/doudizhu)，固定提交为 `81218773c12d5de4fd27d14309831c766429c6d4`。

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `DOUZERO_MODELS` | 权重目录 | 服务目录下的 `models` |
| `MARVEL_ROOT` | 固定上游源码目录 | `douzero/vendor/doudizhu` |
| `PORT` | HTTP 端口 | `2021` |
| `TORCH_NUM_THREADS` | CPU 推理线程数 | `2` |
| `AI_BACKEND` | 兼容旧部署配置，仅接受 `marvel` | `marvel` |

其他 `AI_BACKEND` 值会在启动时明确报错。

可选 `douzero/models/yomi.pt` 启用 Yomi 2.0 残局搜索；缺少该文件时保持纯网络推理。唯一合法动作直接返回。其余决策仅在公共历史计算的总剩牌不超过 24 张时搜索：8 个 Yomi 粒子、150000 节点预算、4 个线程，`critic_model=None`、`aggregation="kl_anchored"`、`search_beta=2.0`、`win_reward_weight=0.5`。两阶段动作复用同一次粒子采样；节点预算不足时由上游求解器回退到策略网络。

权重来源：[policy.pt](https://drive.google.com/file/d/1utpmeqJY93zwo10a6dsz95L38BO_X_JV/view) 与 [yomi.pt](https://drive.google.com/file/d/1AQ_OWHu0Z_u8_MEWWkqefCxojRNh5c5O/view)。权重保留在本地忽略目录，不提交到 Git。

## Docker

在仓库根目录构建，使用现有镜像名称及构建入口：

```bash
docker build -f douzero/Dockerfile.marvel -t palemoky/fight-the-landlord-douzero:latest .
docker compose build ai
```

权重挂载到 `/models`，完整部署说明见[网页部署指南](../docs/web-play.md)。Go 侧继续使用 `DOUZERO_ENABLED`、`DOUZERO_URL` 或配置文件中的 `bot.douzero_enabled`、`bot.douzero_url`。

## HTTP 协议

`POST /decide_play` 接收现有请求字段：`position`、`hand`、`bottom_cards`、`card_play_action_seq`、`num_cards_left`、`last_move`、`last_move_position`、`must_play` 和各席位的 `played_cards_*`。历史记录包含 PASS；手牌、底牌及历史必须相互一致。

席位为 `landlord`、`landlord_down`、`landlord_up`。牌值 3–14 对应 3–A，17 为 2，20 为小王，30 为大王。

成功响应为 `{"action":[3]}`，PASS 为 `{"action":[]}`。请求大小错误返回 HTTP 400 和 `error`；解析、模型或非法动作错误保持 HTTP 500、空 `action` 和 `error`。

`GET /health` 保留 `status`、`backend`、`agents`、`models`，以及模型已有的文件、摘要、架构和迭代元数据。`models.yomi` 提供文件名和 `loaded` 状态，加载后附带 SHA-256 与架构。

## 检查与回归

```bash
uv sync --project douzero --locked --inexact
uv run --project douzero --locked ruff check douzero
uv run --project douzero --locked python -m unittest discover -s douzero/tests -v
# 固定源码和两份真实权重就绪后运行：
MARVEL_INTEGRATION=1 douzero/.venv/bin/python -m unittest discover -s douzero/tests -v
```

规则与 HTTP 测试无需权重；真实完整牌局测试缺省跳过，保留为模型部署验收入口。

### 分级黄金基线验收（不切换生产策略）

统一发行包来自 [release_6tier_all_in_one](https://drive.google.com/drive/folders/1I0wrHljbX1U6HZDN955Hl19FgfDCd5Hc)。
将原始 `beginner.pt`、`casual.pt`、`intermediate.pt`、`policy.pt`、`yomi.pt` 放在
`douzero/models/`，或设置 `MARVEL_BUNDLE`。这些 `.pt` 本身是 PyTorch ZIP 文件，不要解压。
发行清单原件保存在 `tests/tiers_manifest.json`，SHA-256 为
`4c77f7894f03e0ea7adac6978af4c0dee4a1d7b0692c6467709a1df9d8a45ba0`。

```bash
bash scripts/setup-marvel.sh
uv sync --project douzero --locked --inexact --group build
MARVEL_INTEGRATION=1 douzero/.venv/bin/python -m unittest discover -s douzero/tests -p 'test_marvel_tiers.py' -v
PYTHONPATH=douzero/vendor/doudizhu OMP_NUM_THREADS=2 douzero/.venv/bin/pytest -q douzero/vendor/doudizhu/marvel/tests/test_difficulty_tiers_route_b_plus.py -k 'not distill_2iter'
```

回归复用上游模型、编码器、遮罩、局部因果注意力和 KVCache；不执行训练。
逐档校验 SHA-256、严格权重加载、清单配置及参数量、完整牌局合法动作、真实权重缓存等价性。
分级回归中的 Yomi 仅验收严格加载；现有生产 Yomi 残局搜索保持不变。上游旧 teacher 原件缺失时对应溯源测试会跳过，不能据此声称通过。
生产仍使用 `landlord.pt` / `farmers.pt` 和原角色路由、`action_temp=0.0`，无难度 UI 或搜索参数变更。
`/health.models` 增补 `model_config` 和 `parameters`，配置被忽略或 Agent 未采用配置时启动失败。
旧权重缺少新增控制字段时沿用上游默认值 `attention_window=0`、`discard_channel_mask_mode=none`。
