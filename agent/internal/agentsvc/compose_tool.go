package agentsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"baize/internal/compose"
	"baize/internal/tools"
)

// ComposeTool 漫剧成片合成工具（compose）：按 storyboard 顺序拼接镜头视频，
// 混入配音（有配音时压低镜头原声）并生成 SRT 字幕。
// 依赖本机 ffmpeg；缺失时明确报错，不静默失败。
type ComposeTool struct {
	ws *tools.Workspace
}

func NewComposeTool(ws *tools.Workspace) *ComposeTool { return &ComposeTool{ws: ws} }

func (t *ComposeTool) Name() string { return "compose" }

func (t *ComposeTool) Description() string {
	return "漫剧成片合成（compose）：读 manhua/storyboard.json，按镜头顺序拼 videoFile 成一条 MP4，" +
		"有 audioFile 时混入配音并压低原声，同时生成 SRT 字幕。未回填 videoFile 的镜头会明确报错。需要本机 ffmpeg。"
}

func (t *ComposeTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"output": map[string]any{
				"type":        "string",
				"description": "可选成片文件名（工作目录内，默认 manhua/output/final-时间戳.mp4）",
			},
			"srt": map[string]any{
				"type":        "string",
				"description": "可选字幕文件名（工作目录内，默认与成片同名 .srt；传 none 关闭）",
			},
			"ffmpegPath": map[string]any{
				"type":        "string",
				"description": "可选 ffmpeg 可执行文件路径；空 = 从 PATH 查找",
			},
			"width": map[string]any{ "type": "integer", "description": "可选统一宽度（默认沿用第一段）" },
			"height": map[string]any{ "type": "integer", "description": "可选统一高度（默认沿用第一段）" },
			"fps": map[string]any{ "type": "integer", "description": "可选帧率（默认 24）" },
			"duckVolume": map[string]any{ "type": "number", "description": "可选原声压低系数（默认 0.25）" },
		},
	}
}

func (t *ComposeTool) Mutating() bool { return true }

func (t *ComposeTool) Run(ctx context.Context, args map[string]any) (any, error) {
	abs, err := t.ws.Resolve("manhua/storyboard.json")
	if err != nil { return nil, err }
	raw, err := os.ReadFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("还没有漫剧项目：先调 storyboard action=init 建骨架")
		}
		return nil, fmt.Errorf("读分镜表失败：%w", err)
	}
	var shots []Shot
	if err := json.Unmarshal(raw, &shots); err != nil {
		return nil, fmt.Errorf("分镜表损坏：%w", err)
	}
	if len(shots) == 0 {
		return nil, fmt.Errorf("分镜表为空：先 storyboard save 写分镜")
	}
	var segs []compose.Segment
	for _, s := range shots {
		if strings.TrimSpace(s.VideoFile) == "" {
			return nil, fmt.Errorf("镜头 %s 还没回填 videoFile：先 image_to_video 生成镜头视频，再 storyboard update 回填", s.ID)
		}
		video, err := t.ws.Resolve(s.VideoFile)
		if err != nil { return nil, fmt.Errorf("镜头 %s 视频路径越界：%w", s.ID, err) }
		if _, err := os.Stat(video); err != nil {
			return nil, fmt.Errorf("镜头 %s 找不到视频文件 %s：%w", s.ID, s.VideoFile, err)
		}
		seg := compose.Segment{Video: video, Dialogue: s.Dialogue}
		if strings.TrimSpace(s.AudioFile) != "" {
			audio, err := t.ws.Resolve(s.AudioFile)
			if err != nil { return nil, fmt.Errorf("镜头 %s 配音路径越界：%w", s.ID, err) }
			if _, err := os.Stat(audio); err != nil {
				return nil, fmt.Errorf("镜头 %s 找不到配音文件 %s：%w", s.ID, s.AudioFile, err)
			}
			seg.Audio = audio
		}
		segs = append(segs, seg)
	}

	output := strings.TrimSpace(toStr(args["output"]))
	if output == "" {
		output = fmt.Sprintf("manhua/output/final-%s.mp4", time.Now().Format("20060102-150405"))
	}
	outAbs, err := t.ws.Resolve(output)
	if err != nil { return nil, fmt.Errorf("输出文件名越界：%w", err) }
	srt := strings.TrimSpace(toStr(args["srt"]))
	if srt == "none" {
		srt = ""
	} else if srt == "" {
		srt = strings.TrimSuffix(outAbs, filepath.Ext(outAbs)) + ".srt"
	} else {
		srt, err = t.ws.Resolve(srt)
		if err != nil { return nil, fmt.Errorf("字幕文件名越界：%w", err) }
	}
	var width, height, fps int
	if v, ok := args["width"].(float64); ok && v > 0 { width = int(v) }
	if v, ok := args["height"].(float64); ok && v > 0 { height = int(v) }
	if v, ok := args["fps"].(float64); ok && v > 0 { fps = int(v) }
	duck := 0.0
	if v, ok := args["duckVolume"].(float64); ok && v > 0 { duck = v }
	ffmpeg, _ := args["ffmpegPath"].(string)

	result, err := compose.Compose(ctx, segs, compose.Options{
		FFmpeg: ffmpeg, Output: outAbs, SRT: srt,
		Width: width, Height: height, FPS: fps, DuckVolume: duck,
	})
	if err != nil { return nil, err }
	payload := map[string]any{
		"ok": true, "file": result.Output, "srt": result.SRT,
		"segments": result.Segments, "seconds": result.Seconds,
	}
	b, _ := json.Marshal(payload)
	return string(b), nil
}
