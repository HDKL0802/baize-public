package imggen

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"baize/internal/config"
)

// 文生图客户端（OpenAI images 兼容协议：POST {base}/images/generations）。
//
// 为什么是 OpenAI 兼容协议：国内主流图像端点（Agnes / 硅基流动 / 百炼兼容层 / PAVO 等）
// 大多提供 /v1/images/generations 兼容入口，协议统一成一家，BaseURL + 模型名可配，
// 哪家兼容填哪家，不锁死某个供应商。响应两种形态都认：
//
//	{"data":[{"b64_json":"..."}]}   直接给字节
//	{"data":[{"url":"https://..."}]} 给下载链接（再 Fetch 一次）
//
// 同步接口（一般几秒到几十秒返回），不需要 gen3d 那套轮询。密钥从 config 读，不落日志。
type Client struct {
	APIKey  string
	BaseURL string
	Model   string
	Size    string
	N       int
	Timeout int
	HTTP    *http.Client
}

// FromConfig 把配置映射成客户端（调用方每次运行重建，配置改了立刻生效）。
func FromConfig(cfg config.ImageGen) *Client {
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		base = "https://apihub.agnes-ai.com/v1"
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = "pavo-flash"
	}
	size := strings.TrimSpace(cfg.Size)
	if size == "" {
		size = "1024x1024"
	}
	n := cfg.N
	if n <= 0 {
		n = 1
	}
	timeout := cfg.TimeoutSec
	if timeout <= 0 {
		timeout = 180
	}
	return &Client{
		APIKey:  cfg.APIKey,
		BaseURL: strings.TrimRight(base, "/"),
		Model:   model,
		Size:    size,
		N:       n,
		Timeout: timeout,
		HTTP:    &http.Client{Timeout: time.Duration(timeout) * time.Second},
	}
}

// Ready 配置自检：没 key 直接报去哪儿配，不静默。
func (c *Client) Ready() error {
	if c.APIKey == "" {
		return fmt.Errorf("还没配文生图 API Key。到设置页「文生图通道」小节填 API Key 后重试")
	}
	return nil
}

// Image 生成出来的一张图。Bytes 是图片字节（b64 解码或从 URL 下载得到）。
type Image struct {
	Bytes  []byte
	URL    string
	B64Len int
}

// Generate 文生图：prompt 必填，返回一张或多张图。
func (c *Client) Generate(ctx context.Context, prompt string, n int) ([]Image, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("gen_image：prompt 不能为空")
	}
	if n <= 0 {
		n = c.N
	}
	body := map[string]any{
		"model": c.Model, "prompt": prompt, "n": n, "size": c.Size,
		// 默认要 b64（字节直接落盘）；个别供应商只认 response_format 之外的形态时会忽略它，走 url 分支兜底
		"response_format": "b64_json",
	}
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/images/generations", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("文生图请求失败：%w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("文生图端点返回 %d：%s", resp.StatusCode, truncate(string(raw), 300))
	}

	var parsed struct {
		Data []struct {
			B64    *string `json:"b64_json"`
			URL    *string `json:"url"`
			RawB64 string  `json:"b64"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("文生图响应解析失败：%w（原文：%s）", err, truncate(string(raw), 200))
	}
	if len(parsed.Data) == 0 {
		return nil, fmt.Errorf("文生图端点没返回任何图（原文：%s）", truncate(string(raw), 200))
	}
	var out []Image
	for _, d := range parsed.Data {
		img := Image{}
		switch {
		case d.B64 != nil && strings.TrimSpace(*d.B64) != "":
			b, err := base64.StdEncoding.DecodeString(*d.B64)
			if err != nil {
				return nil, fmt.Errorf("b64_json 解码失败：%w", err)
			}
			img.Bytes = b
			img.B64Len = len(*d.B64)
		case d.RawB64 != "":
			b, err := base64.StdEncoding.DecodeString(d.RawB64)
			if err != nil {
				return nil, fmt.Errorf("b64 解码失败：%w", err)
			}
			img.Bytes = b
			img.B64Len = len(d.RawB64)
		case d.URL != nil && strings.TrimSpace(*d.URL) != "":
			img.URL = *d.URL
			data, err := c.Fetch(ctx, img.URL)
			if err != nil {
				return nil, err
			}
			img.Bytes = data
		default:
			return nil, fmt.Errorf("文生图响应里既没有 b64_json 也没有 url，认不出来（原文：%s）", truncate(string(raw), 200))
		}
		out = append(out, img)
	}
	return out, nil
}

// Fetch 下载一张图（url 形态响应的兜底）。
func (c *Client) Fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载生成图失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载生成图返回 %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
