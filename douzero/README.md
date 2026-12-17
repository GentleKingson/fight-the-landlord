# Marvel 推理服务

使用 MARVEL v1.3 的 CPU 策略，通过现有 DouZero HTTP 协议为 Go 游戏服务提供出牌决策。生产按角色加载 `landlord.pt` 和 `farmers.pt`；统一发行包的通用 `policy.pt` 可用于两个路径，相同 SHA-256 的权重只加载一份 Agent。分级参考导出不替换已部署的角色权重。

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
| `AI_BACKEND` | 默认镜像用 `marvel`，可选 V3 镜像用 `ggml` | `marvel` |
| `AI_TIER` | GGML 默认出牌档位 L0–L6 | `L5` |
| `AI_MULTI_TIER` | 设为 `1` 时加载全部七档，GGML Compose 覆盖配置已开启 | 单档 |

其他 `AI_BACKEND` 值会在启动时明确报错。

可选 `douzero/models/yomi.pt` 启用现有 Yomi 残局搜索；缺少该文件时保持纯网络推理。唯一合法动作直接返回。其余决策仅在公共历史计算的总剩牌不超过 24 张时搜索：8 个 Yomi 粒子、150000 节点预算、4 个线程，`critic_model=None`、`aggregation="kl_anchored"`、`search_beta=2.0`、`win_reward_weight=0.5`。多步动作复用同一次粒子采样；节点预算不足时由上游求解器回退到策略网络。

黄金基线权重来源为下述统一发行包，文件与摘要以固定清单为准，不混用旧链接中的同名文件。权重保留在本地忽略目录，不提交到 Git。

## Docker

在仓库根目录构建，使用现有镜像名称及构建入口：

```bash
docker build -f douzero/Dockerfile.marvel -t palemoky/fight-the-landlord-douzero:latest .
docker compose build ai
```

权重挂载到 `/models`，完整部署说明见[网页部署指南](../docs/web-play.md)。Go 侧继续使用 `DOUZERO_ENABLED`、`DOUZERO_URL` 或配置文件中的 `bot.douzero_enabled`、`bot.douzero_url`。

## 可选 V3 GGML 验收

默认 Compose 继续使用上面的 MARVEL 镜像。两个镜像都会从各自固定提交的临时副本编译 nanopokerlib，应用 `scripts/classic-wings.patch`，让出牌枚举和残局搜索都遵守同点单翅最多两张的规则。更新上游时须重新检查这两处。已有镜像需要重新构建。

在目标 CPU 上构建。上游 [301c768](https://github.com/GentleKingson/doudizhu/tree/301c768/cpp_inference) 开启了本机指令集优化。将同一批 `tiers_manifest_gguf.json` 和 GGUF 文件放进 `douzero/models/`，确保容器用户 65532 对挂载目录有读取和遍历权限、对权重有读取权限，保留旧版 .pt 文件以便切回。单档启动校验所选档位的 SHA-256，多档启动需要九份 GGUF 全部通过校验。L0–L4 各用单策略，L5 加载地主和农民双策略，L6 再加载 yomi 和 critic，通过 Python 编排混合搜索。镜像不安装 PyTorch。

先在独立验收环境验证镜像及每个档位，以下命令不切换现有服务。验收容器还需要读取挂载的 `douzero/tests`。使用 rootless Docker 时按宿主机 UID 映射确认可读权限。

```bash
docker compose -f docker-compose.yml -f docker-compose.ggml.yml build ai
for tier in L0 L1 L2 L3 L4 L5 L6; do
  AI_TIER="$tier" docker compose -f docker-compose.yml -f docker-compose.ggml.yml run --rm --no-deps \
    -v "$PWD/douzero/tests:/checks:ro" ai python -c 'import os, sys
sys.path.append("/checks")
from test_inference import RealCheckpointTests
from src.ggml_backend import GgmlBackend
ai = GgmlBackend("/models", os.environ["AI_TIER"])
RealCheckpointTests().check_complete_game(ai)
if ai.hybrid:
    assert ai.metadata["searches"] > 0, ai.metadata
print(ai.metadata)' || exit 1
done
```

在验收环境用 `docker compose -f docker-compose.yml -f docker-compose.ggml.yml up -d --build` 同时启用游戏和推理服务。覆盖配置用同一个 `AI_TIER` 设置 Go 的 `GGML_DEFAULT_TIER` 和 AI 默认档。手工部署时仅在 AI 已加载七档时设置 Go 的该变量，并保持两个默认档一致。练习请求可带 `tier`，未指定时使用默认档。非法档位或未加载的档位返回 HTTP 400。

切回旧版前先结束进行中的练习局，再用 `docker compose up -d --build ai server` 同时切回两个服务，确保原 MARVEL 权重仍可用。切回后隐藏难度选择，旧后端按原有策略出牌。

`GET /health` 的 `models.tiers` 列出各已加载档位的信息，`models` 顶层返回默认档位、模式、量化格式及文件摘要。L6 另有累计决策子步骤、实际搜索和超时次数（`steps`、`searches`、`timeouts`）。整局验收需覆盖三个座位、过牌、带牌、中局和残局，确认搜索次数实际增长，比较固定牌局与上游的出牌表现。上面的命令复用固定发牌整局检查，直接调用后端。GGML HTTP 服务遇到唯一合法动作或可整手合法出完时会提前返回，实际决策子步骤数可能更少。

GGML 镜像只编译标准 54 张牌的原生接口，复用上游的动作编码、模拟和残局求解。同档各桌串行复用推理会话，每次请求先重置缓存，再重放本座位可见历史。服务最多同时处理 8 个连接，超额连接直接关闭。推理排队超过 3 秒返回 HTTP 503，Go 对仍有效的回合使用规则出牌。L6 推理和残局各配置一个线程，每手约 4 秒搜索预算包含排队时间。镜像应用 `scripts/ggml-deadline.patch`，在每批残局样本前检查截止时间。单次原生调用可能跨过截止时间，Go 端保留 5 秒超时。L0–L5 共用一条队列，L6 单独排队。

## HTTP 协议

`POST /decide_play` 接收现有请求字段：`position`、`hand`、`bottom_cards`、`card_play_action_seq`、`num_cards_left`、`last_move`、`last_move_position`、`must_play` 和各席位的 `played_cards_*`。历史记录包含 PASS；手牌、底牌及历史必须相互一致。

席位为 `landlord`、`landlord_down`、`landlord_up`。牌值 3–14 对应 3–A，17 为 2，20 为小王，30 为大王。

成功响应为 `{"action":[3]}`，PASS 为 `{"action":[]}`。请求大小错误返回 HTTP 400 和 `error`；解析、模型或非法动作错误保持 HTTP 500、空 `action` 和 `error`。

`GET /health` 保留 `status`、`backend`、`agents`、`models`，以及MARVEL 模型已有的文件、摘要、架构和迭代元数据。`models.yomi` 提供文件名和 `loaded` 状态，加载后附带 SHA-256 与架构。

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

| 档位 | 文件 | history / feature | decoder 层 / 头 | attention_window | discard_channel_mask_mode | iteration |
| --- | --- | --- | --- | --- | --- | --- |
| L1 | beginner.pt | 64 / 96 | 2 / 4 | 8 | below_2 | 50 |
| L2 | casual.pt | 96 / 160 | 3 / 4 | 20 | below_j | 70 |
| L3 | intermediate.pt | 128 / 256 | 4 / 4 | 0 | none | 120 |
| L4 | policy.pt | 256 / 384 | 6 / 8 | 0 | none | 1312 |

### 离线黄金参考导出

此工具为 C++ / GGML 移植准备参考数据，仅使用现有 NumPy、PyTorch、nanopokerlib 和标准库，
不依赖 pytest，不实现 C++ 引擎或量化。
在仓库根目录、固定上游与发行权重已安装后执行（输出目录必须不存在）：

```bash
douzero/.venv/bin/python douzero/tools/export_marvel_reference.py \
  /tmp/marvel-reference --models douzero/models --tiers L1 L2 L3 L4 --seed 20269999
# 只校验已生成的一档 JSON/NPZ，不加载权重或上游：
douzero/.venv/bin/python douzero/tools/export_marvel_reference.py \
  /tmp/marvel-reference/L1 --verify
```

`--models` 默认取 `MARVEL_BUNDLE`，未设置时取 `douzero/models`；源码取 `MARVEL_ROOT`，
默认 `douzero/vendor/doudizhu`，要求固定提交且无受追踪文件改动，nanopokerlib 构建版本也须匹配。
发行清单与 `test_marvel_tiers.py` 共用摘要、`weights_only=True`、严格加载、有效配置、参数量和迭代校验；
权重缺失、SHA-256 不符、配置不兼容、权重或参考张量出现 NaN/Inf 均失败退出。
不覆盖旧基线；多档导出中途失败时，前面已经成功生成的档位目录保留，剩余档位另选新输出目录重跑。

每档生成 `metadata.json` 和 `tensors.npz`，样本格式版本为 `marvel-reference-v1`：

- JSON 记录上游提交、清单及模型 SHA-256、完整有效模型配置、运行库版本、CPU FP32 / 两线程 /
  `matmul_precision=highest` / 无 AMP、编码模式、PAD token、缓存容量、种子、覆盖项、
  每个样本的 infoset 和初始 pending action。
  轨迹沿用上游 `_collect_real_rollout` 的 EnvBatch / 随机合法动作 / seed+17 方案，
  通过 nanopokerlib live history 生成语义 infoset；不导入或重写上游测试。
- 最多尝试连续 8 个发牌种子，每条最多 160 步，仅保留首次满足覆盖项的状态。
  必须包含三个座位、PASS 候选、主牌非提交候选、带牌 pending 状态，以及支持缓存前缀
  16/17/32 的合法 infoset；局部注意力另含 W−1/W/W+1（L1 为 7/8/9，L2 为 19/20/21）。
  长度指从 INIT 开始计数的模型时间步，包括发牌及非提交阶段；正常决策 infoset 最短为 22 步，
  短边界在其观测前缀内截取，不要求存在同长度的出牌决策。`coverage` 使用 `prefix_N` 标记，
  要求样本长度严格大于 N，以便继续计算。忽略 reset 初始边界的 terminal 标志，后续终局仍停止采样。
  覆盖不足明确报错。
- `samples[].stages[]` 按实际决策先后保存 `actions`（上游有效候选原始顺序）、`chosen_index`、
  `chosen_action`、`chosen_is_commit`、`player_id`、`num_steps`、`cache_prefix_lengths` 和 `tensor_prefix`。
  主牌/带牌可包含多次 token 决策（三带一为三次，四带二/飞机可更多），沿用上游
  `MAX_GAME_HORIZON` 深度上限，直到 `is_commit=True`；每样本保存最终 `committed_action`，
  并与上游 direct-policy decoder 核对。
  带牌样本从真实轨迹已选的主牌 pending 开始，不要求主牌也是当前模型的贪心选择。
- NPZ 键为 `sample_i.stage_j.*`。`input.*` 是上游 `history_batch_to_rollout(prefix_mode="ignore")`
  生成的完整输入：`num_steps [1]`、`player_ids [1,T]`、`obs_tokens [1,T,3,O]`、
  `obs_channels [1,T,3,C]`、`avail_tokens [1,T,A,K]`、`avail_weights [1,T,A]`。
  只在最后时间步填候选，前缀用于重建注意力；保留 PAD 和零权重槽，禁止排序候选。
- `valid_indices [V]` 取最后步 `avail_weights > 0` 的原始索引；以下输出均按这个顺序排列：
  `is_commit [V]`、`pre_softmax_logits [V]`（Agent 加入 log prior 后、softmax 前的 FP32 值）、
  `probabilities [V]`（Agent 概率）、`policy_logits [V]`（Kagami 的 `log(clamp(prob, min=1e-9))`）、
  `decision_probabilities [V]`（上游 temperature=0 的 FP64 one-hot，平局选首项）。
  原始 logits 由离线调用期间观察 Agent 的三维 `torch.softmax` 输入获得，不重实现策略头。
- `step_probabilities [V]` 记录逐步 KVCache 的末步概率，`step_cache` 保存逐步末态。
  每个 N ∈ `cache_prefix_lengths` 导出 `checkpoint_N.step_cache`（逐步计算 N 步的状态）、
  `checkpoint_N.prefill_cache`（`cache_only=True` 计算前缀 `[0,N)` 的状态），以及从时间索引 N
  开始续算的 `checkpoint_N.probabilities [V]` 和 `checkpoint_N.continued_cache`。
  逐步与各前缀续算的末步概率相对完整前向差值必须 `<1e-5`。
  KVCache 固定容量为 `max_game_horizon`、`sliding_window=False`，局部注意力由 Agent 的 W 控制。
  各缓存的 `.keys/.values` 为 `[layers,3,heads,S,head_dim]`，
  `.seq_lens [3]` 指定每位玩家的有效长度；S 只保留已用部分，恢复缓存时其余容量补零。
- 全局 `channel_keep_mask [288]` 保存实际弃牌通道保留遮罩（none 时全 1）；观测为未位打包格式。
  所有张量在 JSON `tensors` 中列出 NumPy `dtype.str`（含字节序）和 shape。
  `npz_sha256` 绑定张量文件；读取使用 `allow_pickle=False` 并核对键、dtype、shape、有限数值。

本轮只做修改文件的 Ruff、语法、微型人工张量读写及无发行权重的定向轻量探针。
真实权重导出、完整牌局回归和双架构容器
由人工或 CI 执行；移植准入及历史验收结果见 [黄金基线验收记录](../docs/marvel-v1.3-acceptance.md)。
