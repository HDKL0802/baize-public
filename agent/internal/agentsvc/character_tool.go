package agentsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"baize/internal/imggen"
	"baize/internal/tools"
)

// CharacterTool 角色卡工具（character）：漫剧管线第三刀（待办清单 §四 item 14）。
//
// 一致性策略：角色卡 = 画风锁 + 外形关键词 + 锚点图。跨镜头一致性走**提示词层**——
// 逐镜头出图给 gen_image 传 character=<slug>，工具读卡后把卡的固定关键词块确定性
// 拼进提示词。这是供应商无关的兜底：所有 OpenAI 兼容文生图通道（Agnes / 硅基流动 /
// 百炼兼容层 / PAVO 等）都吃这套，不依赖各家未必支持的 /images/edits 图生图。
//
// 落盘布局（manhua/ 内）：
//
//	characters/<slug>.json  角色卡本体（机器可读，与 storyboard.json 同口径）
//	characters/<slug>.png  锚点图（anchor 产物，人工核对角色长相用）
type CharacterTool struct {
	gen *imggen.Client
	ws  *tools.Workspace
}

// NewCharacterTool 创建角色卡工具。gen 与 gen_image 共用同一份 imggen client（现场映射配置）。
func NewCharacterTool(gen *imggen.Client, ws *tools.Workspace) *CharacterTool {
	return &CharacterTool{gen: gen, ws: ws}
}

// Card 角色卡。
type Card struct {
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	StyleLock  string `json:"styleLock"`      // 画风锁（全项目统一，如「国漫赛璐璐，16:9 横屏，电影级布光」）
	Appearance string `json:"appearance"`     // 外形关键词（发色/发型/服装/标志特征，写死保证跨镜头一致）
	Voice      string `json:"voice,omitempty"` // 配音音色提示（可选，留给 tts 轮）
}

var slugRe = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// Name 工具名
func (t *CharacterTool) Name() string { return "character" }

// Description 说明
func (t *CharacterTool) Description() string {
	return "角色卡（character）：漫剧角色一致性的底座。save 写卡（画风锁 + 外形关键词落 manhua/characters/<slug>.json）；" +
		"anchor 按卡生成角色锚点图（characters/<slug>.png）；list 读回全部卡、锚点有无与分镜引用次数。" +
		"逐镜头出图时给 gen_image 传 character=<slug>，工具会把卡的固定关键词拼进提示词，保证跨镜头角色一致。" +
		"先 storyboard action=init 建项目，再建卡。"
}

// Schema 参数说明
func (t *CharacterTool) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"action": map[string]any{
				"type":        "string",
				"enum":        []string{"save", "anchor", "list"},
				"description": "save=写/覆盖角色卡；anchor=按卡生成锚点图；list=读回全部卡与锚点状态",
			},
			"slug": map[string]any{
				"type":        "string",
				"description": "save/anchor 时给：角色标识（小写字母/数字/连字符，≤40 字符），如 ling-ce",
			},
			"name": map[string]any{
				"type":        "string",
				"description": "save 时给：角色名（人话名，如 凌策）",
			},
			"styleLock": map[string]any{
				"type":        "string",
				"description": "save 时给：画风锁（全项目统一的画风与画幅，如「国漫赛璐璐，16:9 横屏，电影级布光」）",
			},
			"appearance": map[string]any{
				"type":        "string",
				"description": "save 时给：外形关键词（发色/发型/服装/标志特征，写死保证跨镜头一致）",
			},
			"voice": map[string]any{
				"type":        "string",
				"description": "save 时可选：配音音色提示（给 tts 轮的参考）",
			},
		},
		"required": []string{"action"},
	}
}

// Mutating 会写工作目录
func (t *CharacterTool) Mutating() bool { return true }

// Run 执行
func (t *CharacterTool) Run(ctx context.Context, args map[string]any) (any, error) {
	action, _ := args["action"].(string)
	switch action {
	case "save":
		return t.save(args)
	case "anchor":
		return t.anchor(ctx, args)
	case "list":
		return t.list()
	default:
		return nil, fmt.Errorf("character：未知 action %q（save / anchor / list）", action)
	}
}

func (t *CharacterTool) save(args map[string]any) (any, error) {
	slug := strings.ToLower(strings.TrimSpace(toStr(args["slug"])))
	if !slugRe.MatchString(slug) {
		return nil, fmt.Errorf("character：slug 要 1-40 位小写字母/数字/连字符（如 ling-ce），收到 %q", slug)
	}
	card := Card{
		Slug:       slug,
		Name:       strings.TrimSpace(toStr(args["name"])),
		StyleLock:  strings.TrimSpace(toStr(args["styleLock"])),
		Appearance: strings.TrimSpace(toStr(args["appearance"])),
		Voice:      strings.TrimSpace(toStr(args["voice"])),
	}
	if card.Name == "" {
		return nil, fmt.Errorf("character：save 要给 name（角色名）")
	}
	if card.StyleLock == "" && card.Appearance == "" {
		return nil, fmt.Errorf("character：%s 至少要写 styleLock（画风锁）或 appearance（外形关键词）之一", slug)
	}
	abs, err := t.ws.Resolve("manhua/characters/" + slug + ".json")
	if err != nil {
		return nil, fmt.Errorf("角色卡路径越出工作目录：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, fmt.Errorf("建目录失败：%w", err)
	}
	if err := writeCard(abs, card); err != nil {
		return nil, err
	}
	anchor, err := t.ws.Resolve("manhua/characters/" + slug + ".png")
	if err != nil {
		return nil, fmt.Errorf("锚点图路径越出工作目录：%w", err)
	}
	anchorSet := false
	if _, err := os.Stat(anchor); err == nil {
		anchorSet = true
	}
	return map[string]any{
		"ok":        true,
		"slug":      slug,
		"card":      card,
		"anchor":    anchor,
		"anchorSet": anchorSet,
		"note":      "重复 save 只覆盖卡；锚点图要用 action=anchor 重新生成",
	}, nil
}

// anchor 按卡生成角色锚点图（characters/<slug>.png），供人工核对角色长相。
func (t *CharacterTool) anchor(ctx context.Context, args map[string]any) (any, error) {
	slug := strings.ToLower(strings.TrimSpace(toStr(args["slug"])))
	if !slugRe.MatchString(slug) {
		return nil, fmt.Errorf("character：slug 要 1-40 位小写字母/数字/连字符，收到 %q", slug)
	}
	card, err := loadCard(t.ws, slug)
	if err != nil {
		return nil, err
	}
	if t.gen == nil {
		return nil, fmt.Errorf("character：文生图通道未注入（内部错误，请反馈）")
	}
	if err := t.gen.Ready(); err != nil {
		return nil, err // 没配 Key 的明确报错并指路设置页，绝不静默失败
	}
	prompt := ComposeShotPrompt("", card)
	imgs, err := t.gen.Generate(ctx, prompt, 1)
	if err != nil {
		return nil, err
	}
	out, err := t.ws.Resolve("manhua/characters/" + slug + ".png")
	if err != nil {
		return nil, fmt.Errorf("锚点图路径越出工作目录：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, fmt.Errorf("建目录失败：%w", err)
	}
	if err := os.WriteFile(out, imgs[0].Bytes, 0o644); err != nil {
		return nil, fmt.Errorf("写锚点图失败：%w", err)
	}
	return map[string]any{
		"ok":     true,
		"slug":   slug,
		"card":   card,
		"file":   out,
		"prompt": prompt,
	}, nil
}

// list 读回全部角色卡 + 锚点有无 + 各卡在分镜中的引用次数。
func (t *CharacterTool) list() (any, error) {
	dir, err := t.ws.Resolve("manhua/characters")
	if err != nil {
		return nil, fmt.Errorf("角色卡目录路径越出工作目录：%w", err)
	}
	refs := countCharacterRefs(t.ws)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{
				"cards": []Card{},
				"count": 0,
				"refs":  refs,
				"note":  "还没有角色卡：先 storyboard init，再 character save 建卡",
			}, nil
		}
		return nil, fmt.Errorf("读角色卡目录失败：%w", err)
	}
	var cards []Card
	anchors := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		slug := strings.TrimSuffix(e.Name(), ".json")
		card, err := loadCard(t.ws, slug)
		if err != nil {
			card = Card{Slug: slug, Name: slug}
			card.StyleLock = "（卡损坏，用 character save 重写）"
		}
		if anchor, err := t.ws.Resolve("manhua/characters/" + slug + ".png"); err == nil {
			if _, err := os.Stat(anchor); err == nil {
				anchors[slug] = true
			}
		}
		cards = append(cards, card)
	}
	return map[string]any{
		"cards":   cards,
		"count":   len(cards),
		"refs":    refs,
		"anchors": anchors,
		"note":    "gen_image 传 character=<slug> 即自动带上该卡的一致性关键词",
	}, nil
}

// ComposeShotPrompt 把角色卡的固定关键词块确定性拼到画面描述后（gen_image 带 character 时用）。
// scene 为空（生成锚点图）时只输出角色块本身。纯函数：同样输入同样输出，跨镜头一致。
func ComposeShotPrompt(scene string, card Card) string {
	var b strings.Builder
	if s := strings.TrimSpace(scene); s != "" {
		b.WriteString(s)
	}
	if card.StyleLock != "" || card.Appearance != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("角色一致性锁定（必须严格遵守）：")
		if card.StyleLock != "" {
			b.WriteString("画风——" + card.StyleLock + "；")
		}
		if card.Appearance != "" {
			b.WriteString("外形——" + card.Appearance)
		}
		b.WriteString("。")
	}
	return b.String()
}

// loadCard 读一张角色卡；不存在 / 损坏都明确报错（不静默返回空卡）。
func loadCard(ws *tools.Workspace, slug string) (Card, error) {
	if !slugRe.MatchString(slug) {
		return Card{}, fmt.Errorf("character：slug 要 1-40 位小写字母/数字/连字符，收到 %q", slug)
	}
	abs, err := ws.Resolve("manhua/characters/" + slug + ".json")
	if err != nil {
		return Card{}, fmt.Errorf("角色卡路径越出工作目录：%w", err)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return Card{}, fmt.Errorf("character：还没有 %s 的角色卡（先 character save 写卡）", slug)
		}
		return Card{}, fmt.Errorf("读角色卡失败：%w", err)
	}
	var c Card
	if err := json.Unmarshal(data, &c); err != nil {
		return Card{}, fmt.Errorf("角色卡 %s 损坏，请用 character save 重写：%w", slug, err)
	}
	return c, nil
}

func writeCard(abs string, card Card) error {
	data, err := json.MarshalIndent(card, "", "  ")
	if err != nil {
		return err
	}
	tmp := abs + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写角色卡失败：%w", err)
	}
	return os.Rename(tmp, abs)
}

// countCharacterRefs 数各角色 slug 在分镜表里的引用次数（list 用）；读不到分镜表就返回空表。
func countCharacterRefs(ws *tools.Workspace) map[string]int {
	refs := map[string]int{}
	abs, err := ws.Resolve("manhua/storyboard.json")
	if err != nil {
		return refs
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return refs
	}
	var shots []Shot
	if json.Unmarshal(data, &shots) != nil {
		return refs
	}
	for _, s := range shots {
		for _, c := range s.Characters {
			refs[strings.ToLower(strings.TrimSpace(c))]++
		}
	}
	return refs
}
