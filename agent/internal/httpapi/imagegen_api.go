package httpapi

import (
	"net/http"
	"strings"

	"baize/internal/config"
)

// registerImageGen 注册文生图通道接口（状态 / 配置）。
//
// 界面怎么用：
//   - GET /api/agent/imggen → 状态 + 配置 + hasApiKey（界面一次拿全）
//   - POST /api/agent/imggen/config → 保存设置（apiKey 传空 = 只改其它字段、保留原来的 key）
//
// 密钥一律不回显，只回 hasApiKey。
func (s *Server) registerImageGen(mux *http.ServeMux) {
	if s.agent == nil {
		return
	}
	a := s.agent

	mux.HandleFunc("GET /api/agent/imggen", s.api(func(w http.ResponseWriter, r *http.Request) {
		cfg := a.Config()
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":   cfg.ImageGen.Enabled,
			"baseUrl":   defaultImageGenBaseURL(cfg.ImageGen.BaseURL),
			"model":     defaultImageGenModel(cfg.ImageGen.Model),
			"size":      cfg.ImageGen.Size,
			"hasApiKey": cfg.ImageGen.APIKey != "",
			"ready":     cfg.ImageGen.Enabled && cfg.ImageGen.APIKey != "",
			"note":      imageGenNote(cfg.ImageGen),
		})
	}))

	mux.HandleFunc("POST /api/agent/imggen/config", s.api(func(w http.ResponseWriter, r *http.Request) {
		cfg := a.Config()
		var patch struct {
			Enabled *bool   `json:"enabled"`
			BaseURL *string `json:"baseUrl"`
			APIKey  *string `json:"apiKey"`
			Model   *string `json:"model"`
			Size    *string `json:"size"`
		}
		if err := decodeBody(r, &patch); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if patch.Enabled != nil {
			cfg.ImageGen.Enabled = *patch.Enabled
		}
		if patch.BaseURL != nil {
			cfg.ImageGen.BaseURL = strings.TrimSpace(*patch.BaseURL)
		}
		if patch.APIKey != nil && strings.TrimSpace(*patch.APIKey) != "" {
			cfg.ImageGen.APIKey = strings.TrimSpace(*patch.APIKey)
		}
		if patch.Model != nil {
			cfg.ImageGen.Model = strings.TrimSpace(*patch.Model)
		}
		if patch.Size != nil {
			cfg.ImageGen.Size = strings.TrimSpace(*patch.Size)
		}
		if cfg.ImageGen.Enabled && cfg.ImageGen.APIKey == "" {
			writeErr(w, http.StatusBadRequest, "要打开文生图通道，得先填 API Key")
			return
		}
		if err := a.SaveConfig(cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
}

func defaultImageGenBaseURL(u string) string {
	if strings.TrimSpace(u) == "" {
		return "https://apihub.agnes-ai.com/v1"
	}
	return strings.TrimSpace(u)
}

func defaultImageGenModel(m string) string {
	if strings.TrimSpace(m) == "" {
		return "pavo-flash"
	}
	return strings.TrimSpace(m)
}

func imageGenNote(cfg config.ImageGen) string {
	if !cfg.Enabled {
		return "文生图通道没启用：模型调用 gen_image 工具时会明确报错，不静默失败"
	}
	if cfg.APIKey == "" {
		return "API Key 还没填：填兼容 OpenAI images 协议的服务商密钥后即可出图"
	}
	return "已就绪：gen_image 可用（漫剧场景图 / 角色立绘 / 封面配图）"
}
