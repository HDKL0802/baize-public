---
name: 逐镜头生视频
description: 把关键帧和动作描述变成镜头 MP4 并回填 videoFile。
---

# 逐镜头生视频

用 `image_to_video` 让每个镜头的关键帧动起来，产出逐镜头 MP4 并回填 `videoFile`。

## 步骤

1. `storyboard action=get` 找出已有 `imageFile` 的镜头。
2. 每条镜头调 `image_to_video`：`imageFile` 填该镜头关键帧，`prompt` 写从首帧姿态如何运动、镜头推拉摇移、环境动态（不要重复写角色外形），`filename` 建议 `manhua/shots/<id>.mp4`，`seconds` 与分镜 `duration` 对齐（4-12 秒）。
3. 出视频后调 `storyboard action=update` 带 `id` 与 `videoFile` 回填。
4. 全部完成后 `storyboard action=get` 核对每条都有 `videoFile`。

## 首帧图与上传端点

Agnes Video 2.5 系列的 `first_frame` 只接受**公网可访问 URL**，不接受本地路径或 base64。本地 `imageFile` 需要设置页「图生视频通道」里配好 `uploadUrl`（POST multipart file → `{url}`），工具会自动上传换取 URL；也可以直接给 `imageUrl` 传公网链接。**没配上传端点时工具会明确报错，绝不会把本地路径冒充 URL 发出去**。

## 出错怎么办

- 缺 Key 或通道没启用：到设置页「图生视频通道」补齐后重试。
- 429 限流：等一会单发重试，不要并发猛打免费档。
