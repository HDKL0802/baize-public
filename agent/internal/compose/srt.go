package compose

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writeSRT 按镜头顺序生成 SRT 字幕（台词落在对应镜头时间窗内）。
func writeSRT(path string, segs []Segment) error {
	var b strings.Builder
	t := 0.0
	idx := 1
	for _, s := range segs {
		line := strings.TrimSpace(s.Dialogue)
		if line != "" {
			fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", idx, srtTime(t), srtTime(t+s.Duration), strings.ReplaceAll(line, "\n", " "))
			idx++
		}
		t += s.Duration
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("建字幕目录失败：%w", err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("写字幕失败：%w", err)
	}
	return nil
}

func srtTime(sec float64) string {
	if sec < 0 { sec = 0 }
	h := int(sec / 3600)
	m := int(sec / 60) % 60
	s := int(sec) % 60
	ms := int((sec - float64(int(sec))) * 1000 + 0.5)
	if ms >= 1000 { s++; ms -= 1000 }
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}
