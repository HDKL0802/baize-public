---
name: 漫剧总控
description: 从一部小说到一集竖屏漫剧的端到端编排与验收。
---

# 漫剧总控

把「一部小说 → 一集可发布的竖屏漫剧」当成一条确定性流水线来跑，不要靠对话里零散的文字凑成片。

## 一、开项目

调 `storyboard` 的 `action=init`，在工作目录建出 `manhua/` 骨架（`novel.md`、`storyboard.json`、`characters/`、`shots/`、`audio/`、`output/`）。
再把小说原文通过 `storyboard action=save` 的 `novel` 参数写入 `manhua/novel.md`。已有进度不要覆盖重来。

## 二、按依赖顺序跑六个环节

1. `manhua-novel-adapt`：拆人物与分镜，`storyboard action=save` 落盘校验。
2. `manhua-character-cards`：`character save` 建卡，必要时 `anchor` 出锚点图核对长相。
3. `manhua-shot-image`：逐镜头 `gen_image`（带 `character=<slug>`）出关键帧，回填 `imageFile`。
4. `manhua-shot-video`：逐镜头 `image_to_video` 出 MP4，回填 `videoFile`。
5. `manhua-voiceover`：逐镜头 `tts` 出配音，回填 `audioFile`。
6. `manhua-compose`：`compose` 拼成片 + 混音 + SRT。

## 三、硬停规则（绝不静默失败）

- 缺 API Key 或 ffmpeg 时工具会明确报错，直接把报错告诉用户并指明设置页「文生图通道」/「图生视频通道」/「语音通道」或安装 ffmpeg，**不要假装完成**。
- 本地首帧图要给图生视频用，必须配置公网上传端点或传 `imageUrl`；不要把本地路径当 URL 发给供应商。
- 每完成一步都要用 `storyboard action=get` 核对回填状态，再进下一步。

## 四、验收清单

用 `storyboard get` 检查每个镜头都有 `imageFile`、`videoFile`；`compose` 返回的 `file` 存在、大小非零且 `srt` 与台词条数对得上。把成片路径与未达成项如实列给用户。
