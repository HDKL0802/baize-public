package agentsvc

// 会话层（主子对话，m03608 方向④）：
// 主对话绑强多模态 Agent（走默认通道），子对话按方向派单（recipe=方向，
// Router 按 kinds 选通道）。会话历史独立落盘 conversations.json，
// 与 agentrt 的运行记录（runs）互引用 runId。

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Conversation 一次会话（主对话或某方向的子对话）
type Conversation struct {
	ID          string                   `json:"id"`
	Direction   string                   `json:"direction"` // 主 / 汇编 / 写作 ...
	Title       string                   `json:"title"`
	ParentID    string                   `json:"parentId,omitempty"`
	CreatedAt   int64                    `json:"createdAt"`
	UpdatedAt   int64                    `json:"updatedAt"`
	MessageCount int                     `json:"messageCount"`
	Messages    []ConversationMessage    `json:"messages,omitempty"` // OpenConversation 才带
}

// ConversationMessage 一条消息
type ConversationMessage struct {
	ID        string `json:"id"`
	Role      string `json:"role"` // user | assistant
	Text      string `json:"text"`
	RunID     string `json:"runId,omitempty"`
	Direction string `json:"direction,omitempty"`
	IsFeed    bool   `json:"isFeed,omitempty"` // 回传消息（子会话结果汇入主对话）
	CreatedAt int64  `json:"createdAt"`
}

// conversationFile 落盘格式
type conversationFile struct {
	Conversations []Conversation `json:"conversations"`
}

func (s *Service) conversationPath() string {
	return filepath.Join(s.dataDir, "conversations.json")
}

// loadConversations 读会话文件；不存在则建主对话。
func (s *Service) loadConversations() []Conversation {
	var f conversationFile
	if b, err := os.ReadFile(s.conversationPath()); err == nil {
		_ = json.Unmarshal(b, &f)
	}
	if len(f.Conversations) == 0 {
		now := time.Now().UnixMilli()
		f.Conversations = []Conversation{{
			ID: "conv-main", Direction: "主", Title: "主对话",
			CreatedAt: now, UpdatedAt: now,
		}}
		s.saveConversationsLocked(f.Conversations)
	}
	return f.Conversations
}

func (s *Service) saveConversationsLocked(convs []Conversation) {
	f := conversationFile{Conversations: convs}
	if b, err := json.MarshalIndent(f, "", "  "); err == nil {
		tmp := s.conversationPath() + ".tmp"
		if err := os.WriteFile(tmp, b, 0o644); err == nil {
			_ = os.Rename(tmp, s.conversationPath())
		}
	}
}

// Conversations 列出全部会话（不含消息体，列表轻）
func (s *Service) Conversations() []Conversation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	convs := s.loadConversations()
	out := make([]Conversation, 0, len(convs))
	for _, c := range convs {
		c.Messages = nil
		out = append(out, c)
	}
	return out
}

// OpenConversation 取一个会话（含消息）
func (s *Service) OpenConversation(id string) (*Conversation, error) {
	s.mu.RLock()
	convs := s.loadConversations()
	s.mu.RUnlock()
	for i := range convs {
		if convs[i].ID == id {
			return &convs[i], nil
		}
	}
	return nil, fmt.Errorf("会话不存在：%s", id)
}

// CreateConversation 新建子对话（direction=方向名，如「汇编」）
func (s *Service) CreateConversation(direction, title, parentID string) (Conversation, error) {
	direction = strings.TrimSpace(direction)
	if direction == "" {
		return Conversation{}, fmt.Errorf("方向不能为空")
	}
	now := time.Now().UnixMilli()
	id := "conv-" + randomToken(8)
	conv := Conversation{
		ID: id, Direction: direction, Title: strings.TrimSpace(title),
		ParentID: parentID, CreatedAt: now, UpdatedAt: now,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	convs := s.loadConversations()
	convs = append(convs, conv)
	s.saveConversationsLocked(convs)
	return conv, nil
}

// appendConvMessage 往会话里追加一条消息
func (s *Service) appendConvMessage(convID, role, text, direction, runID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	convs := s.loadConversations()
	for i := range convs {
		if convs[i].ID != convID {
			continue
		}
		msg := ConversationMessage{
			ID: randomToken(6), Role: role, Text: text,
			Direction: direction, RunID: runID,
			CreatedAt: time.Now().UnixMilli(),
		}
		convs[i].Messages = append(convs[i].Messages, msg)
		convs[i].MessageCount = len(convs[i].Messages)
		convs[i].UpdatedAt = msg.CreatedAt
		s.saveConversationsLocked(convs)
		return nil
	}
	return fmt.Errorf("会话不存在：%s", convID)
}

// ChildrenOf 列出某会话的直接子会话（消息体不带，列表轻）
func (s *Service) ChildrenOf(parentID string) []Conversation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	convs := s.loadConversations()
	out := make([]Conversation, 0)
	for _, c := range convs {
		if c.ParentID == parentID {
			c.Messages = nil
			out = append(out, c)
		}
	}
	return out
}

// FeedToParent 把子会话的最新助手回复「回传」进父会话（主对话）。
// 主 Agent 由此看到各方向子会话的产出，形成主→子→主闭环。
func (s *Service) FeedToParent(parentID, childID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	convs := s.loadConversations()
	var parent, child *Conversation
	for i := range convs {
		switch convs[i].ID {
		case parentID:
			cc := convs[i]
			parent = &cc
		case childID:
			cc := convs[i]
			child = &cc
		}
	}
	if parent == nil {
		return fmt.Errorf("父会话不存在：%s", parentID)
	}
	if child == nil {
		return fmt.Errorf("子会话不存在：%s", childID)
	}
	var lastText string
	for i := len(child.Messages) - 1; i >= 0; i-- {
		if child.Messages[i].Role == "assistant" && child.Messages[i].Text != "" {
			lastText = child.Messages[i].Text
			break
		}
	}
	if lastText == "" {
		return fmt.Errorf("子会话还没有助手回复，先跑一轮再回传")
	}
	if len(lastText) > 800 {
		lastText = lastText[:800] + "…"
	}
	msg := ConversationMessage{
		Role: "assistant", Direction: child.Direction, IsFeed: true,
		Text: fmt.Sprintf("【回传·%s】%s\n%s", child.Direction, child.Title, lastText),
		CreatedAt: time.Now().UnixMilli(),
	}
	convs = appendConvMessageLocked(convs, parent.ID, msg)
	s.saveConversationsLocked(convs)
	return nil
}

// appendConvMessageLocked 追加消息（调用方持锁）
func appendConvMessageLocked(convs []Conversation, convID string, msg ConversationMessage) []Conversation {
	for i := range convs {
		if convs[i].ID != convID {
			continue
		}
		convs[i].Messages = append(convs[i].Messages, msg)
		convs[i].MessageCount = len(convs[i].Messages)
		convs[i].UpdatedAt = msg.CreatedAt
		return convs
	}
	return convs
}

// DeleteConversation 删除会话；主对话不可删；被删会话的子会话挂回主对话。
func (s *Service) DeleteConversation(id string) error {
	if id == "conv-main" {
		return fmt.Errorf("主对话不可删除")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	convs := s.loadConversations()
	out := convs[:0]
	for _, c := range convs {
		if c.ID == id {
			continue
		}
		if c.ParentID == id {
			c.ParentID = "conv-main"
		}
		out = append(out, c)
	}
	s.saveConversationsLocked(out)
	return nil
}

// RunInConversation 在指定会话里跑一轮：用户消息 → agent 运行 → 助手回复落会话。
// recipe=方向（Router 按 kinds 选通道；「主」走默认 chat 路由）。
func (s *Service) RunInConversation(ctx context.Context, convID, text, strictness, provider string) (string, error) {
	conv, err := s.OpenConversation(convID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("消息不能为空")
	}
	recipe := conv.Direction
	if recipe == "主" || recipe == "" {
		recipe = "chat"
	}
	if err := s.appendConvMessage(convID, "user", text, conv.Direction, ""); err != nil {
		return "", err
	}
	// 自动挂技能（item 20 闭环）：按关键词匹配候选技能，命中则把技能名挂进任务提示（历史仍存用户原文）。
	goal := attachSkills(s, text)
	res, err := s.Run(ctx, goal, recipe, strictness, provider)
	if err != nil {
		_ = s.appendConvMessage(convID, "assistant", "运行失败："+err.Error(), conv.Direction, "")
		return "", err
	}
	_ = s.appendConvMessage(convID, "assistant", res.Text, conv.Direction, res.RunID)
	return res.Text, nil
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())[:n]
	}
	return hex.EncodeToString(b)
}