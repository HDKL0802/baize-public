package agentsvc

import (
	"os"
	"path/filepath"
	"testing"
)

// 持续目标文件层测试：立目标、落盘、状态流转、删除。
func TestGoalFileLayer(t *testing.T) {
	dir := t.TempDir()
	s := &Service{dataDir: dir}

	if gs := s.Goals(); len(gs) != 0 {
		t.Fatalf("空库应无目标，got %+v", gs)
	}

	g, err := s.CreateGoal("把待办整理成三档", 3)
	if err != nil {
		t.Fatalf("立目标失败：%v", err)
	}
	if g.Status != "active" || g.MaxRuns != 3 {
		t.Fatalf("目标字段不对：%+v", g)
	}

	if _, err := s.CreateGoal("  ", 0); err == nil {
		t.Fatal("空目标应报错")
	}

	if _, err := s.GetGoal(g.ID); err != nil {
		t.Fatalf("取目标失败：%v", err)
	}
	if _, err := s.GetGoal("goal-nope"); err == nil {
		t.Fatal("不存在的目标应报错")
	}

	if err := s.SetGoalStatus(g.ID, "paused"); err != nil {
		t.Fatalf("暂停失败：%v", err)
	}
	if g2, _ := s.GetGoal(g.ID); g2.Status != "paused" {
		t.Fatalf("暂停未落盘：%+v", g2)
	}
	if err := s.SetGoalStatus(g.ID, "bogus"); err == nil {
		t.Fatal("非法状态应报错")
	}

	if err := s.DeleteGoal(g.ID); err != nil {
		t.Fatalf("删目标失败：%v", err)
	}
	if gs := s.Goals(); len(gs) != 0 {
		t.Fatalf("删后应无目标，got %+v", gs)
	}
	if err := s.DeleteGoal(g.ID); err == nil {
		t.Fatal("删不存在的目标应报错")
	}

	if _, err := os.Stat(filepath.Join(dir, "goals.json")); err != nil {
		t.Fatalf("goals.json 未落盘：%v", err)
	}
}