package agentsvc

// 持续目标循环（/goal，m03608 方向④配套）：像真人一样持续推进一个目标。
// 每推进一次 = 跑一轮 Agent（目标 + 历次进展注记），产出的摘要并进注记，
// 目标完成或用户叫停为止。目标落盘 goals.json（原子写），重启不丢。

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Goal 一个持续目标
type Goal struct {
	ID        string `json:"id"`
	Title     string `json:"title"` // 目标一句话
	Note      string `json:"note"`  // 进展注记（历次推进摘要累积）
	Status    string `json:"status"` // active | paused | done
	MaxRuns   int    `json:"maxRuns"`  // 0 = 不限次数
	RunCount  int    `json:"runCount"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

type goalFile struct {
	Goals []Goal `json:"goals"`
}

func (s *Service) goalPath() string {
	return filepath.Join(s.dataDir, "goals.json")
}

func (s *Service) loadGoals() []Goal {
	var f goalFile
	if b, err := os.ReadFile(s.goalPath()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	return f.Goals
}

func (s *Service) saveGoalsLocked(goals []Goal) {
	f := goalFile{Goals: goals}
	if b, err := json.MarshalIndent(f, "", "  "); err == nil {
		tmp := s.goalPath() + ".tmp"
		if err := os.WriteFile(tmp, b, 0o644); err == nil {
			_ = os.Rename(tmp, s.goalPath())
		}
	}
}

// CreateGoal 新建目标
func (s *Service) CreateGoal(title string, maxRuns int) (Goal, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Goal{}, fmt.Errorf("目标不能为空")
	}
	if maxRuns < 0 {
		maxRuns = 0
	}
	now := time.Now().UnixMilli()
	g := Goal{
		ID: "goal-" + randomToken(8), Title: title, Status: "active",
		MaxRuns: maxRuns, CreatedAt: now, UpdatedAt: now,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	goals := s.loadGoals()
	goals = append(goals, g)
	s.saveGoalsLocked(goals)
	return g, nil
}

// Goals 列出全部目标
func (s *Service) Goals() []Goal {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadGoals()
}

// GetGoal 取一个目标
func (s *Service) GetGoal(id string) (Goal, error) {
	s.mu.RLock()
	convs := s.loadGoals()
	s.mu.RUnlock()
	for _, g := range convs {
		if g.ID == id {
			return g, nil
		}
	}
	return Goal{}, fmt.Errorf("目标不存在：%s", id)
}

// SetGoalStatus 改状态（active | paused | done）
func (s *Service) SetGoalStatus(id, status string) error {
	status = strings.TrimSpace(status)
	if status != "active" && status != "paused" && status != "done" {
		return fmt.Errorf("状态只能是 active / paused / done")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	goals := s.loadGoals()
	for i := range goals {
		if goals[i].ID == id {
			goals[i].Status = status
			goals[i].UpdatedAt = time.Now().UnixMilli()
			s.saveGoalsLocked(goals)
			return nil
		}
	}
	return fmt.Errorf("目标不存在：%s", id)
}

// AdvanceGoal 推进一次：跑一轮 Agent，产出摘要并进注记。
// 目标文本 = 目标 + 历次进展（让 Agent 知道上次干到哪了）。
func (s *Service) AdvanceGoal(ctx context.Context, id string) (string, error) {
	g, err := s.GetGoal(id)
	if err != nil {
		return "", err
	}
	if g.Status == "paused" {
		return "", fmt.Errorf("目标已暂停，先恢复再推进")
	}
	if g.Status == "done" {
		return "", fmt.Errorf("目标已完成")
	}
	prompt := g.Title
	if strings.TrimSpace(g.Note) != "" {
		prompt += "\n\n【进展注记】\n" + g.Note
	}
	res, err := s.Run(ctx, prompt, "chat", "mid", "")
	if err != nil {
		return "", err
	}
	reply := strings.TrimSpace(res.Text)
	if reply == "" {
		reply = "(空回复)"
	}
	if len(reply) > 500 {
		reply = reply[:500] + "…"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	goals := s.loadGoals()
	for i := range goals {
		if goals[i].ID != id {
			continue
		}
		seg := fmt.Sprintf("#%d %s", goals[i].RunCount+1, reply)
		if goals[i].Note == "" {
			goals[i].Note = seg
		} else {
			goals[i].Note += "\n\n" + seg
		}
		goals[i].RunCount++
		goals[i].UpdatedAt = time.Now().UnixMilli()
		if goals[i].MaxRuns > 0 && goals[i].RunCount >= goals[i].MaxRuns {
			goals[i].Status = "done"
		}
		s.saveGoalsLocked(goals)
		return reply, nil
	}
	return "", fmt.Errorf("目标不存在：%s", id)
}

// DeleteGoal 删除目标
func (s *Service) DeleteGoal(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	goals := s.loadGoals()
	out := goals[:0]
	for _, g := range goals {
		if g.ID == id {
			continue
		}
		out = append(out, g)
	}
	if len(out) == len(goals) {
		return fmt.Errorf("目标不存在：%s", id)
	}
	s.saveGoalsLocked(out)
	return nil
}