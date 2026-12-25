---
name: 配音与字幕
description: 逐镜头合成配音 WAV 并回填 audioFile。
---

# 配音与字幕

把分镜里的 `dialogue` 变成逐镜头配音，并让字幕与成片时间轴对齐。

## 步骤

1. `storyboard action=get` 读回每条镜头的 `dialogue`。没有台词的镜头可以跳过配音。
2. 有台词时调 `tts`：`text` 填该镜头台词，若角色卡写了 `voice` 音色提示就传 `voice`，`filename` 建议 `manhua/audio/<id>.wav`。
3. 调 `storyboard action=update` 带 `id` 与 `audioFile` 回填。
4. 字幕不用手写：下游 `compose` 会按分镜顺序与视频时长自动生成 SRT，台词落在对应镜头的时间窗内。

## 约定与排错

- 台词按镜头切，别把整集旁白塞进一个 WAV；否则口型与画面时间轴对不上。
- 报「语音通道不可用」：让用户到设置页「语音通道」启用并填 API Key 与 TTS 模型，配好再重试。
- 配音比镜头视频长时，合成阶段会以视频时长为准裁切，请在写台词时就控制长度。
