package agentsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"baize/internal/tools"
)

// StoryboardTool 漫剧项目工具（storyboard）：漫剧管线的第一刀（待办清单 §四 item 13）。
//
// 分工：小说 → 分镜的「拆」由模型自己完成（白泽本来就是 LLM，读小说写分镜是本职）；
// 这个工具负责把成果**结构化落盘并校验**，让后续每一步（角色卡 / 逐镜头出图 / 配音 / 合成）
// 都有稳定的机器可读依据，而不是散在对话里。
//
// 项目结构（工作目录内，manhua/）：
//
//	manhua/
//	  novel.md        小说原文（save 时一并写入）
//	  storyboard.json 分镜表（schema 校验后原子写）
//	  characters/     角色卡（gen_image 产物，后续轮次用）
//	  shots/          逐镜头场景图（gen_image 产物）
//	  audio/          逐镜头配音（tts 产物）
//	  output/         成片（拼接合成产物）
type StoryboardTool struct {
	ws *tools.Workspace
}

// NewStoryboardTool 创建漫剧项目工具。
func NewStoryboardTool(ws *tools.Workspace) *StoryboardTool {
	return &StoryboardTool{ws: ws}
}

// Shot 一个分镜（镜头）：schema 是后续管线各步的契约。
type Shot struct {
	ID         string   `json:"id"`                   // 镜头号（如 S01）
	Title      string   `json:"title"`                // 镜头标题
	Scene      string   `json:"scene"`                 // 画面描述（喂 gen_image 的提示词底稿）
	Dialogue   string   `json:"dialogue,omitempty"`   // 旁白/台词（喂 tts 的稿子）
	Duration   int      `json:"duration,omitempty"`   // 预计时长（秒），可空
	Characters []string `json:"characters,omitempty"` // 出现的角色 slug（gen_image 传 character=<slug> 自动带一致性锁定）
	ImageFile  string   `json:"imageFile,omitempty"`  // 场景图（出图后回填）
	VideoFile  string   `json:"videoFile,omitempty"`  // 镜头视频（image_to_video 后回填）
	AudioFile  string   `json:"audioFile,omitempty"`  // 配音（合成后回填）
}

// Name 工具名
func (t *StoryboardTool) Name() string { return "storyboard" }

// Description 说明
func (t *StoryboardTool) Description() string {
	return "漫剧项目工具（storyboard）：init 建项目骨架；save 写入小说原文与分镜表（校验镜头 schema：id/title/scene 必填，" +
		"dialogue/duration 可选）；get 读回当前分镜与进度；update 按 id 回填镜头产物（imageFile/videoFile/audioFile）。" +
		"做「小说 → 一集漫剧」时用它管理项目状态，" +
		"分镜拆解由你完成后经 save 落盘，别把分镜只留在对话里。"
}

// Schema 参数说明
func (t *StoryboardTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"action": map[string]any{
				"type":        "string",
				"enum":        []string{"init", "save", "get", "update"},
				"description": "init=建项目骨架；save=写入小说/分镜（重写整表）；get=读回分镜与进度；update=按 id 回填镜头产物（imageFile/audioFile）",
			},
			"novel": map[string]any{
				"type":        "string",
				"description": "save 时可选：小说原文（整篇写入 manhua/novel.md）",
			},
			"shots": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id": map[string]any{ "type": "string", "description": "镜头号，如 S01" },
						"title": map[string]any{ "type": "string" },
						"scene": map[string]any{ "type": "string", "description": "画面描述（gen_image 提示词底稿）" },
						"dialogue": map[string]any{ "type": "string", "description": "旁白/台词（可空）" },
						"duration": map[string]any{ "type": "integer", "description": "预计秒数（可空）" },
						"characters": map[string]any{
							"type":        "array",
							"items":       map[string]any{ "type": "string" },
							"description": "该镜头出现的角色 slug（character save 建卡后填；出图时 gen_image 传 character=<slug> 自动带一致性锁定）",
						},
					},
					"required": []string{"id", "title", "scene"},
				},
				"description": "save 时给：完整分镜表（覆盖式写入）",
			},
			"id": map[string]any{
				"type":        "string",
				"description": "update 时给：要回填的镜头号，如 S01",
			},
			"imageFile": map[string]any{
				"type":        "string",
				"description": "update 时可选：场景图文件路径（gen_image 产物），回填到该镜头",
			},
			"videoFile": map[string]any{
				"type":        "string",
				"description": "update 时可选：镜头视频文件路径（image_to_video 产物），回填到该镜头",
			},
			"audioFile": map[string]any{
				"type":        "string",
				"description": "update 时可选：配音文件路径（tts 产物），回填到该镜头",
			},
		},
		"required": []string{"action"},
	}
}

// Mutating 会写工作目录
func (t *StoryboardTool) Mutating() bool { return true }

// Run 执行
func (t *StoryboardTool) Run(_ context.Context, args map[string]any) (any, error) {
	action, _ := args["action"].(string)
	switch action {
	case "init":
		return t.init()
	case "save":
		return t.save(args)
	case "get":
		return t.get()
	case "update":
		return t.update(args)
	default:
		return nil, fmt.Errorf("storyboard：未知 action %q（init / save / get / update）", action)
	}
}

func (t *StoryboardTool) init() (any, error) {
	for _, d := range []string{"manhua", "manhua/characters", "manhua/shots", "manhua/audio", "manhua/output"} {
		abs, err := t.ws.Resolve(d)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return nil, fmt.Errorf("建目录失败（%s）：%w", d, err)
		}
	}
	// storyboard.json 不存在才建空表，别覆盖已有进度
	abs, err := t.ws.Resolve("manhua/storyboard.json")
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); os.IsNotExist(err) {
		if err := writeStoryboard(abs, nil); err != nil {
			return nil, err
		}
	}
	return map[string]any{"ok": true, "root": "manhua/", "structure": []string{
		"novel.md", "storyboard.json", "characters/", "shots/", "audio/", "output/",
	}}, nil
}

func (t *StoryboardTool) save(args map[string]any) (any, error) {
	novel, _ := args["novel"].(string)
	rawShots, _ := args["shots"].([]any)

	shots, err := validateShots(rawShots)
	if err != nil {
		return nil, err
	}
	if len(shots) == 0 && strings.TrimSpace(novel) == "" {
		return nil, fmt.Errorf("storyboard：save 至少要给 novel 或 shots 之一")
	}
	if strings.TrimSpace(novel) != "" {
		abs, err := t.ws.Resolve("manhua/novel.md")
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, fmt.Errorf("建目录失败：%w", err)
		}
		if err := os.WriteFile(abs, []byte(novel), 0o644); err != nil {
			return nil, fmt.Errorf("写小说原文失败：%w", err)
		}
	}
	if len(shots) > 0 {
		abs, err := t.ws.Resolve("manhua/storyboard.json")
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, fmt.Errorf("建目录失败：%w", err)
		}
		if err := writeStoryboard(abs, shots); err != nil {
			return nil, err
		}
	}
	return t.get()
}

func (t *StoryboardTool) get() (any, error) {
	abs, err := t.ws.Resolve("manhua/storyboard.json")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("还没有漫剧项目：先调 storyboard action=init 建骨架")
		}
		return nil, fmt.Errorf("读分镜表失败：%w", err)
	}
	var shots []Shot
	_ = json.Unmarshal(data, &shots)
	return map[string]any{
		"shots":     shots,
		"shotCount": len(shots),
		"note":      "imageFile/videoFile/audioFile 由后续出图、生视频、配音步骤回填；characters 列出该镜头角色 slug（gen_image 传 character=<slug>）",
	}, nil
}

// update 按 id 回填镜头产物字段（出图后回填 imageFile、生视频后回填 videoFile、配音后回填 audioFile）。
// 只改给的字段，其余不动；找不到镜头号明确报错。
func (t *StoryboardTool) update(args map[string]any) (any, error) {
	id := strings.TrimSpace(toStr(args["id"]))
	if id == "" {
		return nil, fmt.Errorf("storyboard：update 要给 id（要回填哪个镜头）")
	}
	imageFile := strings.TrimSpace(toStr(args["imageFile"]))
	videoFile := strings.TrimSpace(toStr(args["videoFile"]))
	audioFile := strings.TrimSpace(toStr(args["audioFile"]))
	if imageFile == "" && videoFile == "" && audioFile == "" {
		return nil, fmt.Errorf("storyboard：update 至少要给 imageFile / videoFile / audioFile 之一")
	}
	abs, err := t.ws.Resolve("manhua/storyboard.json")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("还没有漫剧项目：先调 storyboard action=init 建骨架")
		}
		return nil, fmt.Errorf("读分镜表失败：%w", err)
	}
	var shots []Shot
	if err := json.Unmarshal(data, &shots); err != nil {
		return nil, fmt.Errorf("分镜表损坏，请用 save 重写整表：%w", err)
	}
	hit := false
	for i := range shots {
		if shots[i].ID != id {
			continue
		}
		hit = true
		if imageFile != "" {
			shots[i].ImageFile = imageFile
		}
		if videoFile != "" {
			shots[i].VideoFile = videoFile
		}
		if audioFile != "" {
			shots[i].AudioFile = audioFile
		}
	}
	if !hit {
		return nil, fmt.Errorf("storyboard：分镜表里没有镜头 %s（用 get 查现有镜头号）", id)
	}
	if err := writeStoryboard(abs, shots); err != nil {
		return nil, err
	}
	return t.get()
}

// validateShots 校验模型给的分镜数组：id/title/scene 必填非空、id 不重复。坏一条就整表拒绝。
func validateShots(raw []any) ([]Shot, error) {
	seen := map[string]bool{}
	var shots []Shot
	for i, r := range raw {
		m, ok := r.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("storyboard：第 %d 条分镜不是对象", i+1)
		}
		var s Shot
		s.ID = strings.TrimSpace(toStr(m["id"]))
		s.Title = strings.TrimSpace(toStr(m["title"]))
		s.Scene = strings.TrimSpace(toStr(m["scene"]))
		s.Dialogue = strings.TrimSpace(toStr(m["dialogue"]))
		if v, ok := m["duration"].(float64); ok && v > 0 {
			s.Duration = int(v)
		}
		if raw, ok := m["characters"].([]any); ok {
			for _, c := range raw {
				if cs := strings.TrimSpace(toStr(c)); cs != "" {
					s.Characters = append(s.Characters, strings.ToLower(cs))
				}
			}
		}
		if s.ID == "" || s.Title == "" || s.Scene == "" {
			return nil, fmt.Errorf("storyboard：第 %d 条分镜缺 id/title/scene 必填项", i+1)
		}
		if seen[s.ID] {
			return nil, fmt.Errorf("storyboard：镜头号重复（%s）", s.ID)
		}
		seen[s.ID] = true
		shots = append(shots, s)
	}
	return shots, nil
}

// writeStoryboard 分镜表落盘（先写临时文件再改名，避免半截 JSON）。
func writeStoryboard(abs string, shots []Shot) error {
	if shots == nil {
		shots = []Shot{}
	}
	data, err := json.MarshalIndent(shots, "", "  ")
	if err != nil {
		return err
	}
	tmp := abs + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写分镜表失败：%w", err)
	}
	return os.Rename(tmp, abs)
}

func toStr(v any) string {
	s, _ := v.(string)
	return s
}
