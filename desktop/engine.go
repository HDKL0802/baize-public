package main

// 双引擎（用户 m03608）：桌面端可把后端引擎「塞」进前端——
// 不开 NAS 后端也能跑任务（用户旧电脑耗电大、非 24h 开机）。
// 引擎模式：auto=本地引擎活着就用本地，否则远程；remote=强制远程；local=强制本地。
// 本地引擎 = spawn 本机 bzcore 子进程（127.0.0.1:8788），代理层按模式切换目标。

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	engineModeAuto   = "auto"
	engineModeRemote = "remote"
	engineModeLocal  = "local"
	engineLocalAddr  = "http://127.0.0.1:8788"
)

var (
	engineMu   sync.Mutex
	engineProc *exec.Cmd
)

// engineModeNow 当前引擎模式（默认 auto）
func engineModeNow() string {
	cfgMu.RLock()
	m := strings.TrimSpace(cfg.EngineMode)
	cfgMu.RUnlock()
	if m == "" {
		return engineModeAuto
	}
	return m
}

func engineModeSet(m string) error {
	switch m {
	case engineModeAuto, engineModeRemote, engineModeLocal:
	default:
		return fmt.Errorf("不认识的引擎模式：%s（可选 auto/remote/local）", m)
	}
	cfgMu.Lock()
	cfg.EngineMode = m
	saveConfigLocked()
	cfgMu.Unlock()
	return nil
}

// findLocalEngine 找本机 bzcore.exe：exe 同级（bin/bzcore.exe）→ 源码树 core/bin
func findLocalEngine() (string, error) {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "bzcore.exe")
		if fi, e := os.Stat(p); e == nil && !fi.IsDir() {
			return p, nil
		}
	}
	for _, base := range []string{
		filepath.Join("..", "core", "bin", "bzcore.exe"),
		filepath.Join("D:", "xm", "白泽智能体", "core", "bin", "bzcore.exe"),
	} {
		if fi, e := os.Stat(base); e == nil && !fi.IsDir() {
			return base, nil
		}
	}
	return "", fmt.Errorf("本机找不到 bzcore.exe（本地引擎需要它随桌面端分发）")
}

// engineToken 本地引擎令牌：首次生成随机串存配置，之后固定（令牌只在本层用）
func engineToken() string {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if strings.TrimSpace(cfg.EngineToken) == "" {
		cfg.EngineToken = newExtToken()
		saveConfigLocked()
	}
	return cfg.EngineToken
}

var engineHTTP = &http.Client{Timeout: 8 * time.Second}

func engineHTTPClient() *http.Client { return engineHTTP }

// localEngineAlive 本地引擎健康检查（8s 超时）
func localEngineAlive() bool {
	cfgMu.RLock()
	tok := cfg.EngineToken
	cfgMu.RUnlock()
	if tok == "" {
		return false
	}
	req, err := http.NewRequest(http.MethodGet, engineLocalAddr+"/api/health", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Baize-Token", tok)
	resp, err := engineHTTPClient().Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// startLocalEngine 拉起本机 bzcore 子进程（幂等：真的活着才不重复拉）
func startLocalEngine() error {
	engineMu.Lock()
	defer engineMu.Unlock()
	if engineProc != nil && engineProc.Process != nil && localEngineAlive() {
		return nil
	}
	// 句柄还在但引擎已死（端口冲突/崩溃秒退）：清掉重拉
	if engineProc != nil && engineProc.Process != nil {
		_ = engineProc.Process.Kill()
		engineProc = nil
	}
	exe, err := findLocalEngine()
	if err != nil {
		return err
	}
	tok := engineToken()
	dataDir := filepath.Join(dataDir(), "engine-data")
	_ = os.MkdirAll(dataDir, 0o755)
	cmd := exec.Command(exe, "--addr", "127.0.0.1:8788", "--data", dataDir, "--token", tok)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("拉起本地引擎失败：%v", err)
	}
	engineProc = cmd
	log.Printf("[双引擎] 本地引擎已启动：%s（数据目录 %s）", exe, dataDir)
	for i := 0; i < 30; i++ {
		if localEngineAlive() {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	// 15s 没就绪：杀掉清句柄，下次调用能重新拉（不留僵尸句柄）
	if engineProc != nil && engineProc.Process != nil {
		_ = engineProc.Process.Kill()
	}
	engineProc = nil
	return fmt.Errorf("本地引擎启动了但 15s 内没就绪（看 %s 的日志）", dataDir)
}

// engineTarget 代理目标：按模式解析出 (baseURL, token, isLocal)
// auto = 本地引擎活着用它，否则远程；local = 强制本地（拉不起来就报错）；
// remote = 强制远程（等于旧行为）。
func engineTarget(forceLocal bool) (string, string, bool, error) {
	mode := engineModeNow()
	if forceLocal {
		mode = engineModeLocal
	}
	switch mode {
	case engineModeLocal:
		if err := startLocalEngine(); err != nil {
			return "", "", false, err
		}
		tok := engineToken()
		return engineLocalAddr, tok, true, nil
	case engineModeAuto:
		if localEngineAlive() {
			tok := engineToken()
			return engineLocalAddr, tok, true, nil
		}
	}
	server, token := getConfig()
	if strings.TrimSpace(server) == "" {
		return "", "", false, fmt.Errorf("还没配置后端地址（去「设置」里填）")
	}
	return strings.TrimRight(server, "/"), token, false, nil
}

// engineSnapshot 连接快照：本地引擎接入时拉技能/模型/MCP 计数，只写日志不自动合并
// （避免把用户在远程的改动覆盖成本地旧值）
func engineSnapshot() map[string]any {
	localTok := engineToken()
	if localTok == "" {
		return map[string]any{"ok": false, "error": "本地令牌未生成"}
	}
	out := map[string]any{"ok": true, "counts": map[string]any{}}
	cnt := out["counts"].(map[string]any)
	for _, ep := range []struct{ name, path string }{{"skills", "/api/skills"}, {"providers", "/api/agent/providers"}, {"mcp", "/api/mcp"}} {
		s, err := engineGet(engineLocalAddr+ep.path, localTok)
		if err != nil {
			out["ok"] = false
			out["error"] = "本地引擎拉 " + ep.name + " 失败：" + err.Error()
			return out
		}
		var j any
		_ = json.Unmarshal([]byte(s), &j)
		switch v := j.(type) {
		case map[string]any:
			if a, ok := v["skills"]; ok {
				if arr, ok := a.([]any); ok {
					cnt[ep.name+"_count"] = len(arr)
				}
			} else {
				cnt[ep.name+"_count"] = len(v)
			}
		default:
			cnt[ep.name+"_count"] = 0
		}
	}
	log.Printf("[双引擎] 引擎接入快照：%v", cnt)
	return out
}

func engineGet(url, token string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Baize-Token", token)
	resp, err := engineHTTPClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, e := resp.Body.Read(buf)
		if n > 0 {
			sb.Write(buf[:n])
		}
		if e != nil {
			break
		}
	}
	return sb.String(), nil
}
