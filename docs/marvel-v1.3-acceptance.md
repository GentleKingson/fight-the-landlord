# MARVEL v1.3 黄金基线验收（2026-12-07）

上游固定提交：`81218773c12d5de4fd27d14309831c766429c6d4`。
本机 Python 3.12.14，PyTorch 2.15.0+cpu，nanopokerlib `0b20261207+g8121877`，CPU 两线程。

## 已完成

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

## 容器最终记录：未通过（环境资源阻塞）

执行了 `docker buildx build --platform linux/amd64,linux/arm64 -f douzero/Dockerfile.marvel --secret id=proxy_ca,src=/etc/ssl/certs/ca-certificates.crt --output type=oci,dest=/tmp/marvel-images.tar .`。
默认 docker driver 不支持多架构，因此建立独立 docker-container 构建器；为 Docker Hub / GHCR 配置环境代理及 CA 后，镜像拉取和 AMD64 apt 安装完成，ARM64 通过 BuildKit 自带 QEMU 执行 apt。
最终 AMD64 在 `COPY scripts/setup-marvel.sh /app/scripts/` 准备 native snapshot 时返回 `ResourceExhausted: ... no space left on device`，ARM64 apt 步骤被取消。未生成双架构镜像，不能声称任一架构完成构建。

完整末次构建日志保留于 `/tmp/marvel-docker-final.log`。需在有足够构建存储的环境重跑双架构构建；本次没有更改 Dockerfile、关闭 TLS 校验或清理用户原有镜像来掩盖此限制。

验收结论：PyTorch CPU 分级兼容性及已列黄金参考回归通过；整体迁移准入仍未通过，须先补齐双架构容器验收。未验证部署重连/恢复行为，也未验证原生产角色权重本体（本次以四份发行策略分别复用原角色入口验收）；Go race 通过不等于这些场景的完整部署验收。

## 合入 main 的同步验证

保留 `c119057` 引入的策略去重加载和 Yomi 残局搜索，仅在加载入口增加配置校验与 health 元数据。常规 Python 回归更新为 21 项，16 通过、5 项真实权重测试默认跳过；四档策略及 Yomi 分级权重回归另行显式执行。完整牌局检查复用已有测试方法，分级回归不要求安装生产角色权重和 Yomi 搜索模型。
