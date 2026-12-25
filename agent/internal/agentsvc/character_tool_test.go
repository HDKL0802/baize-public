package agentsvc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baize/internal/tools"
)

func runCharacter(t *testing.T, ws *tools.Workspace, args map[string]any) map[string]any {
	t.Helper()
	res, err := NewCharacterTool(nil, ws).Run(t.Context(), args)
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

func cardExists(t *testing.T, ws *tools.Workspace, slug string) bool {
	t.Helper()
	p, err := ws.Resolve("manhua/characters/" + slug + ".json")
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(p)
	return err == nil
}

func TestCharacterSaveListRoundtrip(t *testing.T) {
	ws := newTestWorkspace(t)
	// 建项目（character save 依赖 manhua 目录）
	runStoryboard(t, ws, map[string]any{"action": "init"})

	m := runCharacter(t, ws, map[string]any{
		"action": "save",
		"slug":   "lin-wan",
		"name":   "林晚",
		"styleLock": "精致 3D 日漫 CG 渲染风格",
		"appearance": "黑长直发、琥珀色瞳孔、白色风衣",
		"voice": "清冷女声",
	})
	if m["ok"] != true {
		t.Fatalf("save 应返回 ok=true，实际 %v", m["ok"])
	}
	if !cardExists(t, ws, "lin-wan") {
		t.Fatal("save 后卡应落盘 manhua/characters/lin-wan.json")
	}

	// list 能读回
	m = runCharacter(t, ws, map[string]any{"action": "list"})
	if m["count"].(float64) != 1 {
		t.Fatalf("list count 应为 1，实际 %v", m["count"])
	}
	cards := m["cards"].([]any)
	if len(cards) != 1 {
		t.Fatalf("list 应返回 1 张卡，实际 %d", len(cards))
	}
	card := cards[0].(map[string]any)
	if card["slug"] != "lin-wan" || card["name"] != "林晚" {
		t.Fatalf("list 字段不对：%v", card)
	}
}

func TestCharacterSaveValidation(t *testing.T) {
	ws := newTestWorkspace(t)
	runStoryboard(t, ws, map[string]any{"action": "init"})

	// 坏 slug
	if _, err := NewCharacterTool(nil, ws).Run(t.Context(), map[string]any{
		"action": "save", "slug": "Lin_Wan!", "name": "林晚",
		"styleLock": "3D", "appearance": "黑长直",
	}); err == nil {
		t.Fatal("坏 slug 应报错")
	}
	// 缺 name
	if _, err := NewCharacterTool(nil, ws).Run(t.Context(), map[string]any{
		"action": "save", "slug": "lin-wan", "styleLock": "3D", "appearance": "黑长直",
	}); err == nil {
		t.Fatal("缺 name 应报错")
	}
	// 画风与外形都空
	if _, err := NewCharacterTool(nil, ws).Run(t.Context(), map[string]any{
		"action": "save", "slug": "lin-wan", "name": "林晚", "voice": "清冷女声",
	}); err == nil {
		t.Fatal("画风锁和外形都空时应报错")
	}
	// 没建项目：save 会自建 manhua/characters/ 目录，照样能落卡
	m := runCharacter(t, ws, map[string]any{
		"action": "save", "slug": "latecomer", "name": "后到", "styleLock": "3D",
	})
	if m["ok"] != true {
		t.Fatalf("没 init 也能 save：%v", m)
	}
}

func TestComposeShotPrompt(t *testing.T) {
	card := Card{Slug: "lin-wan", Name: "林晚", StyleLock: "精致 3D 日漫 CG 渲染风格", Appearance: "黑长直发、琥珀色瞳孔"}
	got := ComposeShotPrompt("雨夜街头，霓虹灯", card)
	if !strings.Contains(got, "雨夜街头，霓虹灯") {
		t.Fatalf("画面描述应保留：%q", got)
	}
	for _, kw := range []string{"精致 3D 日漫 CG 渲染风格", "黑长直发、琥珀色瞳孔", "角色一致性锁定（必须严格遵守）"} {
		if !strings.Contains(got, kw) {
			t.Fatalf("锁定词缺失 %q：%q", kw, got)
		}
	}
}

func TestCharacterAnchorNoGen(t *testing.T) {
	ws := newTestWorkspace(t)
	runStoryboard(t, ws, map[string]any{"action": "init"})
	runCharacter(t, ws, map[string]any{
		"action": "save", "slug": "lin-wan", "name": "林晚",
		"styleLock": "3D", "appearance": "黑长直",
	})
	// gen 为 nil：anchor 必须明确报错，不能静默
	if _, err := NewCharacterTool(nil, ws).Run(t.Context(), map[string]any{
		"action": "anchor", "slug": "lin-wan",
	}); err == nil {
		t.Fatal("未配置图片生成时 anchor 应明确报错")
	}
}

func TestCharacterListBadCard(t *testing.T) {
	ws := newTestWorkspace(t)
	runStoryboard(t, ws, map[string]any{"action": "init"})
	// 手动写一张损坏的卡
	p, err := ws.Resolve("manhua/characters")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "broken.json"), []byte("{ 不是合法 JSON"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := runCharacter(t, ws, map[string]any{"action": "list"})
	for _, c := range m["cards"].([]any) {
		if s := c.(map[string]any)["styleLock"].(string); strings.Contains(s, "卡损坏") {
			return
		}
	}
	t.Fatalf("损坏卡应标 styleLock=卡损坏：%v", m)
}

func TestStoryboardCharactersField(t *testing.T) {
	ws := newTestWorkspace(t)
	runStoryboard(t, ws, map[string]any{"action": "init"})
	runCharacter(t, ws, map[string]any{
		"action": "save", "slug": "lin-wan", "name": "林晚",
		"styleLock": "3D", "appearance": "黑长直",
	})
	m := runStoryboard(t, ws, map[string]any{"action": "save", "novel": "第一章",
		"shots": []any{
			map[string]any{"id": "S01", "title": "开场", "scene": "雨夜街头",
				"characters": []any{"Lin-Wan", " 林晚 "}},
		}})
	if m["shotCount"].(float64) != 1 {
		t.Fatalf("save 后镜头数应为 1，实际 %v", m["shotCount"])
	}
	// get 回读：characters 归一小写、去空白
	m = runStoryboard(t, ws, map[string]any{"action": "get"})
	data, err := json.Marshal(m["shots"])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\"characters\":[\"lin-wan\",\"林晚\"]") {
		t.Fatalf("get 应回读 characters（归一小写）：%s", data)
	}
}
