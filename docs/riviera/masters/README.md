# 地中海航海俱乐部无 UI 原图

对应 fight-the-landlord 的 a9ecbaa，共 5 张原始 PNG。保留原始像素和拼版。未经过 WebP 反向转换。

| 文件 | 原始尺寸 | 用途 |
| --- | --- | --- |
| lobby-matching.png | 1774 × 887 | 上半为大厅、排行榜和战绩，横屏好友房镜像使用。下半为匹配邮轮 |
| victory-defeat.png | 1774 × 887 | 上半为胜利，下半为失败 |
| waiting-portrait.png | 852 × 1847 | 竖屏好友房 |
| table.png | 1672 × 941 | 横屏牌桌 |
| table-portrait.png | 853 × 1844 | 竖屏牌桌 |

两张拼版各取 1774 × 439 区域，左上角分别为 (0, 1) 和 (0, 446)。二次裁切规则见 `export.sh`。脚本保留原生裁切分辨率（不再放大 `lobby`/`matching`/`settlement`/`defeat`、不压扁 `table-portrait`、不裁掉 `waiting-portrait`），去掉非牌桌横/竖条幅的纯 `#052449` 填充底，由 CSS `background-color: var(--sea)` 承接。

## 复现现有资源

需要 Bash、ImageMagick（`magick` 或 `convert`）与带 `libaom-av1` 的 FFmpeg。`export.sh` 可选传入目标目录（默认新建临时目录），输出 18 张 AVIF 4:4:4 主力图（完整 BT.709/sRGB full-range `nclx` 标签）和 18 张 WebP `sharp-yuv` 兜底图。

```sh
sha256sum -c SHA256SUMS
output=$(bash export.sh)
(cd "$output" && sha256sum -c ../ASSETS-SHA256SUMS)
```

直接覆盖到仓库运行时目录：

```sh
bash export.sh ../../../web/src/assets
```

不同版本的 `libaom-av1` / `libwebp` 编码器可能生成不同字节。
