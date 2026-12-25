package agentsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"baize/internal/imggen"
	"baize/internal/tools"
)

// ImageGenTool 文生图工具（gen_image）：prompt → PNG/JPG 落在工作目录。
//
// 为什么放 agentsvc 而不是 tools：tools 包不能反向依赖 imggen（媒体包 → config → mcp → tools 会成环，
// 同 gen3d 的理由）。配置走 config.ImageGen（设置页「文生图通道」小节），没配时工具明确报错
// 并告诉去哪儿配，绝不静默失败。
//
// 漫剧管线的底座工具：逐镜头场景图、角色卡都靠它出图。
type ImageGenTool struct {
	cfg *imggen.Client
	ws  *tools.Workspace
}

// NewImageGenTool 创建文生图工具。cfg 由调用方从 config.ImageGen 现场映射（每次运行重建注册表）。
func NewImageGenTool(cfg *imggen.Client, ws *tools.Workspace) *ImageGenTool {
	return &ImageGenTool{cfg: cfg, ws: ws}
}

// Name 工具名
func (t *ImageGenTool) Name() string { return "gen_image" }

// Description 说明
func (t *ImageGenTool) Description() string {
	return "文生图（gen_image）：把一段画面描述生成成图片文件，落回工作目录并返回路径。" +
		"适合漫剧场景图、角色立绘、封面配图等。需要先在后端配置里启用文生图通道并填好 API Key；没配会明确报错。"
}

// Schema 参数说明
func (t *ImageGenTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"prompt": map[string]any{
				"type":        "string",
				"description": "画面描述（写清主体、动作、场景；角色一致性由 character 参数自动附加，别在这里重复写外形）",
			},
			"character": map[string]any{
				"type":        "string",
				"description": "可选：角色卡 slug（character save 建卡后用它；工具自动把卡的画风锁+外形关键词拼进提示词，保证跨镜头一致）",
			},
			"filename": map[string]any{
				"type":        "string",
				"description": "可选输出文件名（工作目录内，建议 .png 后缀）；空 = 自动命名",
			},
		},
		"required": []string{"prompt"},
	}
}

// Mutating 会写工作目录
func (t *ImageGenTool) Mutating() bool { return true }

// Run 执行
func (t *ImageGenTool) Run(ctx context.Context, args map[string]any) (any, error) {
	prompt, _ := args["prompt"].(string)
	filename, _ := args["filename"].(string)
	character := strings.ToLower(strings.TrimSpace(toStr(args["character"])))

	// 角色一致性：带 character=<slug> 时读卡，把卡的固定关键词块确定性拼进提示词。
	// 卡不存在 / 项目没建都明确报错，绝不静默降级成无锁定出图。
	if character != "" {
		card, err := loadCard(t.ws, character)
		if err != nil {
			return nil, err
		}
		prompt = ComposeShotPrompt(prompt, card)
	}

	if err := t.cfg.Ready(); err != nil {
		return nil, err
	}
	imgs, err := t.cfg.Generate(ctx, prompt, 0)
	if err != nil {
		return nil, err
	}

	var files []string
	for i, img := range imgs {
		name := strings.TrimSpace(filename)
		if name == "" {
			name = fmt.Sprintf("gen_image-%s", time.Now().Format("20060102-150405"))
		}
		if i > 0 { // 多张时避免同名覆盖
			ext := filepath.Ext(name)
			name = strings.TrimSuffix(name, ext) + fmt.Sprintf("-%d%s", i+1, ext)
		}
		if !hasImageExt(name) {
			name += ".png"
		}
		out, err := t.ws.Resolve(name)
		if err != nil {
			return nil, fmt.Errorf("文件名越出工作目录：%w", err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return nil, fmt.Errorf("建目录失败：%w", err)
		}
		if err := os.WriteFile(out, img.Bytes, 0o644); err != nil {
			return nil, fmt.Errorf("写文件失败：%w", err)
		}
		files = append(files, out)
	}

	result := map[string]any{
		"files":  files,
		"model":  t.cfg.Model,
		"size":   t.cfg.Size,
		"prompt": prompt,
	}
	if character != "" {
		result["character"] = character
	}
	if len(files) == 1 {
		result["file"] = files[0]
	}
	b, _ := json.Marshal(result)
	return string(b), nil
}

func hasImageExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp":
		return true
	}
	return false
}
