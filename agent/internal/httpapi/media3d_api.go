package httpapi

import (
	"net/http"
	"strings"

	"baize/internal/config"
)

// registerMedia3D 注册 3D 生成通道接口（状态 / 配置）。
//
// 手机端怎么用：
//   - GET /api/agent/media3d → 状态 + 配置 + hasApiKey（界面一次拿全）
//   - POST /api/agent/media3d/config → 保存设置（apiKey 传空 = 只改其它字段、保留原来的 key）
//
// 密钥一律不回显，只回 hasApiKey。
func (s *Server) registerMedia3D(mux *http.ServeMux) {
	if s.agent == nil {
		return
	}
	a := s.agent

	mux.HandleFunc("GET /api/agent/media3d", s.api(func(w http.ResponseWriter, r *http.Request) {
		cfg := a.Config()
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": cfg.Media3D.Enabled,
			"baseUrl": defaultMedia3DBaseURL(cfg.Media3D.BaseURL),
			"tier":    cfg.Media3D.Tier,
			"quality": cfg.Media3D.Quality,
			"material": cfg.Media3D.Material,
			"format":  cfg.Media3D.Format,
			"hasApiKey": cfg.Media3D.APIKey != "",
			"ready": cfg.Media3D.Enabled && cfg.Media3D.APIKey != "",
			"note": media3dNote(cfg.Media3D),
		})
	}))

	mux.HandleFunc("POST /api/agent/media3d/config", s.api(func(w http.ResponseWriter, r *http.Request) {
		cfg := a.Config()
		var patch struct {
			Enabled   *bool   `json:"enabled"`
			BaseURL   *string `json:"baseUrl"`
			APIKey    *string `json:"apiKey"`
			Tier      *string `json:"tier"`
			Quality   *string `json:"quality"`
			Material  *string `json:"material"`
			Format    *string `json:"format"`
		}
		if err := decodeBody(r, &patch); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if patch.Enabled != nil {
			cfg.Media3D.Enabled = *patch.Enabled
		}
		if patch.BaseURL != nil {
			cfg.Media3D.BaseURL = strings.TrimSpace(*patch.BaseURL)
		}
		if patch.APIKey != nil && strings.TrimSpace(*patch.APIKey) != "" {
			cfg.Media3D.APIKey = strings.TrimSpace(*patch.APIKey)
		}
		if patch.Tier != nil {
			cfg.Media3D.Tier = strings.TrimSpace(*patch.Tier)
		}
		if patch.Quality != nil {
			cfg.Media3D.Quality = strings.TrimSpace(*patch.Quality)
		}
		if patch.Material != nil {
			cfg.Media3D.Material = strings.TrimSpace(*patch.Material)
		}
		if patch.Format != nil {
			cfg.Media3D.Format = strings.TrimSpace(*patch.Format)
		}
		if cfg.Media3D.Enabled && cfg.Media3D.APIKey == "" {
			writeErr(w, http.StatusBadRequest, "要打开 3D 生成，得先填 Hyper3D API Key")
			return
		}
		if err := a.SaveConfig(cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
}

func defaultMedia3DBaseURL(u string) string {
	if strings.TrimSpace(u) == "" {
		return "https://api.hyper3d.com"
	}
	return strings.TrimSpace(u)
}

func media3dNote(cfg config.Media3D) string {
	if !cfg.Enabled {
		return "3D 生成通道没启用：模型调用 gen3d 工具时会明确报错，不静默失败"
	}
	if cfg.APIKey == "" {
		return "API Key 还没填：到 Hyper3D 控制台申请 Bearer token 后填进来"
	}
	return "已就绪：文生 3D / 图生 3D 都能用（Gen-2 档约 0.5 积分一次）"
}
