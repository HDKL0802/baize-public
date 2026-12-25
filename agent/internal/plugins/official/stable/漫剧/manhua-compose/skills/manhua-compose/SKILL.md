---
name: 成片合成
description: 按分镜拼接镜头视频、混音并生成 SRT 成片。
---

# 成片合成

漫剧最后一公里：把逐镜头视频、配音、台词拼成一条可发布的 MP4 成片。

## 步骤

1. `storyboard action=get` 检查每个镜头是否都已回填 `videoFile`；缺任何一条就明确报出镜头号，回去补 `image_to_video`，不要拼出半截成片。
2. 调 `compose`：`output` 建议 `manhua/output/final-<日期>.mp4`，`srt` 留空自动生成同名 `.srt`，`fps` 默认 24，`duckVolume` 默认 0.25（有配音时压低镜头原声）。
3. 核对返回值：`segments` 应等于镜头数，`seconds` 应等于各镜头时长之和，`file` 和 `srt` 都存在。
4. 把成片路径与 SRT 路径如实交给用户，并列出仍未完成的镜头。

## 依赖与排错

- 依赖本机 `ffmpeg` / `ffprobe`；缺失时工具会报安装地址，不会静默产出空文件。Windows 可从 https://www.gyan.dev/ffmpeg/builds/ 下载并加进 PATH，或在 `compose` 里传 `ffmpegPath`。
- 画面尺寸不一致时工具会统一缩放到 `width`/`height` 并补黑边，不会拉伸变形。
- 想关闭字幕传 `srt: "none"`。
