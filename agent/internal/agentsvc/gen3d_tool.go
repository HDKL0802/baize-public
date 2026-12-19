package agentsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"baize/internal/media3d"
	"baize/internal/tools"
)

// Gen3DTool 3D 生成工具（gen3d）：文 → 3D / 图 → 3D，产物 GLB/OBJ/FBX/STL 落在工作目录。
//
// 为什么放 agentsvc 而不是 tools：tools 包不能反向依赖 media3d（媒体包 → config → mcp → tools 会成环），
// 而 tools.Tool 是纯接口（Name/Description/Schema/Run），在 agentsvc 里实现即可。
//
// 白泽「自己造 3D」的闭环：模型判断该出 3D 时调 gen3d，产物是工作目录里的模型文件，
// 桌面可用 Blender 精修、其它端可直接下载。配置走 config.Media3D（设置页「3D 生成通道」小节），
// 没配时工具明确报错并告诉去哪儿配，绝不静默失败或返回空。
type Gen3DTool struct {
	cfg *media3d.Client
	ws  *tools.Workspace
}

// NewGen3DTool 创建 3D 工具。cfg 由调用方从 config.Media3D 现场映射（每次运行重建注册表）。
func NewGen3DTool(cfg *media3d.Client, ws *tools.Workspace) *Gen3DTool {
	return &Gen3DTool{cfg: cfg, ws: ws}
}

// Name 工具名
func (t *Gen3DTool) Name() string { return "gen3d" }

// Description 说明
func (t *Gen3DTool) Description() string {
	return "3D 生成（gen3d）：文生 3D 或图生 3D，产物是工作目录里的模型文件（GLB/OBJ/FBX/STL），" +
		"返回文件路径，桌面可用 Blender 精修、其它端可直接用。适合做道具、场景、吉祥物等立体资产。" +
		"需要先在后端配置里启用 3D 生成通道并填好 Hyper3D API Key；没配会明确报错。"
}

// Schema 参数说明
func (t *Gen3DTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"prompt": map[string]any{
				"type": "string",
				"description": "文生 3D 的提示词（中英文都行，写清主体、风格、用途）；图生 3D 时可留空",
			},
			"images": map[string]any{
				"type": "array",
				"items": map[string]any{ "type": "string" },
				"description": "图生 3D：工作目录内的图片路径数组（最多 5 张），传了它就走图生 3D",
			},
			"tier": map[string]any{
				"type": "string",
				"description": "可选档位（Gen-2 / Gen-2.5-Low / Gen-2.5-Medium）；空 = 用配置里的默认档",
			},
			"format": map[string]any{
				"type": "string",
				"description": "可选产物格式（glb / obj / fbx / stl）；空 = 用配置里的默认",
			},
			"filename": map[string]any{
				"type": "string",
				"description": "可选输出文件名（工作目录内，建议带后缀）；空 = 自动命名",
			},
		},
		"required": []string{},
	}
}

// Mutating 会写工作目录
func (t *Gen3DTool) Mutating() bool { return true }

// Run 执行
func (t *Gen3DTool) Run(ctx context.Context, args map[string]any) (any, error) {
	prompt, _ := args["prompt"].(string)
	imgPaths, _ := args["images"].([]any)
	tier, _ := args["tier"].(string)
	format, _ := args["format"].(string)
	filename, _ := args["filename"].(string)

	if strings.TrimSpace(prompt) == "" && len(imgPaths) == 0 {
		return nil, fmt.Errorf("gen3d：prompt 与 images 至少要有一个（文生 3D 或图生 3D）")
	}
	if len(imgPaths) > 5 {
		return nil, fmt.Errorf("gen3d：图片最多 5 张，给了 %d 张", len(imgPaths))
	}

	// 图生 3D：读工作目录里的图片字节（越界检查走 Resolve）
	var images [][]byte
	var imageNames []string
	for _, p := range imgPaths {
		s, ok := p.(string)
		if !ok {
			continue
		}
		abs, err := t.ws.Resolve(s)
		if err != nil {
			return nil, fmt.Errorf("图片路径不可用：%w", err)
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, fmt.Errorf("读图片失败（%s）：%w", abs, err)
		}
		images = append(images, data)
		imageNames = append(imageNames, filepath.Base(abs))
	}
	if strings.TrimSpace(prompt) == "" && len(images) == 0 {
		return nil, fmt.Errorf("gen3d：images 里一个都读不到（检查路径是否在工作目录内）")
	}

	// 档位/格式覆盖（只在本轮显式给时生效）
	c := t.cfg
	if strings.TrimSpace(tier) != "" {
		c.Tier = tier
	}
	if strings.TrimSpace(format) != "" {
		c.Format = format
	}

	if err := c.Ready(); err != nil {
		return nil, err
	}

	res, err := c.Generate(ctx, prompt, images, imageNames)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(filename)
	if name == "" {
		name = fmt.Sprintf("gen3d-%s.%s", time.Now().Format("20060102-150405"), c.Format)
	}
	if !strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(c.Format)) {
		name += "." + c.Format
	}
	out, err := t.ws.Resolve(name)
	if err != nil {
		return nil, fmt.Errorf("文件名越出工作目录：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, fmt.Errorf("建目录失败：%w", err)
	}
	if err := os.WriteFile(out, res.Bytes, 0o644); err != nil {
		return nil, fmt.Errorf("写文件失败：%w", err)
	}

	result := map[string]any{
		"file":    out,
		"bytes":   len(res.Bytes),
		"format":  c.Format,
		"tier":    c.Tier,
		"uuid":    res.UUID,
	}
	b, _ := json.Marshal(result)
	return string(b), nil
}
