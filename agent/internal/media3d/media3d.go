package media3d

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"baize/internal/config"
)

// Rodin Gen-2 API 客户端（文/图 → 3D）。三个端点：
//   POST /api/v2/rodin     提交（multipart：tier 必填，prompt 或 images 二选一）
//   POST /api/v2/status   轮询（JSON：{"subscription_key":...} → jobs[].status）
//   POST /api/v2/download  取下载链接（JSON：{"task_uuid":...} → {list:[{url}]}）
//
// 轮询纪律（照官方 Quick Start）：首次等 ≥5s；429 退避；任一 job Failed 立即失败；
// 全部 job Done 才允许下载。密钥从 config 读，不落日志。
type Client struct {
	APIKey     string
	BaseURL    string
	Tier       string
	Quality    string
	Material   string
	Format     string
	TimeoutSec int
	HTTP       *http.Client
}

// FromConfig 把配置映射成客户端（调用方每次运行重建，配置改了立刻生效）。
func FromConfig(cfg config.Media3D) *Client {
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		base = "https://api.hyper3d.com"
	}
	tier := strings.TrimSpace(cfg.Tier)
	if tier == "" {
		tier = "Gen-2"
	}
	quality := strings.TrimSpace(cfg.Quality)
	if quality == "" {
		quality = "medium"
	}
	material := strings.TrimSpace(cfg.Material)
	if material == "" {
		material = "PBR"
	}
	format := strings.TrimSpace(cfg.Format)
	if format == "" {
		format = "glb"
	}
	timeout := cfg.TimeoutSec
	if timeout <= 0 {
		timeout = 1200
	}
	return &Client{
		APIKey:     cfg.APIKey,
		BaseURL:    strings.TrimRight(base, "/"),
		Tier:       tier,
		Quality:    quality,
		Material:   material,
		Format:     format,
		TimeoutSec: timeout,
		HTTP:       &http.Client{Timeout: 30 * time.Second},
	}
}

// Ready 配置自检：没 key 直接报去哪儿配，不静默。
func (c *Client) Ready() error {
	if c.APIKey == "" {
		return fmt.Errorf("还没配 Hyper3D API Key。到设置页「3D 生成通道」小节填控制台申请的 Bearer token 后重试")
	}
	return nil
}

// Submit 提交生成任务。prompt 与 images 至少给一个（文生 3D / 图生 3D）。
// images 是已读入内存的图片字节（调用方负责从工作目录读）。
func (c *Client) Submit(ctx context.Context, prompt string, images [][]byte, imageNames []string) (*SubmitResult, error) {
	if strings.TrimSpace(prompt) == "" && len(images) == 0 {
		return nil, fmt.Errorf("gen3d：prompt 与 images 至少要有一个（文生 3D 或图生 3D）")
	}
	if len(images) > 5 {
		return nil, fmt.Errorf("gen3d：图片最多 5 张，给了 %d 张", len(images))
	}
	buf := &bytes.Buffer{}
	mw := multipart.NewWriter(buf)
	// tier/prompt/quality/material/geometry_file_format 是普通文本字段（不是文件字段，
	// 用 CreateFormFile 会被 API 拒：Unexpected multipart file field tier）
	writeField := func(key, val string) error {
		return mw.WriteField(key, val)
	}
	// tier 必填（省略会回退 Regular 生成旧模型）
	if err := writeField("tier", c.Tier); err != nil {
		return nil, err
	}
	if strings.TrimSpace(prompt) != "" {
		if err := writeField("prompt", prompt); err != nil {
			return nil, err
		}
	}
	for i, img := range images {
		name := fmt.Sprintf("image%d.png", i+1)
		if i < len(imageNames) && strings.TrimSpace(imageNames[i]) != "" {
			name = imageNames[i]
		}
		w, err := mw.CreateFormFile("images", name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(img); err != nil {
			return nil, err
		}
	}
	if err := writeField("geometry_file_format", c.Format); err != nil {
		return nil, err
	}
	if err := writeField("material", c.Material); err != nil {
		return nil, err
	}
	if err := writeField("quality", c.Quality); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v2/rodin", buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("提交任务网络失败：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("提交任务被拒（HTTP %d）：%s", resp.StatusCode, truncate(string(body), 400))
	}
	var out SubmitResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("提交响应解析失败：%w；原始响应：%s", err, truncate(string(body), 400))
	}
	if strings.TrimSpace(out.Error) != "" {
		return nil, fmt.Errorf("提交任务失败：%s（%s）", out.Error, out.Message)
	}
	if out.UUID == "" {
		return nil, fmt.Errorf("提交响应缺 uuid（HTTP %d）：%s", resp.StatusCode, truncate(string(body), 400))
	}
	return &out, nil
}

// SubmitResult 提交响应：顶层 uuid 用于下载，jobs.subscription_key 用于查状态。
type SubmitResult struct {
	UUID    string `json:"uuid"`
	Message string `json:"message"`
	Error   string `json:"error"`
	Jobs    []struct {
		SubscriptionKey string `json:"subscription_key"`
		Status          string `json:"status"`
	} `json:"jobs"`
}

// SubscriptionKey 取 jobs 里的 subscription_key（轮询用）。
func (r *SubmitResult) SubscriptionKey() string {
	for _, j := range r.Jobs {
		if strings.TrimSpace(j.SubscriptionKey) != "" {
			return j.SubscriptionKey
		}
	}
	return ""
}

// Status 单查一次状态。返回 (全部Done, 各 job 状态摘要, err)。
func (c *Client) Status(ctx context.Context, subscriptionKey string) (bool, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v2/status",
		strings.NewReader(fmt.Sprintf(`{"subscription_key":%q}`, subscriptionKey)))
	if err != nil {
		return false, "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return false, "", fmt.Errorf("查状态网络失败：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusTooManyRequests {
		return false, "", fmt.Errorf("查状态被限流（429），稍后再试")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, "", fmt.Errorf("查状态被拒（HTTP %d）：%s", resp.StatusCode, truncate(string(body), 300))
	}
	var out struct {
		Error string `json:"error"`
		Jobs  []struct {
			Status string `json:"status"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return false, "", fmt.Errorf("状态响应解析失败：%w；原始：%s", err, truncate(string(body), 300))
	}
	if strings.TrimSpace(out.Error) != "" {
		return false, "", fmt.Errorf("查状态失败：%s", out.Error)
	}
	if len(out.Jobs) == 0 {
		return false, "", fmt.Errorf("状态响应没有 jobs：%s", truncate(string(body), 300))
	}
	allDone := true
	failed := false
	parts := make([]string, 0, len(out.Jobs))
	for _, j := range out.Jobs {
		st := strings.ToUpper(strings.TrimSpace(j.Status))
		parts = append(parts, st)
		if st != "DONE" {
			allDone = false
		}
		if st == "FAILED" || st == "FAILURE" {
			failed = true
		}
	}
	summary := strings.Join(parts, " / ")
	if failed {
		return false, summary, fmt.Errorf("生成任务有 job 失败（%s）", summary)
	}
	return allDone, summary, nil
}

// DownloadFile 下载清单里的一个文件（带签名 URL）。
type DownloadFile struct {
	URL      string `json:"url"`
	Name     string `json:"name"`
	FileType string `json:"file_type"`
}

// DownloadResult 下载响应：list 里的每个文件带一个签名 URL。
type DownloadResult struct {
	List []DownloadFile `json:"list"`
}

// Download 取下载链接（全部 job Done 后才能调）。
func (c *Client) Download(ctx context.Context, taskUUID string) (*DownloadResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v2/download",
		strings.NewReader(fmt.Sprintf(`{"task_uuid":%q}`, taskUUID)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("取下载链接网络失败：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("取下载链接被拒（HTTP %d）：%s", resp.StatusCode, truncate(string(body), 300))
	}
	var out DownloadResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("下载响应解析失败：%w；原始：%s", err, truncate(string(body), 300))
	}
	if len(out.List) == 0 {
		return nil, fmt.Errorf("下载响应 list 为空：%s", truncate(string(body), 300))
	}
	return &out, nil
}

// FetchFile 按签名 URL 下载一个文件字节。
func (c *Client) FetchFile(ctx context.Context, fileURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载文件网络失败：%w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读下载内容失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("下载文件被拒（HTTP %d）", resp.StatusCode)
	}
	return body, nil
}

// Generate 全流程：提交 → 轮询 → 下载主文件（format 匹配的那个）。
// 轮询节奏：首查前等 5s，之后每 10s 一次；总时长上限 TimeoutSec（默认 20 分钟）。
func (c *Client) Generate(ctx context.Context, prompt string, images [][]byte, imageNames []string) (*GenerateResult, error) {
	sub, err := c.Submit(ctx, prompt, images, imageNames)
	if err != nil {
		return nil, err
	}
	sk := sub.SubscriptionKey()
	if sk == "" {
		return nil, fmt.Errorf("提交响应缺 jobs.subscription_key，无法轮询（uuid=%s）", truncate(sub.UUID, 64))
	}

	deadline := time.Now().Add(time.Duration(c.TimeoutSec) * time.Second)
	// 官方纪律：首次查状态前至少等 5 秒
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
	}
	for {
		done, summary, err := c.Status(ctx, sk)
		if err != nil {
			return nil, err
		}
		if done {
			break
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("轮询超时（%ds）任务仍未完成，当前状态：%s", c.TimeoutSec, summary)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Second):
		}
	}

	dl, err := c.Download(ctx, sub.UUID)
	if err != nil {
		return nil, err
	}

	// 主文件 = 与配置 format 同后缀的那个；找不到就取第一个
	var picked *DownloadFile
	for i := range dl.List {
		if strings.HasSuffix(strings.ToLower(dl.List[i].URL), "."+strings.ToLower(c.Format)) {
			picked = &dl.List[i]
			break
		}
	}
	if picked == nil {
		picked = &dl.List[0]
	}
	bytes, err := c.FetchFile(ctx, picked.URL)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(picked.Name)
	if name == "" {
		name = baseName(picked.URL)
	}
	return &GenerateResult{
		UUID:   sub.UUID,
		Format: c.Format,
		Bytes:  bytes,
		Name:   name,
		All:    dl.List,
	}, nil
}

// GenerateResult 全流程产物。
type GenerateResult struct {
	UUID   string
	Format string
	Bytes  []byte
	Name   string
	All    []DownloadFile
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func baseName(u string) string {
	if i := strings.LastIndex(u, "/"); i >= 0 {
		return u[i+1:]
	}
	return u
}
