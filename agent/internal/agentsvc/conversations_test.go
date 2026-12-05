package agentsvc

import (
	"os"
	"path/filepath"
	"testing"
)

// 会话层文件层测试：主对话自动建、子对话挂上、消息追加落盘。
func TestConversationFileLayer(t *testing.T) {
	dir := t.TempDir()
	s := &Service{dataDir: dir}

	convs := s.Conversations()
	if len(convs) != 1 || convs[0].ID != "conv-main" {
		t.Fatalf("首次应自动建主对话，got %+v", convs)
	}

	sub, err := s.CreateConversation("汇编", "白泽项目汇编", "conv-main")
	if err != nil {
		t.Fatalf("建子对话失败：%v", err)
	}
	if sub.Direction != "汇编" || sub.ParentID != "conv-main" {
		t.Fatalf("子对话字段不对：%+v", sub)
	}

	if err := s.appendConvMessage(sub.ID, "user", "整理一下汇编", "汇编", ""); err != nil {
		t.Fatalf("追加消息失败：%v", err)
	}
	opened, err := s.OpenConversation(sub.ID)
	if err != nil {
		t.Fatalf("打开会话失败：%v", err)
	}
	if opened.MessageCount != 1 || opened.Messages[0].Text != "整理一下汇编" {
		t.Fatalf("消息未落盘：%+v", opened.Messages)
	}

	if _, err := os.Stat(filepath.Join(dir, "conversations.json")); err != nil {
		t.Fatalf("conversations.json 未落盘：%v", err)
	}

	if _, err := s.OpenConversation("conv-nope"); err == nil {
		t.Fatal("不存在的会话应报错")
	}
}