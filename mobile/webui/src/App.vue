<!-- 白泽手机端外壳：底栏四 tab（对话 / 知识库 / 待办 / 更多） -->
<script setup>
import { ref, computed, watchEffect } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { NAV } from './router.js';
import { useStore } from './store.js';
import { bzCoreStatus } from './api.js';

const route = useRoute();
const router = useRouter();
const store = useStore();

const currentTab = computed(() => {
  const name = route.name || '';
  if (name === 'chat') return 'chat';
  if (name === 'kb') return 'kb';
  if (name === 'todo') return 'todo';
  if (['vault', 'settings', 'more', 'plan'].includes(name)) return 'more';
  return 'chat';
});

const isChat = computed(() => (route.name || '') === 'chat');

const deviceStatus = ref(bzCoreStatus());

function switchTab(tab) {
  const map = { chat: '/chat', kb: '/kb', todo: '/todo', more: '/more' };
  router.push(map[tab] || '/chat');
}

const pendingCount = computed(() => store.pendingCount);
const badgeText = computed(() => (pendingCount.value > 99 ? '99+' : String(pendingCount.value)));

// 主题接线：进入页面即按 store 恢复深/浅色
watchEffect(() => {
  const t = store.theme === 'system' ? 'dark' : store.theme;
  document.documentElement.setAttribute('data-theme', t);
});

const ICONS = {
  chat: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3.5l1.6 3.9 3.9 1.6-3.9 1.6L12 14.5l-1.6-3.9L6.5 9l3.9-1.6L12 3.5z"/><path d="M18.5 15l.8 1.9 1.9.8-1.9.8-.8 1.9-.8-1.9-1.9-.8 1.9-.8.8-1.9z"/><path d="M4 15.5h3"/><path d="M4 18.5h5"/></svg>',
  check: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M9 11l3 3L22 4"/><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>',
  book: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/><path d="M9 7h6M9 11h4"/></svg>',
  grid: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="3.5" width="7" height="7" rx="1.5"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.5"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.5"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.5"/></svg>',
};
</script>

<template>
  <div class="m-app">
    <!-- 主内容区 -->
    <main :class="['m-main', { 'is-chat': isChat }]">
      <router-view />
    </main>

    <!-- 底栏 -->
    <nav :class="['m-bottom-nav', { 'is-chat': isChat }]">
      <div class="m-nav-row">
        <button
          v-for="item in NAV"
          :key="item.id"
          :class="['m-nav-item', { on: currentTab === item.id }]"
          @click="switchTab(item.id)"
        >
          <span class="m-nav-bar"></span>
          <span class="m-nav-icon-wrap">
            <span class="m-nav-icon" v-html="ICONS[item.icon] || ICONS.grid"></span>
            <span v-if="item.id === 'todo' && pendingCount > 0" class="m-badge">{{ badgeText }}</span>
          </span>
          <span class="m-nav-label">{{ item.label }}</span>
        </button>
      </div>
      <div v-if="isChat" class="m-nav-disc">内容由 AI 生成，请注意核实</div>
    </nav>

    <!-- 全局 toast -->
    <transition name="toast">
      <div v-if="store.toastMsg" :class="['m-toast', store.toastKind]">{{ store.toastMsg }}</div>
    </transition>
  </div>
</template>

<style>
/* ---------- 墨玉 · 东方蓝图 设计令牌 ---------- */
/* v4「清亮 · 天青」设计令牌：白底天蓝强调、深浅双主题 */
:root, [data-theme="dark"] {
  --bg: #141414; --bg-elev: #171717; --surface: #1f1f1f;
  --surface-2: #232323; --surface-3: #282828;
  --line: rgba(255,255,255,.08); --line-strong: rgba(255,255,255,.14);
  --fg: #ececec; --fg-2: #a0a0a0; --fg-3: #737373;
  --ub: #2a2a2a; --ub-fg: #ececec;
  --accent: #4da3ff; --accent-2: #6cb6ff;
  --accent-soft: rgba(77,163,255,.14); --accent-ink: #08131f;
  --ok: #3fbf87; --warn: #e5a23c; --err: #e5484d;
  --font: "Inter", "PingFang SC", "Microsoft YaHei", "Segoe UI", system-ui, sans-serif;
  --side: #171717;
  /* 0.14.1：顶部渐变绑定强调色 */
  --top-a: color-mix(in srgb, var(--accent) 28%, #161b23);
  --top-b: color-mix(in srgb, var(--accent) 12%, #141414);
  --bot-a: rgba(43,32,23,0); --bot-b: #221a13; --bot-c: #2b2017;
  /* 兼容旧变量 */
  --line-2: var(--line-strong);
  --card-radius: 14px; --ctrl-radius: 10px; --nav-h: 56px;
  --ease-in: cubic-bezier(.2, 0, 0, 1);
  --ease-out: cubic-bezier(.4, 0, 1, 1);
  /* QwenPaw 式补充 token（0.11.0，桌面同款） */
  --ctl-sm: 32px; --ctl-md: 36px; --ctl-lg: 44px;
  --lh-row: 36px; --lh-row-lg: 44px;
  --ease: cubic-bezier(.4,0,.2,1); --dur-fast: 120ms; --dur: 180ms; --dur-slow: 240ms;
  --shadow-sm: 0 1px 2px rgba(18,28,45,.06);
  --shadow-md: 0 6px 18px rgba(18,28,45,.10);
  --ok-bg: rgba(63,191,135,.12); --ok-bd: rgba(63,191,135,.38);
  --warn-bg: rgba(229,162,60,.12); --warn-bd: rgba(229,162,60,.38);
  --err-bg: rgba(229,72,77,.12); --err-bd: rgba(229,72,77,.38);
  --sb-thumb: rgba(220,228,240,.16); --sb-track: transparent;
}
[data-theme="light"] {
  --bg: #f9f8f4; --bg-elev: #f4f2ec; --surface: #ffffff;
  --surface-2: #f0eee8; --surface-3: #e8e6df;
  --line: #eae8e7; --line-strong: rgba(20,20,19,.14);
  --fg: rgba(20,20,19,.88); --fg-2: rgba(20,20,19,.65); --fg-3: rgba(20,20,19,.45);
  --ub: #e8e6df; --ub-fg: rgba(20,20,19,.88);
  --accent: #0a84ff; --accent-2: #3a9bff;
  --accent-soft: rgba(10,132,255,.10); --accent-ink: #ffffff;
  --ok: #22a06b; --warn: #d97706; --err: #e5484d;
  --side: #f4f2ec;
  /* 0.14.1：顶部渐变起点绑定强调色，切换预设时不再与固定冷蓝打架 */
  --top-a: color-mix(in srgb, var(--accent) 24%, #ffffff);
  --top-b: color-mix(in srgb, var(--accent) 10%, #f9f8f4);
  --bot-a: rgba(243,227,212,0); --bot-b: #F3E3D4; --bot-c: #F3D4B5;
  --ctl-sm: 32px; --ctl-md: 36px; --ctl-lg: 44px;
  --lh-row: 36px; --lh-row-lg: 44px;
  --ease: cubic-bezier(.4,0,.2,1); --dur-fast: 120ms; --dur: 180ms; --dur-slow: 240ms;
  --shadow-sm: 0 1px 2px rgba(18,28,45,.06);
  --shadow-md: 0 6px 18px rgba(18,28,45,.10);
  --ok-bg: rgba(34,160,107,.10); --ok-bd: rgba(34,160,107,.35);
  --warn-bg: rgba(217,119,6,.10); --warn-bd: rgba(217,119,6,.35);
  --err-bg: rgba(229,72,77,.10); --err-bd: rgba(229,72,77,.35);
  --sb-thumb: rgba(18,28,45,.14); --sb-track: transparent;
}
::-webkit-scrollbar { width: 8px; height: 8px; }
::-webkit-scrollbar-thumb { background: var(--sb-thumb); border-radius: 8px; }
::-webkit-scrollbar-track { background: var(--sb-track); }

* { box-sizing: border-box; }
html, body, #app { height: 100%; margin: 0; }
body {
  background: var(--bg);
  color: var(--fg);
  font: 14px/1.55 var(--font);
  font-variant-numeric: tabular-nums;
  -webkit-font-smoothing: antialiased;
  overscroll-behavior-y: none;
}
.m-app {
  display: flex;
  flex-direction: column;
  height: 100vh;
  height: 100dvh;
}
.m-main {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 14px 16px calc(var(--nav-h) + env(safe-area-inset-bottom) + 8px);
}
.m-main.is-chat {
  padding: 0;
  overflow: hidden;
}

/* ---------- 底栏 ---------- */
.m-bottom-nav {
  position: fixed;
  bottom: 0; left: 0; right: 0;
  height: calc(var(--nav-h) + env(safe-area-inset-bottom));
  padding: 0 8px env(safe-area-inset-bottom);
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border-top: 1px solid var(--line);
  z-index: 100;
}
.m-nav-row {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: stretch;
  gap: 8px;
}
.m-bottom-nav.is-chat {
  background: transparent;
  border-top-color: transparent;
  height: calc(var(--nav-h) + 24px + env(safe-area-inset-bottom));
}
.m-nav-disc {
  flex: none;
  height: 24px;
  display: flex;
  align-items: center;
  justify-content: center;
  padding-bottom: 6px;
  font-size: 10px;
  letter-spacing: .02em;
  color: var(--fg-3);
}
.m-nav-item {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  padding: 8px 0 6px;
  background: none;
  border: none;
  border-radius: 14px;
  color: var(--fg-3);
  font-size: 10.5px;
  font-weight: 400;
  cursor: pointer;
  position: relative;
  transition: background 150ms cubic-bezier(.2,0,0,1), color 150ms cubic-bezier(.2,0,0,1);
}
.m-nav-item.on { color: var(--accent); font-weight: 600; background: color-mix(in srgb, var(--accent) 7%, transparent); }
.m-nav-bar {
  position: absolute;
  top: 0; left: 50%;
  width: 20px; height: 3px;
  border-radius: 2px;
  background: var(--accent);
  transform: translateX(-50%);
  opacity: 0;
  transition: opacity 120ms var(--ease-in);
}
.m-nav-item.on .m-nav-bar { opacity: 1; }
.m-nav-icon-wrap {
  width: 44px; height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
  position: relative;
  color: inherit;
}
.m-nav-icon { display: flex; align-items: center; justify-content: center; }
.m-nav-icon svg { width: 18px; height: 18px; display: block; }
.m-nav-label { line-height: 1.1; }
.m-badge {
  position: absolute;
  top: 3px; right: 3px;
  min-width: 16px; height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  background: var(--err);
  color: #2B0A08;
  font-size: 10px;
  font-weight: 600;
  line-height: 16px;
  text-align: center;
}

/* ---------- 页头 ---------- */
.m-page-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}
.m-head-text { min-width: 0; }
.m-page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  line-height: 1.3;
  letter-spacing: -.01em;
}
.m-page-sub {
  margin: 2px 0 0;
  font-size: 12px;
  color: var(--fg-3);
  line-height: 1.4;
}
.m-icon-btn {
  flex: none;
  width: 36px; height: 36px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border-radius: 4px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  color: var(--fg-2);
  cursor: pointer;
  position: relative;
  transition: background 120ms var(--ease-in), color 120ms var(--ease-in), border-color 120ms var(--ease-in);
}
.m-icon-btn::after { content: ''; position: absolute; inset: -4px; }
.m-icon-btn.accent { background: var(--accent-soft); border-color: transparent; color: var(--accent); }
.m-icon-btn:active { background: var(--surface-3); color: var(--fg); }
.m-icon-btn svg { width: 18px; height: 18px; display: block; }

/* ---------- 卡片 ---------- */
.m-card {
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--card-radius);
  padding: 14px;
  margin-bottom: 10px;
}
.m-card-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--fg-2);
  margin-bottom: 8px;
  line-height: 1.35;
}

/* ---------- 按钮 ---------- */
.m-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 44px;
  padding: 0 16px;
  border-radius: var(--ctrl-radius);
  border: 1px solid transparent;
  background: var(--accent);
  color: var(--accent-ink);
  font-size: 13px;
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  position: relative;
  transition: background 120ms var(--ease-in), border-color 120ms var(--ease-in), color 120ms var(--ease-in);
}
.m-btn::after { content: ''; position: absolute; inset: -4px; }
.m-btn:active { background: var(--accent-2); }
.m-btn:disabled { opacity: .45; cursor: default; }
.m-btn.ghost {
  height: 36px;
  background: transparent;
  border-color: var(--line-strong);
  color: var(--fg-2);
  font-weight: 500;
}
.m-btn.ghost:active { background: var(--surface-2); }
.m-btn.danger {
  background: var(--err);
  color: #2B0A08;
}
.m-btn.danger:active { background: var(--err); opacity: .88; }
.m-btn.sm { height: 36px; padding: 0 14px; font-size: 12px; }
.m-btn.block { width: 100%; }

/* ---------- 输入 ---------- */
.m-input {
  width: 100%;
  height: 44px;
  padding: 0 12px;
  background: var(--surface-2);
  border: 1px solid var(--line);
  border-radius: var(--ctrl-radius);
  color: var(--fg);
  font: inherit;
  font-size: 14px;
  outline: none;
  transition: border-color 120ms var(--ease-in), box-shadow 120ms var(--ease-in);
}
.m-input::placeholder { color: var(--fg-3); }
.m-input:focus { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
textarea.m-input { height: auto; min-height: 76px; padding: 10px 12px; resize: none; line-height: 1.5; }
.m-input-wrap { position: relative; }
.m-input-wrap .m-input { padding-right: 48px; }
.m-input-act {
  position: absolute;
  top: 0; right: 0;
  width: 44px; height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: none;
  background: none;
  color: var(--fg-3);
  cursor: pointer;
  border-radius: 0 var(--ctrl-radius) var(--ctrl-radius) 0;
}
.m-input-act:active { color: var(--fg); }
.m-input-act svg { width: 18px; height: 18px; }
.m-label {
  display: block;
  font-size: 11px;
  letter-spacing: .08em;
  color: var(--fg-3);
  margin-bottom: 6px;
}
.m-field { margin-bottom: 12px; }

/* ---------- 空状态 ---------- */
.m-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  text-align: center;
  color: var(--fg-3);
  font-size: 12px;
  padding: 40px 0;
}
.m-empty-mark { width: 64px; height: 64px; border-radius: 16px; margin-bottom: 6px; }
.m-empty p { margin: 0; }

/* ---------- 底部弹层 ---------- */
.m-sheet-mask {
  position: fixed;
  inset: 0;
  z-index: 300;
  display: flex;
  align-items: flex-end;
  background: rgba(0, 0, 0, .5);
}
.m-sheet-panel {
  width: 100%;
  max-height: 90vh;
  overflow-y: auto;
  background: var(--surface);
  border-top: 1px solid var(--line-strong);
  border-radius: 12px 12px 0 0;
  padding: 10px 16px calc(16px + env(safe-area-inset-bottom));
}
.m-sheet-handle {
  width: 36px; height: 4px;
  margin: 4px auto 12px;
  border-radius: 2px;
  background: var(--line-strong);
}
.m-sheet-title {
  margin: 0 0 14px;
  font-size: 16px;
  font-weight: 600;
  line-height: 1.35;
}
.m-sheet-text {
  margin: 0 0 4px;
  font-size: 13px;
  color: var(--fg-2);
  line-height: 1.55;
  word-break: break-word;
}
.m-sheet-actions {
  display: flex;
  gap: 8px;
  margin-top: 16px;
}
.m-sheet-actions .m-btn { flex: 1; height: 44px; }
.sheet-enter-active, .sheet-leave-active { transition: opacity 250ms var(--ease-in); }
.sheet-enter-active .m-sheet-panel { transition: transform 250ms var(--ease-in); }
.sheet-leave-active .m-sheet-panel { transition: transform 200ms var(--ease-out); }
.sheet-enter-from, .sheet-leave-to { opacity: 0; }
.sheet-enter-from .m-sheet-panel, .sheet-leave-to .m-sheet-panel { transform: translateY(100%); }

/* ---------- 分段控件 ---------- */
.m-seg {
  display: flex;
  padding: 0;
  background: var(--surface-2);
  border: 1px solid var(--line);
  border-radius: var(--ctrl-radius);
  overflow: hidden;
}
.m-seg-btn {
  flex: 1;
  min-width: 0;
  height: 44px;
  padding: 0 8px;
  border: none;
  background: transparent;
  color: var(--fg-2);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
  position: relative;
  transition: background 120ms var(--ease-in), color 120ms var(--ease-in);
}
.m-seg-btn.on {
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
}
.m-seg-btn + .m-seg-btn::before {
  content: '';
  position: absolute;
  left: 0; top: 10px; bottom: 10px;
  width: 1px;
  background: var(--line);
}

/* ---------- 通用小件 ---------- */
.mono { font-family: ui-monospace, "SF Mono", Consolas, monospace; }
.m-divider { height: 1px; background: var(--line); }

/* ---------- toast ---------- */
.m-toast {
  position: fixed;
  top: calc(env(safe-area-inset-top) + 12px);
  left: 50%;
  transform: translateX(-50%);
  z-index: 500;
  max-width: calc(100vw - 32px);
  padding: 10px 14px;
  border-radius: 4px;
  background: var(--surface-2);
  border: 1px solid var(--line-strong);
  color: var(--fg);
  font-size: 13px;
  line-height: 1.4;
  text-align: center;
  box-shadow: 0 8px 24px rgba(0, 0, 0, .35);
}
.m-toast.ok { color: var(--ok); border-color: rgba(79, 209, 139, .45); }
.m-toast.err { color: var(--err); border-color: rgba(240, 115, 106, .45); }
.m-toast.warn { color: var(--warn); border-color: rgba(227, 169, 60, .45); }
.toast-enter-active, .toast-leave-active {
  transition: opacity 200ms var(--ease-in), transform 200ms var(--ease-in);
}
.toast-enter-from, .toast-leave-to {
  opacity: 0;
  transform: translateX(-50%) translateY(-8px);
}
</style>
