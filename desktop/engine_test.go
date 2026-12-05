package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain 测试绝不碰真实用户配置：cfgPath 指到本测试进程专属的临时文件。
// （此前 TestStartLocalEngine 直接 saveConfigLocked 写全局 desktop.json，
//  把用户后端地址/数据目录/令牌全冲掉——2026-12-05 真机踩坑。）
func TestMain(m *testing.M) {
	cfgPath = filepath.Join(os.TempDir(), fmt.Sprintf("bz-engine-test-%d.json", os.Getpid()))
	code := m.Run()
	_ = os.Remove(cfgPath)
	os.Exit(code)
}

// 双引擎：模式校验 + 远程回退（本地引擎不在测试环境里拉起）
func TestEngineModeSetValidation(t *testing.T) {
	cases := []struct{ in, wantErr string }{
		{engineModeAuto, ""}, {engineModeRemote, ""}, {engineModeLocal, ""},
		{"bogus", "不认识的引擎模式"},
	}
	for _, c := range cases {
		err := engineModeSet(c.in)
		if c.wantErr == "" && err != nil {
			t.Fatalf("mode %q: unexpected err %v", c.in, err)
		}
		if c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)) {
			t.Fatalf("mode %q: want err containing %q, got %v", c.in, c.wantErr, err)
		}
	}
	_ = engineModeSet(engineModeAuto) // 复位
}

func TestEngineTargetRemoteFallback(t *testing.T) {
	setConfig("http://127.0.0.1:59999", "tok123")
	_ = engineModeSet(engineModeRemote)
	base, tok, isLocal, err := engineTarget(false)
	if err != nil {
		t.Fatalf("remote fallback: %v", err)
	}
	if isLocal {
		t.Fatal("expected remote target when no local engine alive")
	}
	if base != "http://127.0.0.1:59999" {
		t.Fatalf("base = %q", base)
	}
	if tok != "tok123" {
		t.Fatalf("token = %q", tok)
	}
	_ = engineModeSet(engineModeAuto) // 复位
}

// 本地引擎真拉起：bzcore.exe 在 core/bin（findLocalEngine 回退路径），
// 数据目录指向临时目录，测试完杀掉子进程并还原用户配置。
func TestStartLocalEngine(t *testing.T) {
	loadConfig() // 测试二进制没跑 main()，cfgPath 由它设置
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read cfg: %v", err)
	}
	tmp := t.TempDir()
	cfgMu.Lock()
	cfg.DataDir = tmp
	saveConfigLocked()
	cfgMu.Unlock()
	defer func() {
		cfgMu.Lock()
		_ = os.WriteFile(cfgPath, b, 0o600)
		cfgMu.Unlock()
	}()

	if err := startLocalEngine(); err != nil {
		t.Fatalf("startLocalEngine: %v", err)
	}
	engineMu.Lock()
	proc := engineProc
	engineMu.Unlock()
	if proc == nil || proc.Process == nil {
		t.Fatal("engineProc not set")
	}
	defer proc.Process.Kill()

	if !localEngineAlive() {
		t.Fatal("local engine not alive after start")
	}
}
