// Package agentsvc —— 技能定时自动复盘（item 20 收尾）。
//
// 复盘提炼的人肉闭环（0.8.9）已经可用：手动写一句任务描述 → 蒸馏成技能正文 → 保存。
// 这一轮把它变成无人值守：每天凌晨按 cron 扫 skill_usage.json，把「被调用够多次」
// 的技能自动复盘沉淀成新技能（分类：复盘），不再需要人手动触发。
//
// 设计要点：
//   - 配置独立落盘 skill_autoreview.json（不塞进 config.json：它是「复盘策略」，
//     与定时任务/心跳是并列的一等公民，改动频率不同，混在一起改会互相踩）；
//   - 每轮沉淀条数有上限（maxPerDay），防止一晚刷出几十个复盘技能；
//   - 单个 slug 复盘失败只记日志不中断整轮（复盘失败不该拖垮定时任务本身）；
//   - 复盘正文为空 = 该任务没产出可沉淀的东西，跳过并计数（不当作错误）。

package agentsvc

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"baize/internal/cron"
)

// AutoReviewConfig 定时自动复盘配置（落盘 skill_autoreview.json，原子写）。
type AutoReviewConfig struct {
	Enabled      bool   `json:"enabled"`       // 开关
	EveryExpr    string `json:"everyExpr"`     // cron 表达式（默认 @daily 03:30）
	MinCalls     int    `json:"minCalls"`      // 调用多少次才值得复盘（默认 3）
	MaxPerDay    int    `json:"maxPerDay"`     // 每天最多沉淀几条复盘技能（默认 5）
	LastRunAt    int64  `json:"lastRunAt"`     // 上次扫描时间（毫秒；0 = 未跑过）
	CreatedCount int    `json:"createdCount"`  // 今日已沉淀条数（配合 MaxPerDay 限额）
	LastRunDate  string `json:"lastRunDate"`   // 上次扫描日期（YYYY-MM-DD，跨日重置 CreatedCount）
}

func autoReviewPath(dataDir string) string {
	return filepath.Join(dataDir, "skill_autoreview.json")
}

var defaultAutoReview = AutoReviewConfig{
	Enabled:   false,
	EveryExpr: "@daily 03:30",
	MinCalls:  3,
	MaxPerDay: 5,
}

// loadAutoReview 读配置；文件不存在/损坏按默认值（损坏不静默吞配置：回默认并留日志）。
func (s *Service) loadAutoReview() AutoReviewConfig {
	cfg := defaultAutoReview
	b, err := os.ReadFile(autoReviewPath(s.dataDir))
	if err != nil {
		if !os.IsNotExist(err) {
			s.lg.Warn("读取自动复盘配置失败，按默认值处理", "err", err)
		}
		return cfg
	}
	if json.Unmarshal(b, &cfg) != nil {
		s.lg.Warn("自动复盘配置损坏，按默认值处理", "path", autoReviewPath(s.dataDir))
		return defaultAutoReview
	}
	if cfg.EveryExpr == "" {
		cfg.EveryExpr = defaultAutoReview.EveryExpr
	}
	if cfg.MinCalls <= 0 {
		cfg.MinCalls = defaultAutoReview.MinCalls
	}
	if cfg.MaxPerDay <= 0 {
		cfg.MaxPerDay = defaultAutoReview.MaxPerDay
	}
	return cfg
}

// saveAutoReview 原子写配置（tmp + rename）。
func (s *Service) saveAutoReview(cfg AutoReviewConfig) error {
	return atomicSave(autoReviewPath(s.dataDir), cfg)
}

// AutoReviewConfigGet 当前配置（界面读）。
func (s *Service) AutoReviewConfigGet() AutoReviewConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadAutoReview()
}

// AutoReviewConfigSet 改配置（界面写）：校验表达式 → 落盘 → 通知调度器重排。
func (s *Service) AutoReviewConfigSet(cfg AutoReviewConfig) error {
	if strings.TrimSpace(cfg.EveryExpr) == "" {
		cfg.EveryExpr = defaultAutoReview.EveryExpr
	}
	if _, err := cron.Parse(cfg.EveryExpr); err != nil {
		return fmt.Errorf("cron 表达式不合法：%w", err)
	}
	if cfg.MinCalls < 0 {
		cfg.MinCalls = 0
	}
	if cfg.MaxPerDay < 0 {
		cfg.MaxPerDay = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.saveAutoReview(cfg); err != nil {
		return fmt.Errorf("保存自动复盘配置失败：%w", err)
	}
	if s.sched != nil {
		s.sched.scheduleAutoReviewNow()
	}
	return nil
}

// AutoReviewState 界面展示状态：配置 + 下次触发时间（毫秒）。
type AutoReviewState struct {
	AutoReviewConfig
	NextAt        int64  `json:"nextAt"`         // 下次触发（毫秒；0 = 未排上/未启用）
	ExprText      string `json:"exprText"`       // 表达式人话描述
	ParseErr      string `json:"parseErr"`       // 表达式解析错误（如有）
	UsagesTotal   int    `json:"usagesTotal"`    // 调用记录总数
	EligibleSlugs int    `json:"eligibleSlugs"`  // 本轮够 MinCalls 的 slug 数
}

// AutoReviewState 当前自动复盘状态（控制台展示用）。
func (s *Service) AutoReviewState() AutoReviewState {
	st := AutoReviewState{}
	cfg := s.AutoReviewConfigGet()
	st.AutoReviewConfig = cfg
	st.UsagesTotal = len(s.SkillUsages())
	st.EligibleSlugs = s.eligibleSlugs(cfg.MinCalls)
	if !cfg.Enabled {
		return st
	}
	sched, err := cron.Parse(cfg.EveryExpr)
	if err != nil {
		st.ParseErr = err.Error()
		return st
	}
	st.ExprText = sched.Describe()
	// 优先用调度器已排好的时刻（和 tick 同一口径）；调度器没装配时自己算一次
	next := time.Time{}
	if s.sched != nil {
		s.sched.mu.Lock()
		if s.sched.arParsed != nil && !s.sched.arNext.IsZero() {
			next = s.sched.arNext
		}
		s.sched.mu.Unlock()
	}
	if next.IsZero() {
		next, err = sched.Next(time.Now())
		if err != nil {
			st.ParseErr = err.Error()
			return st
		}
	}
	st.NextAt = next.UnixMilli()
	return st
}

// reviewDescription 从任务文本提炼一句话描述（front-matter description 用）：
// 取第一句、按 rune 截断到 55 字、补句号。描述是 MatchSkills 的命中源——
// 复盘技能能不能被下次相似任务自动挂载，全看这一句写得准不准。
func reviewDescription(task string) string {
	task = strings.TrimSpace(task)
	if task == "" {
		return "复盘沉淀的技能。"
	}
	cut := task
	for _, sep := range []string{"。", "！", "？", "；", "\n"} {
		if i := strings.Index(cut, sep); i > 0 {
			cut = cut[:i+len(sep)]
			break
		}
	}
	r := []rune(cut)
	const maxRunes = 55
	if len(r) > maxRunes {
		cut = string(r[:maxRunes]) + "…"
	}
	if !strings.HasSuffix(cut, "。") && !strings.HasSuffix(cut, "…") {
		cut += "。"
	}
	return cut
}

// wrapReviewContent 把蒸馏正文包成合法 SKILL.md（front-matter name/description + 正文）。
// skills.Manager.Create 强制要求 front-matter 齐全（validateFrontmatter），
// 裸正文会被拒：「front-matter 里必须有 name 字段」——复盘技能就落不了盘。
func WrapReviewContent(slug, task, body string) string {
	return fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n%s", slug, reviewDescription(task), strings.TrimRight(body, "\n")+"\n")
}

// eligibleSlugs 统计调用次数 ≥ minCalls 的技能数（界面预览用）。
func (s *Service) eligibleSlugs(minCalls int) int {
	counts := map[string]int{}
	for _, u := range s.SkillUsages() {
		counts[u.Slug]++
	}
	n := 0
	for _, c := range counts {
		if c >= minCalls {
			n++
		}
	}
	return n
}

// RunAutoReview 跑一轮自动复盘（调度器到点调；也可手动触发）。
//
// 流程：读 skill_usage.json → 按 slug 聚合调用次数 → 未到 MinCalls 跳过 →
// 每 slug 用最近一条任务的 Task 作输入调 ReviewSkill → 正文非空且当日未超额 →
// SkillManager().Create 沉淀为 review-<日期>-<随机> 分类「复盘」（与人工复盘端点同口径）。
// 单 slug 失败只记日志；整轮结束写回 lastRunAt/createdCount/lastRunDate。
func (s *Service) RunAutoReview() error {
	cfg := s.AutoReviewConfigGet()
	if !cfg.Enabled {
		return fmt.Errorf("自动复盘未启用")
	}
	m := s.SkillManager()
	if m == nil {
		return fmt.Errorf("技能库没启用")
	}
	// 跨日重置今日计数
	today := time.Now().Format("2006-01-02")
	if cfg.LastRunDate != today {
		cfg.LastRunDate = today
		cfg.CreatedCount = 0
	}

	// 按 slug 聚合：取每个 slug 最近一条 usage（与人工复盘同口径：复盘最近一次任务）
	latest := map[string]SkillUsage{}
	for _, u := range s.SkillUsages() {
		if cur, ok := latest[u.Slug]; !ok || u.CreatedAt > cur.CreatedAt {
			latest[u.Slug] = u
		}
	}
	counts := map[string]int{}
	for _, u := range s.SkillUsages() {
		counts[u.Slug]++
	}

	// 排序保证顺序稳定（slug 字典序，日志可复现）
	slugs := make([]string, 0, len(latest))
	for slug := range latest {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)

	created := 0
	failed := 0
	for _, slug := range slugs {
		if counts[slug] < cfg.MinCalls {
			continue
		}
		if cfg.MaxPerDay > 0 && created >= cfg.MaxPerDay {
			s.lg.Info("自动复盘达到当日上限，跳过剩余", "created", created, "max", cfg.MaxPerDay)
			break
		}
		u := latest[slug]
		body, err := s.ReviewSkill(u.Task)
		if err != nil {
			s.lg.Warn("自动复盘单技能失败，跳过", "slug", slug, "err", err)
			failed++
			continue
		}
		if strings.TrimSpace(body) == "" {
			continue
		}
		// 新建复盘技能：目录名 review-<日期>-<随机3位>（与人工复盘端点同口径）。
		// 蒸馏正文是裸 Markdown，包一层 front-matter 才能过 Create 的校验；
		// description 取自该技能最近一次任务的首句——MatchSkills 靠它自动挂载。
		newSlug := "review-" + time.Now().Format("20060102") + "-" + RandomSuffix(3)
		content := WrapReviewContent(newSlug, u.Task, body)
		// 分类用 ASCII（validateCategory 强制：小写字母/数字/连字符/点/下划线）——
		// 中文分类「复盘」会被拒，0.8.9 起复盘技能就死在这道门上。
		if _, err := m.Create(newSlug, "review", content); err != nil {
			s.lg.Warn("自动复盘沉淀失败", "slug", newSlug, "err", err)
			failed++
			continue
		}
		created++
		s.lg.Info("自动复盘沉淀技能", "slug", newSlug, "source", slug, "calls", counts[slug])
	}

	// 写回运行状态（无论成败：lastRunAt 记的是「扫过了」，失败原因进日志）
	cfg.CreatedCount = created
	cfg.LastRunAt = time.Now().UnixMilli()
	cfg.LastRunDate = today
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.saveAutoReview(cfg); err != nil {
		s.lg.Warn("自动复盘状态落盘失败", "err", err)
		return err
	}
	s.lg.Info("自动复盘一轮完成", "created", created, "failed", failed, "checked", len(slugs))
	if failed > 0 {
		return fmt.Errorf("本轮 %d 个技能复盘失败", failed)
	}
	return nil
}
