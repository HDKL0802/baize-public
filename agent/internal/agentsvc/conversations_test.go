package agentsvc

import (
	"os"
	"path/filepath"
	"strings"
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
// 0.8.7：回传闭环 + 会话树 + 删除。
func TestFeedTreeAndDelete(t *testing.T) {
	dir := t.TempDir()
	s := &Service{dataDir: dir}

	sub, err := s.CreateConversation("汇编", "子A", "conv-main")
	if err != nil {
		t.Fatalf("建子对话失败：%v", err)
	}
	if err := s.appendConvMessage(sub.ID, "user", "干一下", "汇编", ""); err != nil {
		t.Fatalf("追加 user 失败：%v", err)
	}
	if err := s.appendConvMessage(sub.ID, "assistant", "汇编结果：ok", "汇编", ""); err != nil {
		t.Fatalf("追加 assistant 失败：%v", err)
	}

	// 回传前主对话应无回传消息
	if err := s.FeedToParent("conv-main", sub.ID); err != nil {
		t.Fatalf("回传失败：%v", err)
	}
	main, err := s.OpenConversation("conv-main")
	if err != nil {
		t.Fatalf("打开主对话失败：%v", err)
	}
	if len(main.Messages) != 1 || !main.Messages[0].IsFeed || main.Messages[0].Direction != "汇编" {
		t.Fatalf("主对话应恰好一条回传消息：%+v", main.Messages)
	}
	if !strings.Contains(main.Messages[0].Text, "【回传·汇编】子A") {
		t.Fatalf("回传文案不对：%s", main.Messages[0].Text)
	}

	// 没有助手回复的子会话不能回传
	empty, _ := s.CreateConversation("写作", "子B", "conv-main")
	if err := s.FeedToParent("conv-main", empty.ID); err == nil {
		t.Fatal("空子会话回传应报错")
	}

	// 子会话列表
	kids := s.ChildrenOf("conv-main")
	if len(kids) != 2 {
		t.Fatalf("应有两个子会话，got %d", len(kids))
	}

	// 主对话不可删
	if err := s.DeleteConversation("conv-main"); err == nil {
		t.Fatal("主对话删除应报错")
	}
	// 孙会话：删父会话后应挂回主对话（不产生孤儿）
	grand, err := s.CreateConversation("清理", "孙C", sub.ID)
	if err != nil {
		t.Fatalf("建孙会话失败：%v", err)
	}
	if err := s.DeleteConversation(sub.ID); err != nil {
		t.Fatalf("删子会话失败：%v", err)
	}
	openedGrand, err := s.OpenConversation(grand.ID)
	if err != nil {
		t.Fatalf("孙会话应存活：%v", err)
	}
	if openedGrand.ParentID != "conv-main" {
		t.Fatalf("孙会话应挂回主对话，got parent=%s", openedGrand.ParentID)
	}
	convs := s.Conversations()
	if len(convs) != 3 { // 主对话 + 子B + 孙C
		t.Fatalf("删后应剩三条，got %+v", convs)
	}
}

