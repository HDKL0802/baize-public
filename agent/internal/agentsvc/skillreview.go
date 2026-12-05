package agentsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"baize/internal/skills"
)

// 技能自动复盘闭环（item 20 第一刀）：
//   1) 记录技能被调用的场合（usage）→ 2) 新任务来时按关键词匹配候选技能（match）
//   → 3) 复盘提炼：把一次成功任务的步骤蒸馏成技能正文（review）。
// 自动调用（模型语义匹配）留下一轮；本轮先做确定性的关键词匹配，如实标注。

// SkillUsage 一次技能调用记录：谁在什么任务里用了它、结果如何。
type SkillUsage struct {
	Slug    string `json:"slug"`
	Task    string `json:"task"`
	Outcome string `json:"outcome"`
	CreatedAt string `json:"createdAt"`
}

func skillUsagePath(dataDir string) string {
	return filepath.Join(dataDir, "skill_usage.json")
}

func (s *Service) loadSkillUsages() []SkillUsage {
	b, err := os.ReadFile(skillUsagePath(s.dataDir))
	if err != nil {
		return nil
	}
	var us []SkillUsage
	if json.Unmarshal(b, &us) != nil {
		return nil
	}
	return us
}

// RecordSkillUsage 记下一次技能调用（同名技能最近一次任务 + 结果）。
func (s *Service) RecordSkillUsage(slug, task, outcome string) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return fmt.Errorf("技能名不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	us := s.loadSkillUsages()
	// 只保留同一技能的最近 20 条，防止复盘文件无限膨胀。
	kept := us[:0]
	for _, u := range us {
		if u.Slug != slug {
			kept = append(kept, u)
		}
	}
	if len(kept) > 20*5 {
		kept = kept[len(kept)-20*5:]
	}
	kept = append(kept, SkillUsage{
		Slug:      slug,
		Task:      truncate(task, 300),
		Outcome:   truncate(outcome, 120),
		CreatedAt: time.Now().Format(time.RFC3339),
	})
	return atomicSave(skillUsagePath(s.dataDir), kept)
}

// SkillUsages 返回全部调用记录（新的在前）。
func (s *Service) SkillUsages() []SkillUsage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	us := s.loadSkillUsages()
	sort.Slice(us, func(i, j int) bool { return us[i].CreatedAt > us[j].CreatedAt })
	return us
}

// MatchedSkill 一条匹配命中的技能：分数 + 命中的关键词（给界面看为什么命中）。
type MatchedSkill struct {
	Slug   string   `json:"slug"`
	Name   string   `json:"name"`
	Score  int      `json:"score"`
	Hits   []string `json:"hits"`
}

// MatchSkills 按关键词重叠给新任务找候选技能（确定性匹配，不引 embedding）。
// 任务文本打散成「拉丁词 + 中文二元组」，与技能名/说明/触发词求交集计分：
// 拉丁词权重 2、中文二元组权重 1，命中 ≥2 才进候选。
// RandomSuffix 给复盘技能目录名用的短随机后缀（导出：httpapi 生成目录名用）。
func RandomSuffix(n int) string { return randomToken(n) }

// skillSlugOf 技能目录名（Manager 按它定位）。
func skillSlugOf(sk skills.Skill) string { return filepath.Base(filepath.Dir(sk.Path)) }

func (s *Service) MatchSkills(task string, limit int) []MatchedSkill {
	taskToks := scoreTokens(task)
	if len(taskToks) == 0 {
		return nil
	}
	type cand struct {
		ms MatchedSkill
		h  map[string]bool
	}
	var cands []cand
	for _, sk := range s.Skills() {
		hay := sk.Name + " " + sk.Description + " " + strings.Join(sk.Triggers, " ")
		hayToks := scoreTokens(hay)
		h := map[string]bool{}
		score := 0
		for t, w := range taskToks {
			if hayToks[t] > 0 {
				h[t] = true
				score += w
			}
		}
		if score < 2 {
			continue
		}
		hits := make([]string, 0, len(h))
		for t := range h {
			hits = append(hits, t)
		}
		sort.Strings(hits)
		cands = append(cands, cand{ms: MatchedSkill{Slug: skillSlugOf(sk), Name: sk.Name, Score: score, Hits: hits}})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].ms.Score != cands[j].ms.Score {
			return cands[i].ms.Score > cands[j].ms.Score
		}
		return cands[i].ms.Slug < cands[j].ms.Slug
	})
	if limit <= 0 || limit > len(cands) {
		limit = len(cands)
	}
	out := make([]MatchedSkill, 0, limit)
	for _, c := range cands[:limit] {
		out = append(out, c.ms)
	}
	return out
}

// scoreTokens 把文本打成「token→权重」：拉丁词（长度>2）权重 2，中文二元组权重 1。
// truncate 按 rune 截断（超长加省略号）。
func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// atomicSave 原子写 JSON（tmp + rename，照 conversations/goal 的写法）。
func atomicSave(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func scoreTokens(text string) map[string]int {
	text = strings.ToLower(text)
	toks := map[string]int{}
	// 拉丁词
	cur := strings.Builder{}
	flush := func() {
		if cur.Len() > 3 {
			toks[cur.String()] += 2
		}
		cur.Reset()
	}
	for _, r := range text {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	// 中文二元组
	var cjk []rune
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			cjk = append(cjk, r)
		}
	}
	for i := 0; i+1 < len(cjk); i++ {
		toks[string(cjk[i:i+2])] += 1
	}
	return toks
}

// attachSkills 自动挂技能：按关键词匹配候选技能，命中则把技能名（slug）拼进任务提示前缀。
// 无命中返回原文。会话历史仍存用户原文，这里只影响发给模型的 prompt。
func attachSkills(s *Service, text string) string {
	ms := s.MatchSkills(text, 5)
	if len(ms) == 0 {
		return text
	}
	names := make([]string, 0, len(ms))
	for _, m := range ms {
		names = append(names, m.Name+"（"+m.Slug+"）")
	}
	return "【参考技能】"+strings.Join(names, "、")+"\n\n"+text
}

// ReviewSkill 复盘提炼：把一次成功任务的步骤蒸馏成技能正文（markdown）。
// 只产正文不落盘——落盘走 SkillManager，与白泽自己建技能同一条路。
func (s *Service) ReviewSkill(task string) (string, error) {
	task = strings.TrimSpace(task)
	if task == "" {
		return "", fmt.Errorf("复盘需要任务描述")
	}
	goal := "请复盘下面这次任务，把可复用的操作步骤提炼成一份技能正文。" + "\n" +
		"要求：直接给 Markdown 正文（步骤/命令/坑），不要前言后语；" + "\n" +
		"步骤要具体到可照做；只写这次任务里真正用到的东西。" + "\n" + "\n" +
		"任务：" + truncate(task, 1500)
	res, err := s.Run(context.Background(), goal, "chat", "mid", "")
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(res.Text)
	if body == "" {
		return "", fmt.Errorf("复盘没有产出内容")
	}
	return truncate(body, 4000), nil
}