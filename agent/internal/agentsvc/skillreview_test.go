package agentsvc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baize/internal/skills"
)

// 技能自动复盘闭环的文件层 + 匹配测试（ReviewSkill 走真模型，单独手测）。
func TestSkillReviewFileLayer(t *testing.T) {
	dir := t.TempDir()
	s := &Service{dataDir: dir}

	// 空库匹配：无技能可命中
	if ms := s.MatchSkills("清洗 CSV 表格并导出 Excel", 5); len(ms) != 0 {
		t.Fatalf("空技能库不应命中，got %+v", ms)
	}

	// 建一个技能：目录名 example-skill，说明/触发词覆盖 csv/excel
	skillDir := filepath.Join(dir, "example-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("建技能目录失败：%v", err)
	}
	skillMD := "---\nname: 表格处理\ndescription: 清洗 CSV 表格并导出 Excel 报表\ntriggers: [csv, excel, 报表]\n---\n\n# 表格处理\n步骤正文\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMD), 0o644); err != nil {
		t.Fatalf("写 SKILL.md 失败：%v", err)
	}
	lib, err := skills.Load(dir)
	if err != nil || len(lib.All()) == 0 {
		t.Fatalf("技能加载失败：%v / %d 个", err, len(lib.All()))
	}
	s.skills = lib

	ms := s.MatchSkills("帮我清洗这份 CSV 数据，最后导出 Excel", 5)
	if len(ms) != 1 || ms[0].Slug != "example-skill" {
		t.Fatalf("应命中 example-skill，got %+v", ms)
	}
	if ms[0].Score < 2 {
		t.Fatalf("命中分太低：%d", ms[0].Score)
	}
	joined := strings.Join(ms[0].Hits, ",")
	if !strings.Contains(joined, "csv") && !strings.Contains(joined, "excel") {
		t.Fatalf("命中词应含 csv/excel，got %v", ms[0].Hits)
	}

	// 不相关的任务不应命中
	if ms := s.MatchSkills("今天天气怎么样", 5); len(ms) != 0 {
		t.Fatalf("无关任务不应命中，got %+v", ms)
	}

	// 调用记录
	if err := s.RecordSkillUsage("example-skill", "清洗 CSV 并导出 Excel", "成功"); err != nil {
		t.Fatalf("记录调用失败：%v", err)
	}
	if us := s.SkillUsages(); len(us) != 1 || us[0].Slug != "example-skill" || us[0].Outcome != "成功" {
		t.Fatalf("调用记录不对：%+v", us)
	}
	if err := s.RecordSkillUsage("  ", "x", "y"); err == nil {
		t.Fatal("空 slug 应报错")
	}

	// 打散器：拉丁词权重 2
	toks := scoreTokens("please clean the CSV file")
	if toks["clean"] != 2 {
		t.Fatalf("拉丁词权重应为 2，got %+v", toks)
	}
	if _, ok := toks["th"]; ok {
		t.Fatal("长度<=3 的拉丁片段不应成词")
	}
}
// 自动挂技能：命中技能时任务提示带【参考技能】前缀，无命中返回原文。
func TestAttachSkills(t *testing.T) {
	dir := t.TempDir()
	s := &Service{dataDir: dir}
	if got := attachSkills(s, "今天天气怎么样"); got != "今天天气怎么样" {
		t.Fatalf("无命中应返回原文，got %q", got)
	}
	skillDir := filepath.Join(dir, "note-sync")
	_ = os.MkdirAll(skillDir, 0o755)
	_ = os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: 笔记同步\ndescription: 把笔记同步到云端\ntriggers: [sync, 笔记]\n---\n正文\n"), 0o644)
	lib, err := skills.Load(dir)
	if err != nil || len(lib.All()) == 0 {
		t.Fatalf("技能加载失败：%v", err)
	}
	s.skills = lib
	got := attachSkills(s, "帮我把笔记同步到云端")
	if !strings.HasPrefix(got, "【参考技能】笔记同步（note-sync）") {
		t.Fatalf("命中应挂技能前缀，got %q", got)
	}
	if !strings.HasSuffix(got, "帮我把笔记同步到云端") {
		t.Fatalf("用户原文应保留在末尾，got %q", got)
	}
}