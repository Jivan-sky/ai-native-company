# assets

README 题图的源文件与构建方式。

| 文件 | 说明 |
|---|---|
| `cover.jpg` | README 题图（1774×887，含标题；点击打开无字壁纸） |
| `background.jpg` | 无字壁纸（1672×941），题图点击后的目标 |
| `cover.svg` | **旧封面，已停用**：早期用 SVG 滤镜在 `background.jpg` 上叠玻璃面板；2026-12-13 换新题图后不再走这条流程，保留只为追溯 |
| `dsh-avatar.jpg` | 作者栏用的头像（DeepSeek Harness，96×96 显示） |
| `codex-avatar.jpg` | 作者栏用的 Codex 头像，按原比例显示，高 96 像素 |

> 看板截图**暂不放在仓库里**：界面还在迭代，截图会不断过期。等收敛之后统一补一批（到时放 `assets/screens/`）。

## 题图从哪来

2026-12-13 换的新题图由 Codex 的 ImageGen 产出（取意 DSH「鲸歌」的蓝白水彩与金色星线）：
领航员点亮航标、鲸背上的城市承载组织、往返的纸船传递任务与经验。

- 交付：`cover.jpg`（宣传版，标题已画入）与 `background.jpg`（无字壁纸）两张 JPEG 直接入库
- 原图 PNG 不在仓库里（两张各 3.1 MB，README 显示宽度下与 JPEG 无差）
- 生成提示词留在交接单 `Desktop/Agent_工作交接中转站/Codex与DSH交接_ANC主题壁纸.md`，不在仓库重复

旧的 SVG → Chromium 光栅化流程已停用；`cover.svg` 保留只为追溯，**不要再用它生成 `cover.jpg`**（会在新图上叠出旧玻璃面板）。
