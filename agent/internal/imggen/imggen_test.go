package imggen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"baize/internal/config"
)

// pngBytes 一段可分辨的假图片字节（测试里不真画 PNG，只验证字节往返）。
var pngBytes = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01}

// newTestClient 用 httptest 起一个 OpenAI images 兼容的 mock 端点。
func newTestClient(t *testing.T, handler http.HandlerFunc, mutate func(*Client)) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := &Client{
		APIKey:  "test-key",
		BaseURL: srv.URL,
		Model:   "pavo-flash",
		Size:    "1024x1024",
		N:       1,
		Timeout: 5,
		HTTP:    srv.Client(),
	}
	if mutate != nil {
		mutate(c)
	}
	return c
}

// TestGenerateB64 b64_json 形态：响应字节直接解码落回。
func TestGenerateB64(t *testing.T) {
	wantB64 := base64.StdEncoding.EncodeToString(pngBytes)
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/generations" {
			t.Errorf("请求路径不对：%s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization 头不对：%q", got)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "pavo-flash" || body["prompt"] != "雨夜街头" {
			t.Errorf("请求体不对：%v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + wantB64 + `"}]}`))
	}, nil)

	imgs, err := c.Generate(context.Background(), "雨夜街头", 0)
	if err != nil {
		t.Fatalf("Generate 失败：%v", err)
	}
	if len(imgs) != 1 || string(imgs[0].Bytes) != string(pngBytes) {
		t.Fatalf("b64_json 形态应解码回原始字节，实际 %+v", imgs)
	}
}

// TestGenerateURL url 形态：先返回链接，客户端再 Fetch 下载。
func TestGenerateURL(t *testing.T) {
	srvURL := ""
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/images/generations" {
			_, _ = w.Write([]byte(`{"data":[{"url":"` + srvURL + `/img/1.png"}]}`))
			return
		}
		// 第二次请求 = 下载图片
		_, _ = w.Write(pngBytes)
	}, nil)
	srvURL = c.BaseURL

	imgs, err := c.Generate(context.Background(), "主角抬头", 0)
	if err != nil {
		t.Fatalf("Generate 失败：%v", err)
	}
	if len(imgs) != 1 || string(imgs[0].Bytes) != string(pngBytes) {
		t.Fatalf("url 形态应下载回原始字节，实际 %+v", imgs)
	}
}

// TestGenerateB64Fallback 兜底字段 b64（无下划线）也应被识别。
func TestGenerateB64Fallback(t *testing.T) {
	wantB64 := base64.StdEncoding.EncodeToString(pngBytes)
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"b64":"` + wantB64 + `"}]}`))
	}, nil)
	imgs, err := c.Generate(context.Background(), "测试", 0)
	if err != nil {
		t.Fatalf("Generate 失败：%v", err)
	}
	if len(imgs) != 1 || string(imgs[0].Bytes) != string(pngBytes) {
		t.Fatalf("b64 兜底字段应被识别，实际 %+v", imgs)
	}
}

// TestGenerateErrors 错误路径：非 200 / 空响应 / 认不出的形态。
func TestGenerateErrors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantSub string
	}{
		{"端点报错", http.StatusUnauthorized, `{"error":"bad key"}`, "文生图端点返回 401"},
		{"没有图", http.StatusOK, `{"data":[]}`, "没返回任何图"},
		{"认不出的形态", http.StatusOK, `{"data":[{"weird":1}]}`, "既没有 b64_json 也没有 url"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}, nil)
			_, err := c.Generate(context.Background(), "测试", 0)
			if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("期望包含 %q 的错误，实际 %v", tc.wantSub, err)
			}
		})
	}
}

// TestGenerateBadInput 空 prompt 与空 key 拒绝。
func TestGenerateBadInput(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("空 prompt 不应发出请求")
	}, nil)
	if _, err := c.Generate(context.Background(), "  ", 0); err == nil {
		t.Fatalf("空 prompt 应报错")
	}
	c.APIKey = ""
	if err := c.Ready(); err == nil {
		t.Fatalf("没 key 应报错")
	}
}

// TestFromConfigDefaults 配置默认值映射。
func TestFromConfigDefaults(t *testing.T) {
	c := FromConfig(config.ImageGen{})
	if c.BaseURL != "https://apihub.agnes-ai.com/v1" {
		t.Fatalf("默认 BaseURL 不对：%s", c.BaseURL)
	}
	if c.Model != "pavo-flash" || c.Size != "1024x1024" || c.N != 1 || c.Timeout != 180 {
		t.Fatalf("默认映射不对：model=%s size=%s n=%d timeout=%d", c.Model, c.Size, c.N, c.Timeout)
	}
	if c.HTTP == nil {
		t.Fatalf("HTTP client 应已就绪")
	}
}
