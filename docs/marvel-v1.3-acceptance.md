# MARVEL v1.3 黄金基线验收（2026-12-07）

上游固定提交：`81218773c12d5de4fd27d14309831c766429c6d4`。
发行清单：`douzero/tests/tiers_manifest.json`，SHA-256：
`4c77f7894f03e0ea7adac6978af4c0dee4a1d7b0692c6467709a1df9d8a45ba0`，本轮保持原件不变。
此前验收环境：Python 3.12.14，PyTorch 2.15.0+cpu，nanopokerlib `0b20261207+g8121877`，CPU 两线程。

## 此前已完成（本轮未重跑）

- `make check-fast`：通过（Go build/vet/lint、Web 严格类型检查、Ruff、协议未漂移）。
- `go test -race ./...`：通过。首次沙盒运行因禁止 HTTP 测试监听端口失败；允许本地网络后重跑通过。
- Python 常规回归：16 项，13 通过、3 项真实权重测试默认跳过；另行显式执行以下真实权重验收。
- 上游 `test_difficulty_tiers_route_b_plus.py -k 'not distill_2iter'`：12 通过、1 跳过、1 排除。覆盖六种遮罩/打包组合、窗口 8/20/0 的逐步及预填充缓存等价性、单层局部注意力精确边界；排除项会训练，按任务要求未执行。
- 下游 `MARVEL_INTEGRATION=1 ... test_marvel_tiers.py`：2 项通过（内部覆盖 L1–L4 四份真实策略及 Yomi）。
- 清单原件与五份发行权重 SHA-256 均匹配；四策略配置、参数量、迭代数与清单逐项一致；五权重均 CPU `weights_only=True`、严格加载。
- 四策略分别经生产 MarvelBackend 完成整局，逐步核对现有 Python 合法动作生成器；所有座位均使用、180 步内结束。
- 四策略复用上游真实轨迹及缓存验收函数，通过全序列 / 逐步 KVCache / 16 步 cache_only 预填充等价性（误差阈值 `<1e-5`）。
- beginner/casual 真实权重在未打包及位打包输入下均通过弃牌遮罩不变性（概率差严格为 0），保留通道扰动仍影响输出。
- 原 policy.pt 缺省新增控制字段，与显式 `0/none` 配置在相同真实轨迹上概率逐位相等。
- 模拟上游未采用控制字段时明确报错；health 的有效配置、SHA、推理温度与实际加载一致。

## 边界与未验收项

上游旧 teacher 原始训练 checkpoint 不在发行包中，其“teacher 对精简 policy”逐位溯源测试跳过；本次仅验证发行 policy 的旧配置兼容性，不能替代该原件对照。
Yomi 仅完成校验与严格加载，未声称验证其搜索强度或预测数值；本次没有改变生产搜索。
Go、Web、HTTP 请求响应协议及角色路由未修改；health 只增补模型元数据。
没有重新训练，也没有实现难度选择、C++、GGUF 或量化。

容器构建状态见下方最终记录。在双架构容器验收通过前，不将整体黄金基线判定为可进入 C++ 移植。

## 此前容器最终记录：未通过（环境资源阻塞）

执行了 `docker buildx build --platform linux/amd64,linux/arm64 -f douzero/Dockerfile.marvel --secret id=proxy_ca,src=/etc/ssl/certs/ca-certificates.crt --output type=oci,dest=/tmp/marvel-images.tar .`。
默认 docker driver 不支持多架构，因此建立独立 docker-container 构建器；为 Docker Hub / GHCR 配置环境代理及 CA 后，镜像拉取和 AMD64 apt 安装完成，ARM64 通过 BuildKit 自带 QEMU 执行 apt。
最终 AMD64 在 `COPY scripts/setup-marvel.sh /app/scripts/` 准备 native snapshot 时返回 `ResourceExhausted: ... no space left on device`，ARM64 apt 步骤被取消。未生成双架构镜像，不能声称任一架构完成构建。

当时末次构建日志写入 `/tmp/marvel-docker-final.log`（临时路径，不作为持久验收附件）。需在有足够构建存储的环境重跑双架构构建；没有更改 Dockerfile、关闭 TLS 校验或清理用户原有镜像来掩盖此限制。

验收结论：PyTorch CPU 分级兼容性及已列黄金参考回归通过；整体迁移准入仍未通过，须先补齐双架构容器验收。未验证部署重连/恢复行为，也未验证原生产角色权重本体（本次以四份发行策略分别复用原角色入口验收）；Go race 通过不等于这些场景的完整部署验收。

## 合入 main 的同步验证

保留 `c119057` 引入的策略去重加载和 Yomi 残局搜索，仅在加载入口增加配置校验与 health 元数据。常规 Python 回归更新为 21 项，16 通过、5 项真实权重测试默认跳过；四档策略及 Yomi 分级权重回归另行显式执行。完整牌局检查复用已有测试方法，分级回归不要求安装生产角色权重和 Yomi 搜索模型。

## 基于 main `60fc4a5` 的移植准备收尾

本轮新增 `douzero/tools/export_marvel_reference.py`，支持 L1–L4，默认种子 `20269999`。
权重与配置校验从 `test_marvel_tiers.py` 提取到 `tools/marvel_release.py` 共同使用，
保留原有真实牌局、遮罩与缓存验收入口，不复制上游测试，也不引入第三方依赖。
生产角色路由、HTTP 协议、Agent 推理实现和 Yomi 搜索参数保持现状。

导出契约与逐字段格式见 [离线黄金参考导出](../douzero/README.md#离线黄金参考导出)：

- 每档 `metadata.json` + `tensors.npz`，版本 `marvel-reference-v1`，记录模型/清单/上游身份、
  精度与库版本、dtype（含字节序）、shape、NPZ SHA-256；禁止 pickle 和非有限数值。
- 真实 EnvBatch 轨迹经 nanopokerlib live history / infoset 编码；保留候选原序、有效索引、
  主牌与带牌 pending、原始有效 logits、Kagami policy logits、网络概率、温度零选择与最终提交动作。
- 覆盖三个座位、PASS 候选、主牌/带牌输入。正常决策 infoset 最短 22 步，16/17/32 及
  L1/L2 的 W−1/W/W+1 在合法完整观测序列内作为缓存前缀检查点导出，覆盖项记为 `prefix_N`。
  每个前缀保留逐步、预填充和续算缓存；前缀 `[0,N)` 后从时间索引 N 续算，不重复或跳过边界帧。
- 主牌/带牌按上游多次 token 决策展开，以 `MAX_GAME_HORIZON` 为深度上限，直到 `is_commit=True`。
  导出时核对完整前向与逐步/各前缀续算的末步概率（`<1e-5`），最终动作核对上游 direct-policy decoder。
  缺权重、摘要错误、配置不符、覆盖不足或非有限值均明确失败，不写成成功基线。

### 本轮最小校验

已执行以下最小校验，没有新增持久测试：

- `timeout 60s douzero/.venv/bin/ruff check douzero/tools/export_marvel_reference.py douzero/tools/marvel_release.py douzero/tests/test_marvel_tiers.py`：`All checks passed!`。
- 对上述三个文件执行 Python `compile(..., 'exec')`：`Syntax OK: 3 Python files`。
- 一个 FP32 `[1,3]` 人工张量（`0.125, -2.5, 7.0`）JSON/NPZ 往返值逐项相等，
  dtype、shape、格式版本及来源元数据一致；CLI 读取输出 `Verified marvel-reference-v1: 1 tensors`。
- 同一样本验证 shape/dtype 漂移、NaN、正负 Inf 与 NPZ 摘要损坏均被拒绝；临时文件已清理。

### 审查后修正与轻量复验

- reset 初始帧的 `is_terminal=True` 仅表示初始边界，采样从后续帧判断终局；
  移除不可能满足的短决策 infoset 长度要求，改为上述前缀检查点。
- 窗口 8/20/0 的无发行权重采样探针各返回 5 个状态，模型长度为 `[22,23,24,33,23]`，
  三个座位、PASS、主牌/带牌及各自全部 `prefix_N` 覆盖项通过。
- 使用固定随机种子 7、history/feature=16/16、单层双头的微型随机初始化 Agent，
  经真实 `export_tier` 完成临时合成 checkpoint 的严格加载、采样、推理和 JSON/NPZ 读回；
  五样本的 token 决策次数为 `[3,1,1,2,1]`，三次查询的路径完成提交，与上游 decoder 一致。
  各阶段 pending、玩家、时间步连续，缓存三玩家长度与 N/末态长度一致，
  窗口 8 各前缀续算的最大概率差为 `8.94e-08`（`<1e-5`）。
  临时合成权重与参考数据已清理，未使用发行权重或完成整局。
- 窗口 20/0 各用一个 33 步真实 infoset 和微型随机 Agent 检查全部前缀：
  逐步/预填充缓存长度均为 N，续算末态长度均为 33，最大概率差均为 `4.47e-08`。

按本轮限定，不运行 `make check-fast`、真实权重导出、整局回归或容器构建。

### 人工 / CI 待执行

在固定上游已安装、发行权重齐全的环境，从仓库根目录运行；导出目录必须是新目录：

```bash
douzero/.venv/bin/python douzero/tools/export_marvel_reference.py \
  /tmp/marvel-reference --models douzero/models --tiers L1 L2 L3 L4 --seed 20269999
for tier in L1 L2 L3 L4; do
  douzero/.venv/bin/python douzero/tools/export_marvel_reference.py \
    "/tmp/marvel-reference/$tier" --verify
done
MARVEL_INTEGRATION=1 douzero/.venv/bin/python -m unittest discover \
  -s douzero/tests -p 'test_marvel_tiers.py' -v
docker buildx build --platform linux/amd64,linux/arm64 \
  -f douzero/Dockerfile.marvel --output type=oci,dest=/tmp/marvel-images.tar .
```

人工 / CI 应保存导出文件、运行输出和容器构建结果，不将真实权重或大规模参考数据提交到 Git。
当前交付为参考导出工具与移植契约；真实导出尚待执行，双架构容器仍沿用此前资源阻塞记录。
黄金基线的完整迁移准入保持待验收。本轮不实现 C++ / GGML 引擎、量化、难度 UI 或训练。
