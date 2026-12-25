---
name: 小说改编拆镜
description: 把小说拆成角色表与结构化分镜表并落盘校验。
---

# 小说改编拆镜

把小说原文变成 `manhua/storyboard.json` 里**能被机器接住**的分镜表，而不是一段自由的文字提纲。

## 步骤

1. 先调 `storyboard action=init` 建骨架；把原文交给 `storyboard action=save` 的 `novel` 参数落盘。
2. 通读原文，抽出：人物名单（给每个角色定 slug，小写字母/数字/连字符，如 `ling-ce`）、场景清单、台词/旁白、情绪起伏。
3. 按故事单元切成镜头，每条镜头给齐 `id`（如 S01，不能重复）、`title`、`scene`（画面描述，将作为 `gen_image` 提示词底稿）、`dialogue`（台词/旁白，将作为 `tts` 与 SRT 的稿子）、`duration`（秒）、`characters`（该镜头出现的角色 slug 数组）。
4. 调 `storyboard action=save` 带 `shots` 整表写入；工具会校验必填项与重复 id，坏一条整表拒绝。
5. 调 `storyboard action=get` 读回确认 `shotCount` 与角色引用无误。

## 约定

- `scene` 写清主体、动作、场景、光线，但**不要写死角色外形**——外形由角色卡的 `styleLock` / `appearance` 在出图时确定性拼接，避免跨镜头漂移。
- 一集按 12-24 个镜头规划，单镜头视频 4-12 秒；别把一章书塞进一个镜头。
- 拆不出来的信息标成待确认，不要自己编剧情。
