package httpapi

import (
	"net/http"
	"strings"

	"baize/internal/config"
)

// registerVideoGen 注册图生视频通道接口（状态 / 配置）。密钥一律不回显，只回 hasApiKey。
func (s *Server) registerVideoGen(mux *http.ServeMux) {
	if s.agent == nil {
		return
	}
	a := s.agent

	mux.HandleFunc("GET /api/agent/videogen", s.api(func(w http.ResponseWriter, r *http.Request) {
		cfg := a.Config().VideoGen
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":     cfg.Enabled,
			"baseUrl":     defaultVideoGenBaseURL(cfg.BaseURL),
			"model":       defaultVideoGenModel(cfg.Model),
			"seconds":     defaultVideoGenSeconds(cfg.Seconds),
			"size":        defaultVideoGenSize(cfg.Size),
			"aspectRatio": defaultVideoGenAspect(cfg.AspectRatio),
			"uploadUrl":   cfg.UploadURL,
			"hasApiKey":   cfg.APIKey != "",
			"ready":       cfg.Enabled && cfg.APIKey != "",
			"note":        videoGenNote(cfg),
		})
	}))

	mux.HandleFunc("POST /api/agent/videogen/config", s.api(func(w http.ResponseWriter, r *http.Request) {
		cfg := a.Config()
		var patch struct {
			Enabled     *bool   `json:"enabled"`
			BaseURL     *string `json:"baseUrl"`
			APIKey      *string `json:"apiKey"`
			Model       *string `json:"model"`
			Seconds     *int    `json:"seconds"`
			Size        *string `json:"size"`
			AspectRatio *string `json:"aspectRatio"`
			UploadURL   *string `json:"uploadUrl"`
		}
		if err := decodeBody(r, &patch); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if patch.Enabled != nil {
			cfg.VideoGen.Enabled = *patch.Enabled
		}
		if patch.BaseURL != nil {
			cfg.VideoGen.BaseURL = strings.TrimSpace(*patch.BaseURL)
		}
		if patch.APIKey != nil && strings.TrimSpace(*patch.APIKey) != "" {
			cfg.VideoGen.APIKey = strings.TrimSpace(*patch.APIKey)
		}
		if patch.Model != nil {
			cfg.VideoGen.Model = strings.TrimSpace(*patch.Model)
		}
		if patch.Seconds != nil {
			if *patch.Seconds < 4 || *patch.Seconds > 12 {
				writeErr(w, http.StatusBadRequest, "视频秒数要在 4-12 之间")
				return
			}
			cfg.VideoGen.Seconds = *patch.Seconds
		}
		if patch.Size != nil {
			cfg.VideoGen.Size = strings.TrimSpace(*patch.Size)
		}
		if patch.AspectRatio != nil {
			cfg.VideoGen.AspectRatio = strings.TrimSpace(*patch.AspectRatio)
		}
		if patch.UploadURL != nil {
			cfg.VideoGen.UploadURL = strings.TrimSpace(*patch.UploadURL)
		}
		if cfg.VideoGen.Enabled && cfg.VideoGen.APIKey == "" {
			writeErr(w, http.StatusBadRequest, "要打开图生视频通道，得先填 API Key")
			return
		}
		if err := a.SaveConfig(cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
}

func defaultVideoGenBaseURL(u string) string {
	if strings.TrimSpace(u) == "" { return "https://apihub.agnes-ai.com/v1" }
	return strings.TrimSpace(u)
}
func defaultVideoGenModel(m string) string {
	if strings.TrimSpace(m) == "" { return "agnes-video-2.5-flash" }
	return strings.TrimSpace(m)
}
func defaultVideoGenSeconds(n int) int {
	if n < 4 || n > 12 { return 5 }
	return n
}
func defaultVideoGenSize(s string) string {
	if strings.TrimSpace(s) == "" { return "720P" }
	return strings.TrimSpace(s)
}
func defaultVideoGenAspect(s string) string {
	if strings.TrimSpace(s) == "" { return "9:16" }
	return strings.TrimSpace(s)
}
func videoGenNote(cfg config.VideoGen) string {
	if !cfg.Enabled {
		return "图生视频通道没启用：image_to_video 会明确报错，不静默失败"
	}
	if cfg.APIKey == "" {
		return "API Key 还没填：填 Agnes Video 兼容密钥后即可出视频"
	}
	if cfg.UploadURL == "" {
		return "已就绪（文生视频可用）：本地首帧图需配 uploadUrl 或改传公网 imageUrl"
	}
	return "已就绪：image_to_video 可用（本地关键帧自动上传后出镜头视频）"
}
