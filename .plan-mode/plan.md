# 白泽大功能包 0.8.5：本轮=删头像区 + 双引擎第一刀

## 目标
按用户 m03608 五方向，本轮先落两块：③删侧栏品牌区（App.vue）；②双引擎第一刀=桌面端本地引擎（spawn bzcore）+ 代理目标可切换 + 顶栏引擎指示 + 连接时同步快照。主子对话/评分图/多引擎 P2P/手机轻量引擎排下一轮。

## 步骤
1. 版本号 0.8.3→0.8.4 已发（上一轮）；本轮 0.8.4→0.8.5：desktop/device_windows.go:37、agent 5 处 Go 常量 + RELEASE_NOTES。
2. 删头像区：App.vue 删 bz-brand（白泽/个人智能体），CSS 同步收窄。
3. 双引擎核心：desktop/engine.go——EngineMode(auto/remote/local)、探测本地 bzcore（exe 同级 bzcore.exe 或 core/bin）、spawn 子进程（--addr 127.0.0.1:8788 --data <桌面数据目录>/engine-data）、健康检查 8s、失败回退远程。
4. 代理可切换：/api/be/* 按 EngineMode 路由（remote=原逻辑；local=127.0.0.1:8788；auto=本地活着用本地否则远程）。
5. 顶栏指示：App.vue 顶栏加引擎徽标（本地引擎/远程后端/自动），conn.js 加 pollEngine（GET /api/local/engine）。
6. 设置页：webui SettingsView 加「引擎模式」切换（GET/POST /api/local/engine）。
7. 同步快照：本地引擎连接时拉 /api/skills、/api/providers、/api/mcp 与远程比对，差异写日志（不做自动合并，避免覆盖）。
8. 验证：go build + go test desktop；webui 构建；真机桌面跑（本地引擎 spawn、切换、断开后端仍可跑任务）。
9. 打包发布：build.ps1 → setup.exe；commit 推 origin+public；tag backend/desktop-v0.8.5；三件套归档；交接文档。

## 验收检查

- C1: 头像区已删
  run: Select-String -Path 'D:\xm\白泽智能体\desktop\webui\src\App.vue' -Pattern 'bz-brand|个人智能体'
  expect: 0 命中
- C2: 桌面构建通过
  run: powershell -File D:\xm\白泽智能体\desktop\build.ps1
  expect: OK -> desktop\bin\baize-desktop.exe
- C3: 本地引擎可 spawn
  run: desktop\bin\baize-desktop.exe --engine-mode local（真机跑，看 desktop.log）
  expect: 日志含「本地引擎已启动」，GET /api/local/engine 返回 mode=local
- C4: 双端测试
  run: cd D:\xm\白泽智能体\desktop; go test ./...
  expect: ok（新增 engine_test.go 覆盖模式切换）
- C5: 推送+tag
  run: git push origin main; git push origin v0.8.5（双仓）
  expect: exit 0

## 风险
- 本地引擎与远程后端同时在线时数据分叉 → 只同步快照+日志提示，不自动合并（避免覆盖用户数据）。
- bzcore.exe 需随桌面分发（build.ps1 拷贝 core/bin/bzcore.exe 到 bin/），体积 +20MB。
- 0.8.5 未含主子对话/评分图/P2P，用户已知（分轮交付）。