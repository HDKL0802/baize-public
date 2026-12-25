package compose

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSRTTime(t *testing.T) {
	if got := srtTime(0); got != "00:00:00,000" { t.Fatalf("0 秒：%s", got) }
	if got := srtTime(65.25); got != "00:01:05,250" { t.Fatalf("65.25 秒：%s", got) }
	if got := srtTime(3661.999); got != "01:01:01,999" { t.Fatalf("3661.999 秒：%s", got) }
}

func TestWriteSRT(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.srt")
	segs := []Segment{
		{Dialogue: "第一句", Duration: 2},
		{Dialogue: "", Duration: 3},
		{Dialogue: "第三句", Duration: 1.5},
	}
	if err := writeSRT(path, segs); err != nil { t.Fatal(err) }
	raw, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	txt := string(raw)
	if !strings.Contains(txt, "00:00:00,000 --> 00:00:02,000\n第一句") || !strings.Contains(txt, "00:00:05,000 --> 00:00:06,500\n第三句") {
		t.Fatalf("SRT 时间轴不对：\n%s", txt)
	}
}

// TestComposeRealFFmpeg 真调 ffmpeg 拼两段测试视频并生成 SRT（跳过无 ffmpeg 环境）。
func TestComposeRealFFmpeg(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil { t.Skip("本机无 ffmpeg，跳过真实合成") }
	dir := t.TempDir()
	var videos []string
	for i, color := range []string{"red", "blue"} {
		p := filepath.Join(dir, "s"+string(rune('0'+i))+".mp4")
		cmd := exec.Command(ffmpeg, "-y", "-f", "lavfi", "-i", "color=c="+color+":s=160x90:r=24:d=1",
			"-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", p)
		if out, err := cmd.CombinedOutput(); err != nil { t.Fatalf("生成测试视频失败：%v %s", err, out) }
		videos = append(videos, p)
	}
	out := filepath.Join(dir, "final.mp4")
	srt := filepath.Join(dir, "final.srt")
	res, err := Compose(context.Background(), []Segment{
		{Video: videos[0], Dialogue: "第一镜"},
		{Video: videos[1], Dialogue: "第二镜"},
	}, Options{FFmpeg: ffmpeg, Output: out, SRT: srt})
	if err != nil { t.Fatalf("Compose 失败：%v", err) }
	if res.Segments != 2 || res.Seconds < 1.5 || res.Seconds > 2.5 {
		t.Fatalf("合成结果不对：%+v", res)
	}
	if st, err := os.Stat(out); err != nil || st.Size() < 1000 { t.Fatalf("成片文件异常：%v %v", st, err) }
	if _, err := os.Stat(srt); err != nil { t.Fatalf("SRT 没生成：%v", err) }
}
