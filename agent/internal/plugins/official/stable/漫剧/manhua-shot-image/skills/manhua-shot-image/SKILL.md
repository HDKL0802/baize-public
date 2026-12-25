---
name: 逐镜头出图
description: 按分镜表逐条出关键帧并回填 imageFile。
---

# 逐镜头出图

把 `storyboard.json` 里每条 `scene` 变成一张可用的关键帧图，并把路径回填到对应镜头。

## 步骤

1. `storyboard action=get` 读回分镜表，逐条确认 `scene` 与 `characters`。
2. 每个镜头调 `gen_image`：`prompt` 用 `scene` 的画面描述，`character` 填该镜头的主角 slug（多个角色时优先主视角角色，其余角色外形简要写进 prompt），`filename` 建议 `manhua/shots/<id>.png`。
3. 出图后调 `storyboard action=update` 带 `id=<镜头号>` 与 `imageFile=<刚落盘的路径>` 回填。
4. 全部跑完再 `storyboard action=get` 检查是不是每条都有 `imageFile`。

## 出错怎么办

- 报「还没配文生图 API Key」：让用户到设置页「文生图通道」启用并填 Key，配好再继续，不要伪造图片路径。
- 报角色卡不存在：先按 `manhua-character-cards` 建卡，再重跑该镜头。
- 关键帧与分镜不符：改 `scene` 后重新 `storyboard action=save` 再出图，别只改对话文字。
