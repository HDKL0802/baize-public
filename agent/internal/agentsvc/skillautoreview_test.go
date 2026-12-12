package agentsvc

import (
	"strings"
	"testing"

	"baize/internal/skills"
)

// 复盘技能 front-matter 包装（0.9.1）：蒸馏正文是裸 Markdown，
// Create 强制要求 front-matter——不包就落不了盘。
func TestWrapReviewContent(t *testing.T) {
	body := "# 步骤\n\n1. 合并 CSV\n"
	got := WrapReviewContent("review-20261212-abc", "把 30 个 CSV 合并去重、按月份透视、导出 Excel", body)

	if !strings.HasPrefix(got, "---\n") {
		t.Fatalf("缺 front-matter 开头：%q", got)
	}
	if !strings.Contains(got, "name: review-20261212-abc") {
		t.Fatalf("front-matter 缺 name：%q", got)
	}
	if !strings.Contains(got, "description:") {
		t.Fatalf("front-matter 缺 description：%q", got)
	}
	// 包装统一 TrimRight 后补一个换行，正文必须原样保留
	if !strings.HasSuffix(got, strings.TrimRight(body, "\n")+"\n") {
		t.Fatalf("正文被改动：%q", got)
	}
	// description 以句号结尾、可被 MatchSkills 打分
	desc := reviewDescription("把 30 个 CSV 合并去重、按月份透视、导出 Excel")
	if !strings.HasSuffix(desc, "。") {
		t.Fatalf("description 未以句号结尾：%q", desc)
	}
	if len([]rune(desc)) > 60 {
		t.Fatalf("description 过长（%d 字）：%q", len([]rune(desc)), desc)
	}
}

func TestReviewDescriptionEdgeCases(t *testing.T) {
	if got := reviewDescription(""); got == "" {
		t.Fatal("空任务不应返回空描述")
	}
	// 无标点的长任务：截断 + 省略号
	long := strings.Repeat("数据处理", 30) // 120 字
	got := reviewDescription(long)
	if !strings.HasSuffix(got, "…") && !strings.HasSuffix(got, "。") {
		t.Fatalf("截断后未以省略号/句号收尾：%q", got)
	}
	if len([]rune(got)) > 58 {
		t.Fatalf("描述超长：%d 字", len([]rune(got)))
	}
	// 空任务兜底
	if got := reviewDescription("   "); got == "" {
		t.Fatal("纯空白任务不应返回空描述")
	}
}

// 端到端：包装后的复盘技能必须过 skills.Manager.Create 的 front-matter 校验并落盘可扫
//（0.8.9 裸正文就是死在这道门上）。skills 包已在本包 import 链内（skillreview.go 用了）。
func TestWrapReviewContentEndToEnd(t *testing.T) {
	dir := t.TempDir()
	lib, err := skills.Load(dir)
	if err != nil {
		t.Fatalf("技能库加载失败：%v", err)
	}
	m := skills.NewManager(lib)
	body := "# 步骤\n\n1. 合并 CSV\n"
	content := WrapReviewContent("review-20261212-zzz", "把 30 个 CSV 合并去重、按月份透视、导出 Excel", body)
	res, err := m.Create("review-20261212-zzz", "review", content)
	if err != nil {
		t.Fatalf("Create 拒绝复盘技能（front-matter 包装失效）：%v", err)
	}
	if res["success"] != true {
		t.Fatalf("Create 未成功：%v", res)
	}
	// 落盘后重新扫库，复盘技能必须可见（自动挂载的前提）
	lib2, err := skills.Load(dir)
	if err != nil {
		t.Fatalf("重扫失败：%v", err)
	}
	found := false
	for _, s := range lib2.All() {
		if s.Name == "review-20261212-zzz" {
			found = true
			if s.Category != "review" {
				t.Fatalf("分类不是 review（ASCII，validateCategory 强制）：%q", s.Category)
			}
		}
	}
	if !found {
		t.Fatal("落盘后扫不到复盘技能")
	}
}
