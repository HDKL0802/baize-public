package agentsvc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"baize/internal/tools"
)

func newTestWorkspace(t *testing.T) *tools.Workspace {
	t.Helper()
	ws, err := tools.NewWorkspace(t.TempDir(), false)
	if err != nil {
		t.Fatalf("建工作目录失败：%v", err)
	}
	return ws
}

func runStoryboard(t *testing.T, ws *tools.Workspace, args map[string]any) map[string]any {
	t.Helper()
	res, err := NewStoryboardTool(ws).Run(t.Context(), args)
	if err != nil {
		t.Fatalf("Run(%v) 失败：%v", args, err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("Run 结果不可序列化：%v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("Run 结果不是合法 JSON：%v", err)
	}
	return m
}

func TestStoryboardInitSaveGet(t *testing.T) {
	ws := newTestWorkspace(t)

	// init：建骨架 + 空分镜表
	m := runStoryboard(t, ws, map[string]any{"action": "init"})
	if m["ok"] != true {
		t.Fatalf("init 应返回 ok=true")
	}
	for _, d := range []string{"manhua", "manhua/characters", "manhua/shots", "manhua/audio", "manhua/output"} {
		if st, err := os.Stat(filepath.Join(ws.Root(), d)); err != nil || !st.IsDir() {
			t.Fatalf("init 没建出 %s", d)
		}
	}
	sb, err := ws.Resolve("manhua/storyboard.json")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(sb); err != nil || string(data) != "[]" {
		t.Fatalf("init 应建空分镜表 []，实际 %q err=%v", data, err)
	}

	// init 重复调用不覆盖已有分镜表
	if err := writeStoryboard(mustPath(t, ws), []Shot{{ID: "S01", Title: "开场", Scene: "雨夜街头"}}); err != nil {
		t.Fatal(err)
	}
	runStoryboard(t, ws, map[string]any{"action": "init"})
	if data, _ := os.ReadFile(sb); len(data) < 2 {
		t.Fatalf("重复 init 不应清空分镜表")
	}

	// save：novel + shots 一起写
	m = runStoryboard(t, ws, map[string]any{"action": "save", "novel": "第一章：雨夜。",
		"shots": []any{
			map[string]any{"id": "S01", "title": "开场", "scene": "雨夜街头，霓虹灯", "duration": float64(5)},
			map[string]any{"id": "S02", "title": "相遇", "scene": "主角抬头", "dialogue": "你好？"},
		}})
	if m["shotCount"].(float64) != 2 {
		t.Fatalf("save 后应有 2 个镜头，实际 %v", m["shotCount"])
	}
	novel, err := ws.Resolve("manhua/novel.md")
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(novel); string(data) != "第一章：雨夜。" {
		t.Fatalf("novel.md 未正确写入")
	}

	// get：读回
	m = runStoryboard(t, ws, map[string]any{"action": "get"})
	if m["shotCount"].(float64) != 2 {
		t.Fatalf("get 应有 2 个镜头")
	}
}

// mustPath 返回工作目录里 storyboard.json 的绝对路径（测试内直接构造用）。
func mustPath(t *testing.T, ws *tools.Workspace) string {
	t.Helper()
	p, err := ws.Resolve("manhua/storyboard.json")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStoryboardValidation(t *testing.T) {
	ws := newTestWorkspace(t)
	runStoryboard(t, ws, map[string]any{"action": "init"})
	tool := NewStoryboardTool(ws)

	// 坏一条整表拒绝
	_, err := tool.Run(t.Context(), map[string]any{"action": "save", "shots": []any{
		map[string]any{"id": "S01", "title": "开场", "scene": "雨夜"},
		map[string]any{"id": "S01", "title": "重复号", "scene": "不该被接受"},
	}})
	if err == nil {
		t.Fatalf("重复镜头号应被拒绝")
	}
	_, err = tool.Run(t.Context(), map[string]any{"action": "save", "shots": []any{
		map[string]any{"id": "S01", "title": "缺 scene"},
	}})
	if err == nil {
		t.Fatalf("缺 scene 应被拒绝")
	}
	// 空保存拒绝
	_, err = tool.Run(t.Context(), map[string]any{"action": "save"})
	if err == nil {
		t.Fatalf("novel 与 shots 都缺应被拒绝")
	}
	// 未知 action 拒绝
	if _, err := tool.Run(t.Context(), map[string]any{"action": "nope"}); err == nil {
		t.Fatalf("未知 action 应被拒绝")
	}
	// 越界文件名：save 正常路径不受影响，但 Resolve 越界由 Workspace 保证
	_, err = tool.Run(t.Context(), map[string]any{"action": "get"})
	if err != nil {
		t.Fatalf("get 在 init 后应可用：%v", err)
	}
}
