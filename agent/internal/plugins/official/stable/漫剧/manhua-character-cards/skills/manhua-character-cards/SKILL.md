---
name: 角色卡一致性
description: 建角色画风锁与外形关键词，跨镜头锁定人物长相。
---

# 角色卡一致性

漫剧跨镜头最容易翻车的是「同一个人每张图长得不一样」。白泽的解法是**提示词层锁定**：角色卡把画风与外形写成固定关键词，每次出图由工具确定性拼接，供应商无关，不依赖未必可用的 `/images/edits`。

## 步骤

1. 从分镜表 `characters` 收集全部角色 slug。
2. 每个角色调 `character action=save`：`slug`（小写字母/数字/连字符）、`name`、`styleLock`（全项目统一的画风与画幅，如「国漫赛璐璐，9:16 竖屏，电影级布光」）、`appearance`（发色/发型/服装/标志特征写死）、可选 `voice`。`styleLock` 与 `appearance` 至少要给一个。
3. 有条件时调 `character action=anchor` 出 `manhua/characters/<slug>.png` 锚点图，肉眼核对角色长相，不合格就改卡重出。
4. 调 `character action=list` 核对卡数、锚点有无与分镜引用次数。

## 使用方式

逐镜头出图时给 `gen_image` 传 `character=<slug>`，工具会把卡的固定关键词块自动拼进 `prompt`；**不要在 `prompt` 里重复写外形**，避免两套描述打架。卡不存在或项目没建都明确报错，绝不静默降级成无锁定出图。

## 常见问题

- 锚点图出不来：检查设置页「文生图通道」是否启用并填了 API Key。
- 卡被自己改坏了：`list` 会把坏卡标成「卡损坏」，用 `save` 覆写即可修复。
