package agentsvc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baize/internal/imggen"
	"baize/internal/videogen"
)

// runTool 统一执行 agentsvc 工具并把 JSON 结果解成 map。
func runTool(t *testing.T, tool interface {
	Name() string
	Run(context.Context, map[string]any) (any, error)
}, args map[string]any) map[string]any {
	t.Helper()
	res, err := tool.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("%s 失败：%v", tool.Name(), err)
	}
	raw, err := json.Marshal(res)
	if err != nil { t.Fatal(err) }
	if s, ok := res.(string); ok { raw = []byte(s) }
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil { t.Fatal(err) }
	return m
}

var fullChainPng = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01}
var fullChainMp4 = []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2'}

// TestManhuaFullChain 全链路验收：init → save(角色/分镜) → character save/anchor
// → gen_image(带 character 锁定) → storyboard update(imageFile)
// → image_to_video(首帧上传) → storyboard update(videoFile)
// → compose(真 ffmpeg 拼接 + SRT)。两个供应商用 httptest mock，合成走真 ffmpeg。
func TestManhuaFullChain(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil { t.Skip("本机无 ffmpeg，跳过全链路合成验收") }
	ws := newTestWorkspace(t)
	story := NewStoryboardTool(ws)
	chars := NewCharacterTool(nil, ws)
	imgTool := NewImageGenTool(nil, ws)

	if m := runTool(t, story, map[string]any{"action": "init"}); m["ok"] != true {
		t.Fatalf("init 失败：%v", m)
	}

	shots := []any{
		map[string]any{"id": "S01", "title": "雨夜", "scene": "雨夜街头，主角撑伞回望", "dialogue": "这一夜，终于来了。", "duration": 1, "characters": []any{"ling-ce"}},
		map[string]any{"id": "S02", "title": "回身", "scene": "主角转身走入霓虹", "dialogue": "别回头。", "duration": 1, "characters": []any{"ling-ce"}},
	}
	if m := runTool(t, story, map[string]any{
		"action": "save", "novel": "雨夜，主角在霓虹下回身。", "shots": shots,
	}); m["shotCount"] != float64(2) {
		t.Fatalf("save 失败：%v", m)
	}
	if m := runTool(t, chars, map[string]any{
		"action": "save", "slug": "ling-ce", "name": "凌策",
		"styleLock": "国漫赛璐璐，9:16 竖屏，电影级布光",
		"appearance": "黑色短发，深灰风衣，左眼下有浅疤",
		"voice": "低沉冷静",
	}); m["ok"] != true {
		t.Fatalf("角色卡 save 失败：%v", m)
	}

	// 文生图 mock：记录 prompt 是否带角色一致性锁定。
	var seenPrompts []string
	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/generations" { http.Error(w, "unexpected", 404); return }
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		seenPrompts = append(seenPrompts, body["prompt"].(string))
		b64 := base64.StdEncoding.EncodeToString(fullChainPng)
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + b64 + `"}]}`))
	}))
	defer imgSrv.Close()
	imgClient := &imggen.Client{
		APIKey: "test-key", BaseURL: imgSrv.URL, Model: "pavo-flash",
		Size: "1024x1024", N: 1, Timeout: 5, HTTP: imgSrv.Client(),
	}
	chars.gen = imgClient
	imgTool.cfg = imgClient

	if m := runTool(t, chars, map[string]any{"action": "anchor", "slug": "ling-ce"}); m["ok"] != true {
		t.Fatalf("anchor 失败：%v", m)
	}
	if _, err := os.Stat(filepath.Join(ws.Root(), "manhua", "characters", "ling-ce.png")); err != nil {
		t.Fatalf("锚点图未落盘：%v", err)
	}

	// 逐镜头出图（带 character 参数）并回填 imageFile。
	for _, s := range []struct{ id, scene string }{{"S01", "雨夜街头，主角撑伞回望"}, {"S02", "主角转身走入霓虹"}} {
		m := runTool(t, imgTool, map[string]any{
			"prompt": s.scene, "character": "ling-ce", "filename": "manhua/shots/" + s.id + ".png",
		})
		if m["character"] != "ling-ce" || m["file"] == nil {
			t.Fatalf("gen_image %s 失败：%v", s.id, m)
		}
		if m := runTool(t, story, map[string]any{
			"action": "update", "id": s.id, "imageFile": "manhua/shots/" + s.id + ".png",
		}); m["shotCount"] != float64(2) {
			t.Fatalf("回填 imageFile 失败：%v", m)
		}
	}
	for _, p := range seenPrompts {
		if !strings.Contains(p, "角色一致性锁定") || !strings.Contains(p, "深灰风衣") {
			t.Fatalf("出图 prompt 未带角色一致性锁定：%s", p)
		}
	}

	// 图生视频 mock：先收首帧上传 multipart，再 POST /videos → 轮询 /agnesapi → 下载假 MP4。
	vidSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/upload":
			_ = r.ParseMultipartForm(1 << 20)
			_, _ = w.Write([]byte(`{"url":"` + vidSrvURL(r) + `/frame.png"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/videos":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["mode"] != "keyframe" || body["first_frame"] == "" {
				t.Errorf("keyframe 请求体不对：%v", body)
			}
			_, _ = w.Write([]byte(`{"video_id":"v_full","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/agnesapi":
			_, _ = w.Write([]byte(`{"status":"completed","url":"` + vidSrvURL(r) + `/out.mp4"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/out.mp4":
			_, _ = w.Write(fullChainMp4)
		default:
			http.Error(w, "unexpected "+r.URL.Path, 404)
		}
	}))
	defer vidSrv.Close()
	vidClient := &videogen.Client{
		APIKey: "test-key", BaseURL: vidSrv.URL, Model: "agnes-video-2.5-flash",
		Seconds: 5, Size: "720P", AspectRatio: "9:16", UploadURL: vidSrv.URL + "/upload",
		Timeout: 6 * time.Second, PollInterval: 10 * time.Millisecond, HTTP: vidSrv.Client(),
	}
	vidTool := NewVideoTool(vidClient, ws)
	for _, id := range []string{"S01", "S02"} {
		m := runTool(t, vidTool, map[string]any{
			"prompt": "镜头缓慢推进", "imageFile": "manhua/shots/" + id + ".png",
			"filename": "manhua/shots/" + id + ".mp4", "seconds": 4,
		})
		if m["ok"] != true || m["mode"] != "keyframe" {
			t.Fatalf("image_to_video %s 失败：%v", id, m)
		}
		if m := runTool(t, story, map[string]any{
			"action": "update", "id": id, "videoFile": "manhua/shots/" + id + ".mp4",
		}); m["shotCount"] != float64(2) {
			t.Fatalf("回填 videoFile 失败：%v", m)
		}
	}

	// compose：用真 ffmpeg 生成两段真实可解码的 MP4 来替换 mock 假 MP4（ffprobe 需要真实视频）。
	for _, id := range []string{"S01", "S02"} {
		p := filepath.Join(ws.Root(), "manhua", "shots", id+".mp4")
		color := "red"
		if id == "S02" { color = "blue" }
		cmd := exec.Command(ffmpeg, "-y", "-f", "lavfi", "-i", "color=c="+color+":s=160x90:r=24:d=1",
			"-f", "lavfi", "-i", "sine=frequency=440:duration=1",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", p)
		if out, err := cmd.CombinedOutput(); err != nil { t.Fatalf("生成测试视频失败：%v %s", err, out) }
	}

	comp := NewComposeTool(ws)
	m := runTool(t, comp, map[string]any{"output": "manhua/output/final-test.mp4"})
	if m["ok"] != true || m["segments"].(float64) != 2 {
		t.Fatalf("compose 失败：%v", m)
	}
	out := filepath.Join(ws.Root(), "manhua", "output", "final-test.mp4")
	if st, err := os.Stat(out); err != nil || st.Size() < 1000 { t.Fatalf("成片异常：%v %v", st, err) }
	srt := filepath.Join(ws.Root(), "manhua", "output", "final-test.srt")
	raw, err := os.ReadFile(srt)
	if err != nil { t.Fatalf("SRT 未生成：%v", err) }
	if !strings.Contains(string(raw), "这一夜，终于来了。") || !strings.Contains(string(raw), "别回头。") {
		t.Fatalf("SRT 台词不对：%s", raw)
	}

	// 最后读回分镜核对完整进度。
	got := runTool(t, story, map[string]any{"action": "get"})
	if got["shotCount"] != float64(2) {
		t.Fatalf("storyboard get 不对：%v", got)
	}
}

func vidSrvURL(r *http.Request) string {
	return "http://" + r.Host
}

// TestComposeMissingVideoFile 未回填 videoFile 时明确报错。
func TestComposeMissingVideoFile(t *testing.T) {
	ws := newTestWorkspace(t)
	story := NewStoryboardTool(ws)
	runTool(t, story, map[string]any{"action": "init"})
	runTool(t, story, map[string]any{"action": "save", "shots": []any{
		map[string]any{"id": "S01", "title": "雨夜", "scene": "雨夜街头"},
	}})
	_, err := NewComposeTool(ws).Run(context.Background(), map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "videoFile") {
		t.Fatalf("应报缺 videoFile，实际：%v", err)
	}
}
