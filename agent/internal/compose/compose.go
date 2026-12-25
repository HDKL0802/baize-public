package compose

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// 漫剧成片拼接合成（A2）：按分镜顺序把各镜头 MP4 拼成一条成片，
// 可选铺对应配音并按旁白窗口压低原声（ducking），再生成 SRT 字幕。
// 依赖本机 ffmpeg / ffprobe；缺失时明确报错并告诉去哪儿装，不静默失败。

// Segment 一个镜头片段。
type Segment struct {
	Video     string // 镜头视频路径（必填）
	Audio     string // 配音 WAV/MP3 路径（可选）
	Dialogue  string // 旁白/台词（用于生成 SRT；可空）
	Duration  float64 // 视频时长（秒，从 ffprobe 读；可选）
	AudioDur  float64 // 配音时长（秒，从 ffprobe 读；可选）
}

// Options 合成参数。
type Options struct {
	FFmpeg     string // 可执行文件路径；空 = PATH 查找
	Output     string // 成片输出路径（.mp4）
	SRT        string // 字幕输出路径（可空 = 不生成）
	Width      int    // 统一画面宽（可空 = 沿用第一段）
	Height     int    // 统一画面高（可空 = 沿用第一段）
	FPS        int    // 统一帧率（默认 24）
	DuckVolume float64 // 有配音时原声压低系数（默认 0.25）
}

// Result 合成结果。
type Result struct {
	Output   string
	SRT      string
	Segments int
	Seconds  float64
	Command  string // 实际执行的 ffmpeg 命令（便于排错复现，不含密钥）
}

// CheckFFmpeg 检查 ffmpeg 是否可用。
func CheckFFmpeg(exe string) (string, error) {
	path := strings.TrimSpace(exe)
	if path == "" {
		var err error
		path, err = exec.LookPath("ffmpeg")
		if err != nil {
			return "", fmt.Errorf("找不到 ffmpeg：到 https://www.gyan.dev/ffmpeg/builds/ 下载并加进 PATH，或在 compose 工具里显式传 ffmpegPath")
		}
	}
	if out, err := exec.Command(path, "-version").CombinedOutput(); err != nil {
		return "", fmt.Errorf("ffmpeg 不可用（%s）：%w：%s", path, err, truncate(string(out), 200))
	}
	return path, nil
}

// Compose 拼接所有镜头视频并混音、生成 SRT。
func Compose(ctx context.Context, segs []Segment, opts Options) (*Result, error) {
	if len(segs) == 0 {
		return nil, fmt.Errorf("compose：至少要给一个镜头视频")
	}
	ffmpeg, err := CheckFFmpeg(opts.FFmpeg)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.Output) == "" {
		return nil, fmt.Errorf("compose：output 不能为空")
	}
	fps := opts.FPS
	if fps <= 0 { fps = 24 }
	duck := opts.DuckVolume
	if duck <= 0 { duck = 0.25 }

	// 1) ffprobe 读每段视频/音频时长（用于 SRT 时间轴与混音对齐）
	probe := strings.TrimSuffix(ffmpeg, "ffmpeg.exe") + "ffprobe.exe"
	if _, err := exec.LookPath(probe); err != nil {
		probe = "ffprobe"
	}
	for i := range segs {
		if segs[i].Duration <= 0 {
			d, _ := probeDuration(ctx, probe, segs[i].Video)
			segs[i].Duration = d
		}
		if segs[i].Audio != "" && segs[i].AudioDur <= 0 {
			d, _ := probeDuration(ctx, probe, segs[i].Audio)
			segs[i].AudioDur = d
		}
	}

	// 2) 生成 SRT（按镜头顺序累计视频时长，台词落在对应窗口）
	if opts.SRT != "" {
		if err := writeSRT(opts.SRT, segs); err != nil {
			return nil, err
		}
	}

	// 3) 组装 ffmpeg filter_complex：逐段归一化画面 + 原声 ducking + 配音混音 + concat
	args := []string{"-y"}
	for _, s := range segs {
		args = append(args, "-i", s.Video)
	}
	for _, s := range segs {
		if s.Audio != "" {
			args = append(args, "-i", s.Audio)
		}
	}
	var filters []string
	var labels []string
	audioIdx := len(segs)
	for i, s := range segs {
		scale := fmt.Sprintf("[%d:v]scale=trunc(iw/2)*2:trunc(ih/2)*2,fps=%d,setsar=1[v%d]", i, fps, i)
		if opts.Width > 0 && opts.Height > 0 {
			scale = fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,fps=%d,setsar=1[v%d]", i, opts.Width, opts.Height, opts.Width, opts.Height, fps, i)
		}
		filters = append(filters, scale)
		if s.Audio != "" {
			// 原声压低到 duck，再叠配音；配音比视频短时只覆盖前段，不强行拉伸
			filters = append(filters,
				fmt.Sprintf("[%d:a]volume=%g,apad=whole_dur=%.3f,atrim=duration=%.3f[a%d_bg]", i, duck, s.Duration, s.Duration, i),
				fmt.Sprintf("[%d:a]apad=whole_dur=%.3f,atrim=duration=%.3f[a%d_vo]", audioIdx, s.Duration, s.Duration, i),
				fmt.Sprintf("[a%d_bg][a%d_vo]amix=inputs=2:duration=first:dropout_transition=0[a%d]", i, i, i),
			)
			audioIdx++
		} else {
			filters = append(filters, fmt.Sprintf("[%d:a]apad=whole_dur=%.3f,atrim=duration=%.3f[a%d]", i, s.Duration, s.Duration, i))
		}
		labels = append(labels, fmt.Sprintf("[v%d][a%d]", i, i))
	}
	filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=1:a=1[outv][outa]", strings.Join(labels, ""), len(segs)))
	args = append(args, "-filter_complex", strings.Join(filters, ";"),
		"-map", "[outv]", "-map", "[outa]",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "veryfast", "-crf", "20",
		"-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", opts.Output)

	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg 合成失败：%w：%s", err, truncate(string(out), 500))
	}
	total := 0.0
	for _, s := range segs { total += s.Duration }
	return &Result{Output: opts.Output, SRT: opts.SRT, Segments: len(segs), Seconds: total, Command: ffmpeg + " " + strings.Join(args, " ")}, nil
}

func probeDuration(ctx context.Context, probe, path string) (float64, error) {
	cmd := exec.CommandContext(ctx, probe, "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path)
	out, err := cmd.Output()
	if err != nil { return 0, err }
	var d float64
	_, err = fmt.Sscanf(strings.TrimSpace(string(out)), "%f", &d)
	return d, err
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n { return s[:n] + "…" }
	return s
}
