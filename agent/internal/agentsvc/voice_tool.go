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
	"baize/internal/voice"
)

// VoiceTool 语音工具（tts）：把文字合成成语音 WAV，保存到工作目录。
//
// 为什么放 agentsvc 而不是 tools：tools 包不能反向依赖 voice（voice → config → mcp → tools 会成环），
// 而 tools.Tool 是纯接口（Name/Description/Schema/Run），在 agentsvc 里实现即可。
//
// 白泽「自己说话」的闭环：模型判断该朗读/播报时调用 tts，产物是工作目录里的 wav 文件，
// 桌面壳/手机壳可直接播。配置走 config.Voice（设置页「语音通道」小节），
// 没配时工具明确报错并告诉去哪儿配，绝不静默失败或返回空。
type VoiceTool struct {
	cfg voice.Config
	ws  *tools.Workspace
}

// NewVoiceTool 创建语音工具。cfg 由调用方从 config.Voice 现场映射（每次运行重建注册表，配置改了立刻生效）。
func NewVoiceTool(cfg voice.Config, ws *tools.Workspace) *VoiceTool {
	return &VoiceTool{cfg: cfg, ws: ws}
}

// Name 工具名
func (t *VoiceTool) Name() string { return "tts" }

// Description 说明
func (t *VoiceTool) Description() string {
	return "语音合成（tts）：把一段文字念成语音，保存为工作目录里的 WAV 文件，" +
		"返回文件路径，桌面壳/手机壳可直接播放。适合朗读长回复、播报结论。" +
		"需要先在后端配置里启用语音通道并填好 API Key / 模型；没配会明确报错。"
}

// Schema 参数说明
func (t *VoiceTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"text": map[string]any{
				"type": "string",
				"description": "要念的文字（中文/英文都行，超长会自动分段合成再拼接）",
			},
			"voice": map[string]any{
				"type": "string",
				"description": "可选音色 ID（dashscope 如 longxiaochun，openai 如 alloy）；空 = 用配置里的默认音色",
			},
			"filename": map[string]any{
				"type": "string",
				"description": "可选输出文件名（工作目录内，建议 .wav 后缀）；空 = 自动命名 tts-时间戳.wav",
			},
		},
		"required": []string{"text"},
	}
}

// Mutating 会写工作目录
func (t *VoiceTool) Mutating() bool { return true }

// Run 执行
func (t *VoiceTool) Run(ctx context.Context, args map[string]any) (any, error) {
	text, _ := args["text"].(string)
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("tts：text 是空的")
	}
	voiceOverride, _ := args["voice"].(string)
	filename, _ := args["filename"].(string)

	if err := t.cfg.TTSReady(); err != nil {
		return nil, fmt.Errorf("语音通道不可用：%w。到设置页「语音通道」小节填 API Key 与合成模型后重试", err)
	}

	sp, err := voice.Synthesize(ctx, t.cfg, text, voiceOverride)
	if err != nil {
		return nil, fmt.Errorf("合成失败：%w", err)
	}

	name := strings.TrimSpace(filename)
	if name == "" {
		name = fmt.Sprintf("tts-%s.wav", time.Now().Format("20060102-150405"))
	}
	if !strings.HasSuffix(strings.ToLower(name), ".wav") {
		name += ".wav"
	}
	// 只在工作目录内落盘：走 Workspace.Resolve 做越界检查
	out, err := t.ws.Resolve(name)
	if err != nil {
		return nil, fmt.Errorf("文件名越出工作目录：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, fmt.Errorf("建目录失败：%w", err)
	}
	if err := os.WriteFile(out, sp.Audio, 0o644); err != nil {
		return nil, fmt.Errorf("写文件失败：%w", err)
	}

	res := map[string]any{
		"file":     out,
		"bytes":    len(sp.Audio),
		"protocol": sp.Protocol,
		"model":    sp.Model,
		"voice":    sp.Voice,
		"seconds":  len(sp.Audio) / 32000, // 16k 单声道 ≈ 32KB/s，只作量级参考
	}
	b, _ := json.Marshal(res)
	return string(b), nil
}
