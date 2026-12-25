package videogen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"net/http"
	"net/url"
	"strings"
	"time"

	"baize/internal/config"
)

// 图生视频 / 文生视频客户端。
//
// 协议：Agnes Video 2.5 系列（POST {base}/videos 创建异步任务 + GET {base}/agnesapi 轮询，
// 也兼容 OpenAI Videos 的 GET {base}/videos/{id}）；默认 agnes-video-2.5-flash 限时免费。
// 关键约束：keyframe 的 first_frame 必须是公网 URL，不接受本地路径或 base64。
// 本地首帧图只有通过 UploadURL 上传成功才可用；没配上传端点就明确报错，不静默降级。
type Client struct {
	APIKey          string
	BaseURL         string
	Model           string
	Seconds         int
	Size            string
	AspectRatio     string
	UploadURL       string
	Timeout         time.Duration
	PollInterval    time.Duration
	HTTP            *http.Client
}

// FromConfig 把配置映射成客户端（调用方每次运行重建，配置改了立刻生效）。
func FromConfig(cfg config.VideoGen) *Client {
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		base = "https://apihub.agnes-ai.com/v1"
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = "agnes-video-2.5-flash"
	}
	seconds := cfg.Seconds
	if seconds < 4 || seconds > 12 {
		seconds = 5
	}
	size := strings.TrimSpace(cfg.Size)
	if size == "" {
		size = "720P"
	}
	ratio := strings.TrimSpace(cfg.AspectRatio)
	if ratio == "" {
		ratio = "9:16"
	}
	timeout := cfg.TimeoutSec
	if timeout <= 0 {
		timeout = 600
	}
	poll := cfg.PollIntervalSec
	if poll <= 0 {
		poll = 2
	}
	return &Client{
		APIKey: cfg.APIKey, BaseURL: strings.TrimRight(base, "/"), Model: model,
		Seconds: seconds, Size: size, AspectRatio: ratio,
		UploadURL: strings.TrimSpace(cfg.UploadURL),
		Timeout: time.Duration(timeout) * time.Second,
		PollInterval: time.Duration(poll) * time.Second,
		HTTP: &http.Client{Timeout: 120 * time.Second},
	}
}

// Ready 配置自检：没 key 直接报去哪儿配。
func (c *Client) Ready() error {
	if c.APIKey == "" {
		return fmt.Errorf("还没配图生视频 API Key。到设置页「图生视频通道」小节填 API Key 后重试")
	}
	return nil
}

// Request 一次视频生成请求。
type Request struct {
	Prompt      string // 动作 / 镜头描述
	FirstFrame  string // 本地首帧图路径（工作目录内）
	LastFrame   string // 本地尾帧图路径（可选）
	ImageURL    string // 公网首帧图 URL（与 FirstFrame 二选一）
	AspectRatio string // 覆盖默认画幅，如 9:16 / 16:9
	Seconds     int    // 覆盖默认秒数（4-12）
	Model       string // 覆盖默认模型
}

// Result 生成结果。
type Result struct {
	URL      string
	Bytes    []byte
	VideoID  string
	Model    string
	Mode     string
	Duration int
}

// Generate 创建异步视频任务并轮询直到完成，完成后下载成片字节。
func (c *Client) Generate(ctx context.Context, req Request) (*Result, error) {
	if err := c.Ready(); err != nil {
		return nil, err
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return nil, fmt.Errorf("image_to_video：prompt 不能为空")
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = c.Model
	}
	seconds := req.Seconds
	if seconds <= 0 {
		seconds = c.Seconds
	}
	if seconds < 4 || seconds > 12 {
		return nil, fmt.Errorf("image_to_video：seconds 要在 4-12 之间，收到 %d", seconds)
	}
	ratio := strings.TrimSpace(req.AspectRatio)
	if ratio == "" {
		ratio = c.AspectRatio
	}

	mode := "text"
	body := map[string]any{
		"model": model, "prompt": prompt, "mode": mode,
		"seconds": fmt.Sprintf("%d", seconds), "size": c.Size, "aspect_ratio": ratio, "n": 1,
	}
	firstURL := strings.TrimSpace(req.ImageURL)
	lastURL := ""
	if firstURL != "" || req.FirstFrame != "" || req.LastFrame != "" {
		mode = "keyframe"
		body["mode"] = mode
		if firstURL == "" && req.FirstFrame != "" {
			u, err := c.UploadFirstFrame(ctx, req.FirstFrame)
			if err != nil {
				return nil, err
			}
			firstURL = u
		}
		if firstURL != "" {
			body["first_frame"] = firstURL
		}
		if req.LastFrame != "" {
			if lastURL == "" {
				u, err := c.UploadFirstFrame(ctx, req.LastFrame)
				if err != nil {
					return nil, err
				}
				lastURL = u
			}
			body["last_frame"] = lastURL
		}
	}
	if strings.HasPrefix(firstURL, "data:") {
		return nil, fmt.Errorf("image_to_video：首帧必须是公网可访问 URL，不接受 data: 或本机地址")
	}

	buf, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/videos", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("图生视频请求失败：%w", err)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("图生视频端点返回 %d：%s", resp.StatusCode, truncate(string(raw), 300))
	}
	var created struct {
		ID      string `json:"id"`
		TaskID  string `json:"task_id"`
		VideoID string `json:"video_id"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		return nil, fmt.Errorf("图生视频响应解析失败：%w（原文：%s）", err, truncate(string(raw), 200))
	}
	videoID := created.VideoID
	if videoID == "" {
		videoID = created.TaskID
	}
	if videoID == "" {
		videoID = created.ID
	}
	if videoID == "" {
		return nil, fmt.Errorf("图生视频响应没有 video_id / task_id / id（原文：%s）", truncate(string(raw), 200))
	}
	if created.Status == "completed" {
		var done struct { URL string `json:"url"` }
		_ = json.Unmarshal(raw, &done)
		if done.URL != "" {
			b, err := c.Fetch(ctx, done.URL)
			if err != nil {
				return nil, err
			}
			return &Result{URL: done.URL, Bytes: b, VideoID: videoID, Model: model, Mode: mode, Duration: seconds}, nil
		}
	}

	// 轮询：Agnes 2.5 用 /agnesapi?video_id=...&model_name=...；兼容端点兜底 GET /videos/{id}。
	queryURL := c.BaseURL + "/agnesapi?video_id=" + url.QueryEscape(videoID) + "&model_name=" + url.QueryEscape(model)
	fallbackURL := c.BaseURL + "/videos/" + url.QueryEscape(videoID)
	deadline := time.Now().Add(c.Timeout)
	for {
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("图生视频任务 %s 超时（%s 内没完成）", videoID, c.Timeout)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.PollInterval):
		}
		pollRaw, status, err := c.poll(ctx, queryURL, fallbackURL)
		if err != nil {
			return nil, err
		}
		var st struct {
			Status string `json:"status"`
			URL    string `json:"url"`
			Error  any    `json:"error"`
			TaskResult struct {
				Videos []struct { URL string `json:"url"` } `json:"videos"`
			} `json:"task_result"`
		}
		if err := json.Unmarshal(pollRaw, &st); err != nil {
			return nil, fmt.Errorf("图生视频轮询解析失败：%w（原文：%s）", err, truncate(string(pollRaw), 200))
		}
		switch strings.ToLower(st.Status) {
		case "completed", "succeeded", "success":
			videoURL := st.URL
			if videoURL == "" && len(st.TaskResult.Videos) > 0 {
				videoURL = st.TaskResult.Videos[0].URL
			}
			if videoURL == "" {
				return nil, fmt.Errorf("图生视频任务 %s 完成但没给 url", videoID)
			}
			b, err := c.Fetch(ctx, videoURL)
			if err != nil {
				return nil, err
			}
			return &Result{URL: videoURL, Bytes: b, VideoID: videoID, Model: model, Mode: mode, Duration: seconds}, nil
		case "failed", "error", "cancelled":
			return nil, fmt.Errorf("图生视频任务 %s 失败：%s", videoID, truncate(fmt.Sprint(st.Error), 300))
		}
		_ = status
	}
}

// poll 先试 Agnes /agnesapi，404/405 时回退 OpenAI /videos/{id}。
func (c *Client) poll(ctx context.Context, primary, fallback string) ([]byte, int, error) {
	fetch := func(u string) ([]byte, int, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, 0, err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		return raw, resp.StatusCode, nil
	}
	raw, code, err := fetch(primary)
	if err == nil && code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		if code >= 400 {
			return nil, code, fmt.Errorf("图生视频轮询返回 %d：%s", code, truncate(string(raw), 200))
		}
		return raw, code, nil
	}
	raw2, code2, err2 := fetch(fallback)
	if err2 != nil {
		if err != nil {
			return nil, 0, err
		}
		return nil, 0, err2
	}
	if code2 >= 400 {
		return nil, code2, fmt.Errorf("图生视频轮询返回 %d：%s", code2, truncate(string(raw2), 200))
	}
	return raw2, code2, nil
}

// UploadFirstFrame 把本地首帧图 POST 到配置的上传端点，换取公网 URL。
// 没配 UploadURL 时明确报错并告诉去哪儿配，绝不明着传本地路径给视频供应商。
func (c *Client) UploadFirstFrame(ctx context.Context, path string) (string, error) {
	if c.UploadURL == "" {
		return "", fmt.Errorf("首帧图是本地文件，但还没配图片上传端点：到设置页「图生视频通道」填上传 URL（POST multipart file → {url}），或改传公网 imageUrl")
	}
	if !strings.HasPrefix(c.UploadURL, "https://") && !strings.HasPrefix(c.UploadURL, "http://") {
		return "", fmt.Errorf("图片上传端点必须是 http(s) URL，收到：%s", c.UploadURL)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读首帧图失败：%w", err)
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.UploadURL, &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("上传首帧图失败：%w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("上传首帧图返回 %d：%s", resp.StatusCode, truncate(string(raw), 200))
	}
	var parsed struct {
		URL  string `json:"url"`
		Data struct { URL string `json:"url"` } `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("上传首帧图响应解析失败：%w（原文：%s）", err, truncate(string(raw), 200))
	}
	u := parsed.URL
	if u == "" {
		u = parsed.Data.URL
	}
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return "", fmt.Errorf("上传首帧图没返回公网 URL（原文：%s）", truncate(string(raw), 200))
	}
	return u, nil
}

// Fetch 下载生成的视频（上限 256MiB）。
func (c *Client) Fetch(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载生成视频失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载生成视频返回 %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<20))
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
