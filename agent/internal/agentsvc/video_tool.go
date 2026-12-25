package agentsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"baize/internal/tools"
	"baize/internal/videogen"
)

// VideoTool 图生视频工具（image_to_video）：首帧图 + 动作描述 → MP4 落工作目录。
//
// 漫剧管线 A1：storyboard 每个镜头的 imageFile 生成后，由它驱动镜头动起来。
// 配置走 config.VideoGen（设置页「图生视频通道」）；首帧图要公网 URL，本地文件
// 通过配置的 uploadUrl 上传换取，没配就明确报错，绝不静默把本地路径当 URL 发出去。
type VideoTool struct {
	cfg *videogen.Client
	ws  *tools.Workspace
}

func NewVideoTool(cfg *videogen.Client, ws *tools.Workspace) *VideoTool {
	return &VideoTool{cfg: cfg, ws: ws}
}

func (t *VideoTool) Name() string { return "image_to_video" }

func (t *VideoTool) Description() string {
	return "图生视频（image_to_video）：给一张关键帧图（工作目录内 imageFile）与动作/运镜描述，生成一段 MP4 视频落回工作目录。" +
		"漫剧逐镜头动起来就靠它；也支持不传图纯文生视频。需要先在设置页「图生视频通道」启用并配好 API Key；" +
		"本地首帧图需要配公网上传端点（uploadUrl），或直接传公网 imageUrl，否则明确报错。"
}

func (t *VideoTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"prompt": map[string]any{
				"type":        "string",
				"description": "镜头动作 / 运镜 / 环境动态描述（主体从首帧姿态如何运动，镜头推拉摇移）",
			},
			"imageFile": map[string]any{
				"type":        "string",
				"description": "可选：关键帧图路径（工作目录内，通常是 storyboard 回填的 imageFile / gen_image 产物）",
			},
			"imageUrl": map[string]any{
				"type":        "string",
				"description": "可选：公网可访问的首帧图 URL（与 imageFile 二选一；优先用它，无需上传）",
			},
			"filename": map[string]any{
				"type":        "string",
				"description": "可选输出文件名（工作目录内，建议 .mp4）；空 = 自动命名",
			},
			"seconds": map[string]any{
				"type":        "integer",
				"description": "可选视频秒数（4-12，默认 5）",
			},
			"aspectRatio": map[string]any{
				"type":        "string",
				"description": "可选画幅，如 9:16（竖屏漫剧默认）/ 16:9",
			},
		},
		"required": []string{"prompt"},
	}
}

func (t *VideoTool) Mutating() bool { return true }

func (t *VideoTool) Run(ctx context.Context, args map[string]any) (any, error) {
	prompt, _ := args["prompt"].(string)
	imageFile := strings.TrimSpace(toStr(args["imageFile"]))
	imageURL := strings.TrimSpace(toStr(args["imageUrl"]))
	filename := strings.TrimSpace(toStr(args["filename"]))
	seconds := 0
	if v, ok := args["seconds"].(float64); ok && v > 0 {
		seconds = int(v)
	}
	aspect, _ := args["aspectRatio"].(string)

	req := videogen.Request{
		Prompt: prompt, ImageURL: imageURL, Seconds: seconds, AspectRatio: aspect,
	}
	if imageFile != "" {
		abs, err := t.ws.Resolve(imageFile)
		if err != nil {
			return nil, fmt.Errorf("image_to_video：首帧图越出工作目录：%w", err)
		}
		if _, err := os.Stat(abs); err != nil {
			return nil, fmt.Errorf("image_to_video：找不到首帧图 %s：%w", imageFile, err)
		}
		req.FirstFrame = abs
	}

	res, err := t.cfg.Generate(ctx, req)
	if err != nil {
		return nil, err
	}
	if filename == "" {
		filename = fmt.Sprintf("image_to_video-%s.mp4", time.Now().Format("20060102-150405"))
	}
	if !strings.EqualFold(filepath.Ext(filename), ".mp4") {
		filename += ".mp4"
	}
	out, err := t.ws.Resolve(filename)
	if err != nil {
		return nil, fmt.Errorf("image_to_video：输出文件名越出工作目录：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, fmt.Errorf("建目录失败：%w", err)
	}
	if err := os.WriteFile(out, res.Bytes, 0o644); err != nil {
		return nil, fmt.Errorf("写视频文件失败：%w", err)
	}
	payload := map[string]any{
		"ok": true, "file": out, "url": res.URL, "videoId": res.VideoID,
		"model": res.Model, "mode": res.Mode, "seconds": res.Duration,
	}
	if imageFile != "" {
		payload["imageFile"] = imageFile
	}
	if imageURL != "" {
		payload["imageUrl"] = imageURL
	}
	b, _ := json.Marshal(payload)
	return string(b), nil
}
