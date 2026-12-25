package videogen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baize/internal/config"
)

var mp4Bytes = []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2'}

func newTestClient(t *testing.T, handler http.HandlerFunc, mutate func(*Client)) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := &Client{
		APIKey: "test-key", BaseURL: srv.URL, Model: "agnes-video-2.5-flash",
		Seconds: 5, Size: "720P", AspectRatio: "9:16",
		Timeout: 6 * time.Second, PollInterval: 10 * time.Millisecond, HTTP: srv.Client(),
	}
	if mutate != nil { mutate(c) }
	return c
}

// TestGenerateText 文生视频：POST /videos → 轮询 /agnesapi → 下载 MP4。
func TestGenerateText(t *testing.T) {
	base := ""
	polls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("Authorization 头不对：%q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/videos":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["mode"] != "text" || body["seconds"] != "5" || body["model"] != "agnes-video-2.5-flash" {
				t.Errorf("请求体不对：%v", body)
			}
			_, _ = w.Write([]byte(`{"video_id":"video_1","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/agnesapi":
			if r.URL.Query().Get("video_id") != "video_1" || r.URL.Query().Get("model_name") != "agnes-video-2.5-flash" {
				t.Errorf("轮询参数不对：%s", r.URL.RawQuery)
			}
			polls++
			if polls < 2 {
				_, _ = w.Write([]byte(`{"status":"in_progress","progress":40}`))
			} else {
				_, _ = w.Write([]byte(`{"status":"completed","url":"` + base + `/out.mp4"}`))
			}
		case r.Method == http.MethodGet && r.URL.Path == "/out.mp4":
			_, _ = w.Write(mp4Bytes)
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, 404)
		}
	}, nil)
	base = c.BaseURL
	res, err := c.Generate(context.Background(), Request{Prompt: "雨夜街头，镜头缓慢推进"})
	if err != nil { t.Fatalf("Generate 失败：%v", err) }
	if string(res.Bytes) != string(mp4Bytes) || res.VideoID != "video_1" || res.Mode != "text" {
		t.Fatalf("结果不对：%+v", res)
	}
}

// TestGenerateKeyframeUpload 本地首帧图：先 POST 上传换 URL，再 keyframe 模式出视频。
func TestGenerateKeyframeUpload(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(img, []byte("png-bytes"), 0o644); err != nil { t.Fatal(err) }
	base := ""
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil { t.Errorf("multipart 解析失败：%v", err) }
			_, _ = w.Write([]byte(`{"url":"` + base + `/frames/1.png"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/videos":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["mode"] != "keyframe" || body["first_frame"] != base+"/frames/1.png" {
				t.Errorf("keyframe 请求体不对：%v", body)
			}
			_, _ = w.Write([]byte(`{"video_id":"video_2","status":"queued"}`))
		case r.URL.Path == "/agnesapi":
			_, _ = w.Write([]byte(`{"status":"completed","url":"` + base + `/out.mp4"}`))
		case r.URL.Path == "/out.mp4":
			_, _ = w.Write(mp4Bytes)
		default:
			http.Error(w, "unexpected", 404)
		}
	}, func(c *Client) { c.UploadURL = "" })
	base = c.BaseURL
	c.UploadURL = c.BaseURL + "/upload"
	res, err := c.Generate(context.Background(), Request{Prompt: "人物自然转身", FirstFrame: img})
	if err != nil { t.Fatalf("Generate 失败：%v", err) }
	if res.Mode != "keyframe" || string(res.Bytes) != string(mp4Bytes) {
		t.Fatalf("结果不对：%+v", res)
	}
}

// TestGenerateLocalFrameWithoutUpload 本地图没配上传端点 → 明确报错，不静默。
func TestGenerateLocalFrameWithoutUpload(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("不该发请求")
	}, nil)
	_, err := c.Generate(context.Background(), Request{Prompt: "转身", FirstFrame: "/tmp/a.png"})
	if err == nil || !strings.Contains(err.Error(), "上传端点") {
		t.Fatalf("应报缺上传端点，实际：%v", err)
	}
}

// TestReady 缺 key 明确报错。
func TestReady(t *testing.T) {
	c := FromConfig(config.VideoGen{})
	if err := c.Ready(); err == nil || !strings.Contains(err.Error(), "图生视频 API Key") {
		t.Fatalf("应报缺 Key，实际：%v", err)
	}
	if c.Model != "agnes-video-2.5-flash" || c.Size != "720P" || c.AspectRatio != "9:16" {
		t.Fatalf("默认值不对：%+v", c)
	}
}
