# 地中海航海俱乐部

[无 UI 背景原图与导出说明](masters/README.md) 包含 5 张 PNG、导出脚本和 18 个运行时 WebP 的校验清单。

以下效果图供界面重构参考，包含示例文字、控件与牌面。游戏继续使用现有扑克牌组件。

| 场景 | 设计参考 |
| --- | --- |
| [游戏大厅](lobby.png) | 03 双人露台牌局 |
| [在线匹配](matching.png) | 邮轮启航 |
| [好友房间](friends-room.png) | 横屏与竖屏席位布局 |
| [游戏牌桌](table.png) | A3 航海罗盘牌桌 |
| [胜利结算](victory.png) | 日落露台 |
| [失败结算](defeat.png) | 蓝调黄昏，已修复桌面手部遮挡，含竖屏 |
| [排行榜](leaderboard.png) | 横屏与竖屏榜单 |
| [个人战绩](stats.png) | 横屏与竖屏统计 |

[Seaside Deal 循环母版](Seaside-loop-19.2LUFS.wav) 来自 Seamless Loop (1)，已校准循环点和响度。WAV 为 48 kHz、16 位、立体声，时长 32.976 秒，综合响度 −19.2 LUFS，真峰值 −4.4 dBTP。

本目录保留设计原图和 WAV 母版。游戏从 `web/src/assets` 加载独立的 WebP 牌桌和头像。大厅音乐优先加载 Ogg Opus，不支持时使用 MP3。两版均为 48 kHz 立体声，解码时长 32.976 秒，综合响度 −19.2 LUFS。

发牌音效由 `cardShuffle.ogg` 剪辑而成，时长 3.87 秒。游戏使用 [H 版](../../web/src/assets/audio/gaming/effects/deal.mp3)，从第 1 张到第 17 张手牌，每隔一张播放一次落牌声，共 9 次，重音比对应的落牌动画结束时间早约 30 毫秒。[G 版后备母带](Deal-G-Light.wav) 保留 17 次轻重交替的落牌声，未打包进游戏。
