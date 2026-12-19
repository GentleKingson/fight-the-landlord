# 地中海航海俱乐部无 UI 原图

对应 fight-the-landlord 的 a9ecbaa，共 5 张原始 PNG。保留原始像素和拼版。未经过 WebP 反向转换。

| 文件 | 原始尺寸 | 用途 |
| --- | --- | --- |
| lobby-matching.png | 1774 × 887 | 上半为大厅、排行榜和战绩，横屏好友房镜像使用。下半为匹配邮轮 |
| victory-defeat.png | 1774 × 887 | 上半为胜利，下半为失败 |
| waiting-portrait.png | 852 × 1847 | 竖屏好友房 |
| table.png | 1672 × 941 | 横屏牌桌 |
| table-portrait.png | 853 × 1844 | 竖屏牌桌 |

两张拼版各取 1774 × 439 区域，左上角分别为 (0, 1) 和 (0, 446)。二次裁切与深蓝补底规则见 export.sh。背景渐变由客户端 CSS 绘制。制作更高清的版本时注意条幅的实际像素高度。

## 复现现有资源

在解压目录运行以下命令。需要 Bash 与 ImageMagick（本次使用 7.1.1-43 Q16，提供 convert 命令）。脚本会新建并输出独立目录，保留现有文件。切换到该目录后执行最后一条校验命令。

```sh
sha256sum -c SHA256SUMS
output=$(bash export.sh)
(cd "$output" && sha256sum -c ../WEBP-SHA256SUMS)
```

本次 18 个 WebP 均与仓库文件逐字节一致。其他版本的编码器可能生成不同字节。
