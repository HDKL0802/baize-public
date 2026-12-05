# 白泽 0.8.6：主子对话第一刀（方向④首切片）

## 目标
m03608 方向④：主对话绑强多模态 Agent，子对话按方向派单，模型适合度雷达图。本轮做后端会话层+派单+模型统计 API，前端会话视图+雷达图页。多引擎 P2P/手机轻量引擎仍排后面。

## 步骤
1. agentsvc/conversations.go（新）：Conversation{ID,Direction,Title,ParentID,CreatedAt,Messages[]} 存储（内存+dataDir/conversations.json 落盘，原子写）；API：GET/POST /api/agent/conversations、GET /api/agent/conversations/{id}、POST .../message（追加用户消息→a.Run(goal=text, recipe=direction)→追加助手回复）。主对话=内置一条 direction=主 的会话。
2. agentsvc/models.go（新）：ModelStats 从 runs.Store 聚合 (provider/model → 次数/成功率/平均步数/平均耗时/平均token/覆盖方向数)；GET /api/agent/models/stats。
3. 前端 ConversationsView.vue：左列会话（主对话置顶，方向标签色块），右侧消息流+输入框；「派单」按钮选方向→新建子会话并把当前消息作为 goal 派过去（POST conversations + message）。router.js 加路由。
4. 前端 ModelsView.vue：每模型一张八边形雷达图（原生 canvas，维度=成功率/速度/步数效率/token效率/工具密度/方向覆盖），下方明细表。
5. 版本 0.8.5→0.8.6：device_windows.go:37、agent Version、RELEASE_NOTES。
6. 验证：go build/test（agent+desktop）；vite 构建；真机虚拟屏跑一遍（建子会话→派单→出回复；雷达图有数据）。
7. 发布：build-installer.ps1 → setup.exe；commit 推双仓；tag backend/desktop-v0.8.6；归档；交接文档。

## 验收检查
- C1: 会话 API 通
  run: curl POST /api/agent/conversations {direction:汇编,title:测试} → GET list 含新会话
  expect: 201/200 且 list 含 direction=汇编
- C2: 派单出回复
  run: POST conversations/{id}/message {text:列出当前目录} → result.text 非空
  expect: 消息流含 user+assistant 两条
- C3: 模型统计
  run: GET /api/agent/models/stats → 每个 provider 一条统计
  expect: JSON 数组非空
- C4: go test
  run: cd agent; go test ./internal/agentsvc ./internal/httpapi
  expect: ok
- C5: 双仓推送+tag
  run: git push origin main; git push origin v0.8.6（双仓）
  expect: exit 0

## 风险
- 会话存储落盘 JSON：并发写用锁+原子替换，避免半写文件。
- radar 数据初期稀疏（运行少）→ 页面显示「数据积累中」占位，不画空图。
- 子会话 Run 走同一审批队列，审批体验与主对话一致。