<!-- 白泽桌面主控台外壳：左侧导航 + 顶栏 + 内容区（Naive UI 实现，替换旧 shell.html） -->
<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { NConfigProvider, darkTheme, lightTheme } from 'naive-ui';
import { NAV, VIEW_META } from './router';
import { useConnStore } from './store/conn.js';
import ApprovalModal from './components/ApprovalModal.vue';
import { API } from './api.js';

const route = useRoute();
const router = useRouter();
const conn = useConnStore();
const currentTitle = computed(() => (route.meta && route.meta.title) || '—');
const currentId = computed(() => route.name ? String(route.name) : '');

function openApp(id) { router.push('/' + id); }

// 侧栏「最近对话」（借鉴 QwenPaw Sidebar 内嵌会话列表，0.11.0）
const recent = ref([]);
const agentLabel = ref('白泽 · 自动'); // 引擎通道（QwenPaw AgentSelector 式）
const recentGroups = computed(() => {
  const day = 86400000;
  const now = Date.now();
  const b = { '今天': [], '近 7 天': [], '更早': [] };
  for (const c of recent.value) {
    const t = c.createdAt ? new Date(c.createdAt).getTime() : 0;
    const age = now - (t || 0);
    if (t && age < day) b['今天'].push(c);
    else if (t && age < 7 * day) b['近 7 天'].push(c);
    else b['更早'].push(c);
  }
  return ['今天', '近 7 天', '更早'].filter(l => b[l].length).map(l => ({ label: l, items: b[l] }));
});
const recentFlat = computed(() => {
  const day = 86400000;
  const now = Date.now();
  const b = { '今天': [], '近 7 天': [], '更早': [] };
  for (const c of recent.value) {
    const t = c.createdAt ? new Date(c.createdAt).getTime() : 0;
    const age = now - (t || 0);
    if (t && age < day) b['今天'].push(c);
    else if (t && age < 7 * day) b['近 7 天'].push(c);
    else b['更早'].push(c);
  }
  return ['今天', '近 7 天', '更早'].flatMap(l => b[l]);
});
async function loadRecent() {
  try {
    const r = await API.get('/api/agent/conversations');
    if (r.ok && r.data && Array.isArray(r.data.conversations)) {
      recent.value = r.data.conversations.slice(0, 8);
    }
    try {
      const pr = await API.get('/api/agent/providers');
      if (pr.ok && pr.data && pr.data.activeProvider && pr.data.activeProvider.name) {
        agentLabel.value = pr.data.activeProvider.name;
      }
    } catch (e2) { /* 通道信息拿不到就留默认 */ }
  } catch (e) { /* 后端没起就留空 */ }
}

// 待审批角标：跟随 conn 轮询的 pendingCount
const pendingCount = computed(() => conn.pendingCount);

// 主题：main.js 把当前主题写到 data-theme，这里监听属性变化同步 Naive 主题
// 0.14.0 修复：不能把 Naive 主题对象塞进 ref() 再与 darkTheme 比较 —— ref 会包一层 reactive Proxy，
// 恒不相等导致 themeOverrides 永远走 LIGHT（深色下输入框发白的根因）。改为用字符串 themeMode 驱动。
const themeMode = ref(document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark');
const themeRef = computed(() => (themeMode.value === 'light' ? lightTheme : darkTheme));
let themeObserver = null;
function syncTheme() {
  themeMode.value = document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark';
  applyAccent();
}

onMounted(() => {
  syncTheme();
  applyAccent();
  loadRecent();
  themeObserver = new MutationObserver(syncTheme);
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  conn.start();
});
onBeforeUnmount(() => {
  if (themeObserver) themeObserver.disconnect();
  conn.stop();
});

// 与 CSS 变量同源的一套 token，供 Naive 组件计算 themeOverrides
/* v4「清亮 · 天青」设计令牌（与样图一致；白底天蓝强调，深浅双主题）。
   变量名沿用旧名，views 里的 var(--xxx) 无需改即可跟随新主题。 */
const DARK = {
  bg: '#141414', bgElev: '#171717', surface: '#1f1f1f', surface2: '#232323', surface3: '#282828',
  line: 'rgba(255,255,255,.08)', lineStrong: 'rgba(255,255,255,.14)',
  fg: '#ececec', fg2: '#a0a0a0', fg3: '#737373',
  accent: '#4da3ff', accent2: '#6cb6ff', accentSoft: 'rgba(77,163,255,.16)', accentInk: '#08131f',
  ok: '#3fbf87', warn: '#e5a23c', err: '#e5484d',
};
const LIGHT = {
  bg: '#f9f8f4', bgElev: '#f4f2ec', surface: '#ffffff', surface2: '#f0eee8', surface3: '#e8e6df',
  line: '#eae8e7', lineStrong: 'rgba(20,20,19,.14)',
  fg: 'rgba(20,20,19,.88)', fg2: 'rgba(20,20,19,.65)', fg3: 'rgba(20,20,19,.45)',
  accent: '#0a84ff', accent2: '#3a9bff', accentSoft: 'rgba(10,132,255,.10)', accentInk: '#ffffff',
  ok: '#22a06b', warn: '#d97706', err: '#e5484d',
};
const FONT = '"Inter", "PingFang SC", "Microsoft YaHei", "Segoe UI", system-ui, sans-serif';

function buildOverrides(t, acc) {
  t = Object.assign({}, t, acc || {});
  return {
    common: {
      primaryColor: t.accent, primaryColorHover: t.accent, primaryColorPressed: t.accent2, primaryColorSuppl: t.accent2,
      infoColor: t.accent, successColor: t.ok, warningColor: t.warn, errorColor: t.err,
      bodyColor: t.bg, cardColor: t.surface, modalColor: t.surface, popoverColor: t.surface2, tableColor: t.surface,
      borderColor: t.line, dividerColor: t.line,
      textColorBase: t.fg, textColor1: t.fg, textColor2: t.fg2, textColor3: t.fg3,
      textColorDisabled: t.fg3, placeholderColor: t.fg3,
      fontFamily: FONT, fontSize: '14px', fontSizeSmall: '12px',
      borderRadius: '10px', borderRadiusSmall: '6px',
      heightSmall: '32px', heightMedium: '36px', heightLarge: '40px',
    },
    Button: {
      borderRadiusTiny: '6px', borderRadiusSmall: '8px', borderRadiusMedium: '10px', borderRadiusLarge: '14px',
      heightSmall: '32px', heightMedium: '36px', heightLarge: '40px',
      fontWeight: '500', fontWeightStrong: '600',
      colorPrimary: t.accent, colorHoverPrimary: t.accent, colorPressedPrimary: t.accent2, colorFocusPrimary: t.accent,
      textColorPrimary: t.accentInk, textColorHoverPrimary: t.accentInk, textColorPressedPrimary: t.accentInk, textColorFocusPrimary: t.accentInk,
      borderPrimary: '1px solid ' + t.accent, borderHoverPrimary: '1px solid ' + t.accent, borderPressedPrimary: '1px solid ' + t.accent2,
      textColor: t.fg2, textColorHover: t.fg, textColorPressed: t.fg,
      /* 默认按钮走「透明底 + 1px 描边」，墨底上不会出现白色块 */
      color: 'transparent', colorHover: t.surface2, colorPressed: t.surface3,
      border: '1px solid ' + t.line, borderHover: '1px solid ' + t.accent, borderPressed: '1px solid ' + t.accent2,
    },
    Input: {
      borderRadius: '10px', heightSmall: '32px', heightMedium: '36px', heightLarge: '40px',
      /* 0.14.0：输入底色=卡片表面色（不再用 surface2 内嵌一层），整个输入区统一色调 */
      color: t.surface, colorFocus: t.surface,
      border: '1px solid ' + t.line, borderHover: '1px solid ' + t.lineStrong, borderFocus: '1px solid ' + t.accent,
      borderDisabled: '1px solid ' + t.line,
      boxShadowFocus: '0 0 0 3px ' + t.accentSoft,
      textColor: t.fg, caretColor: t.accent, placeholderColor: t.fg3,
    },
    Card: {
      borderRadius: '14px', color: t.surface, borderColor: t.line,
      titleFontSizeMedium: '13px', titleFontWeight: '600', paddingMedium: '16px',
    },
    Table: {
      borderRadius: '10px', borderColor: t.line,
      thColor: t.surface2, tdColor: t.surface, tdColorHover: t.surface2,
      thTextColor: t.fg3, tdTextColor: t.fg, thFontWeight: '600',
      thHeightMedium: '40px', tdHeightMedium: '44px', fontSizeMedium: '13px',
    },
    Tag: { borderRadius: '6px', color: t.surface2, textColor: t.fg2, border: '1px solid ' + t.line },
    Checkbox: { borderRadius: '6px', textColor: t.fg2 },
    Radio: { buttonBorderRadius: '6px' },
  };
}
/* 强调色预设（借鉴 QwenPaw themePresets：每套浅+深双值，0.11.0） */
const PRESETS = [
  { id: 'sky', name: '清亮天蓝', light: { a: '#0a84ff', a2: '#3a9bff', ink: '#ffffff' }, dark: { a: '#4da3ff', a2: '#6cb6ff', ink: '#08131f' } },
  { id: 'codex', name: 'Codex 蓝', light: { a: '#2563eb', a2: '#60a5fa', ink: '#ffffff' }, dark: { a: '#60a5fa', a2: '#93c5fd', ink: '#0b1220' } },
  { id: 'ayu', name: 'Ayu 琥珀', light: { a: '#c56a00', a2: '#ffb454', ink: '#ffffff' }, dark: { a: '#ffb454', a2: '#ffd08a', ink: '#1a1206' } },
  { id: 'catppuccin', name: 'Catppuccin 紫', light: { a: '#7c3aed', a2: '#a78bfa', ink: '#ffffff' }, dark: { a: '#c4a7e7', a2: '#d8c7f5', ink: '#17102b' } },
  { id: 'dracula', name: 'Dracula 粉', light: { a: '#c0268f', a2: '#f472b6', ink: '#ffffff' }, dark: { a: '#ff79c6', a2: '#ffa3d6', ink: '#1f0a18' } },
  { id: 'everforest', name: 'Everforest 绿', light: { a: '#2f7d4b', a2: '#4ba06b', ink: '#ffffff' }, dark: { a: '#a7c080', a2: '#c2d8a8', ink: '#101a12' } },
];
const accentId = ref((() => { try { return localStorage.getItem('bz-accent') || 'sky'; } catch (e) { return 'sky'; } })());
function accentFor(mode) {
  const p = PRESETS.find(x => x.id === accentId.value) || PRESETS[0];
  const c = mode === 'light' ? p.light : p.dark;
  return { accent: c.a, accent2: c.a2, accentSoft: c.a + '24', accentInk: c.ink };
}
function applyAccent() {
  const mode = document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark';
  const a = accentFor(mode), st = document.documentElement.style;
  st.setProperty('--accent', a.accent);
  st.setProperty('--accent-2', a.accent2);
  st.setProperty('--accent-soft', a.accentSoft);
  st.setProperty('--accent-ink', a.accentInk);
}
function setAccent(id) {
  accentId.value = id;
  try { localStorage.setItem('bz-accent', id); } catch (e) { /* 隐私模式忽略 */ }
  applyAccent();
}
// 设置页通过事件切换强调色（App.vue 统一落 CSS 变量 + Naive overrides）
window.addEventListener('bz-accent', (e) => setAccent((e.detail && e.detail.id) || 'sky'));
const themeOverrides = computed(() => {
  const dark = themeMode.value === 'dark';
  return buildOverrides(dark ? DARK : LIGHT, accentFor(dark ? 'dark' : 'light'));
});

// 导航线性图标（24×24，stroke 1.6，统一在模板里渲染）
const ICON_PATHS = {
  chat: ['M4 5.5A1.5 1.5 0 0 1 5.5 4h13A1.5 1.5 0 0 1 20 5.5v9A1.5 1.5 0 0 1 18.5 16H9l-4 4v-4A1.5 1.5 0 0 1 4 14.5Z'],
  devices: ['M3.5 5.5h17v10h-17z', 'M8.5 19.5h7', 'M12 15.5v4'],
  tasks: ['M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17Z', 'M8.5 12l2.4 2.4 4.6-4.8'],
  files: ['M3.5 6.5h5.5l2 2.5H20v9.5h-16.5z'],
  browser: ['M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17Z', 'M3.5 12h17', 'M12 3.5c2.6 2.6 3.9 5.4 3.9 8.5s-1.3 5.9-3.9 8.5c-2.6-2.6-3.9-5.4-3.9-8.5s1.3-5.9 3.9-8.5Z'],
  kb: ['M5 4.5h14v15H5z', 'M9 4.5v15'],
  memory: ['M12 4l1.9 5.1L19 11l-5.1 1.9L12 18l-1.9-5.1L5 11l5.1-1.9z'],
  activity: ['M3 12h3.5L9 7l3.5 10L15 12h6'],
  accounts: ['M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7Z', 'M2.5 20a6.5 6.5 0 0 1 13 0', 'M16 4.6a3.5 3.5 0 0 1 0 6.8', 'M17.5 14.2a6.5 6.5 0 0 1 4 5.8'],
  conflicts: ['M4 5h4l8 14h4', 'M4 19h4l8-14h4', 'M17 2.5l3 2.5-3 2.5', 'M17 16.5l3 2.5-3 2.5'],
  providers: ['M4 5.5h16v5H4z', 'M4 13.5h16v5H4z', 'M7 8h2', 'M7 16h2'],
  mcp: ['M8.5 3.5v4', 'M15.5 3.5v4', 'M6 7.5h12v3a6 6 0 0 1-12 0Z', 'M12 16.5v4'],
  channels: ['M4 9a11.3 11.3 0 0 1 16 0', 'M7.5 12.5a7 7 0 0 1 9 0', 'M11 16a2.5 2.5 0 0 1 2 0', 'M12 18.5a1 1 0 1 0 0 2 1 1 0 0 0 0-2Z'],
  external: ['M14 4.5h5.5V10', 'M19.5 4.5l-7 7', 'M10 5.5H6a1.5 1.5 0 0 0-1.5 1.5v11A1.5 1.5 0 0 0 6 19.5h11a1.5 1.5 0 0 0 1.5-1.5v-4'],
  skills: ['M13 3.5L6 12.5h5.5L10.5 20.5 17.5 11.5H12z'],
  plugins: ['M4 4.5h6.5v6.5H4z', 'M13.5 4.5H20v6.5h-6.5z', 'M4 13h6.5v6.5H4z', 'M13.5 13H20v6.5h-6.5z'],
  persona: ['M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8Z', 'M4 20a8 8 0 0 1 16 0'],
  cron: ['M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17Z', 'M12 7.5V12l3.2 2'],
  observe: ['M4 19.5V10', 'M9.5 19.5V5', 'M15 19.5v-6.5', 'M20.5 19.5V8', 'M3.5 20.5h17'],
  backup: ['M4 4.5h16v4H4z', 'M5.5 8.5v10h13v-10', 'M9.5 12h5'],
  settings: ['M4 7.5h16', 'M4 16.5h16', 'M8 4.5v6', 'M16 13.5v6'],
};
function iconPaths(id) { return ICON_PATHS[id] || ['M12 4.5a7.5 7.5 0 1 0 0 15 7.5 7.5 0 0 0 0-15Z']; }


// 主题三态切换（浅色 / 深色 / 跟随系统），与 main.js 的 window.__bzTheme 同源
const themePref = ref((() => { try { return localStorage.getItem('bz_theme') || 'system'; } catch (e) { return 'system'; } })());
const themeLabel = computed(() => ({ light: '浅色', dark: '深色', system: '跟随系统' }[themePref.value] || '跟随系统'));
const themeTip = computed(() => '当前：' + themeLabel.value + '（点击切换）');
const themeIcon = computed(() => ({
  light: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>',
  dark: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5Z"/></svg>',
  system: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><rect x="3" y="4" width="18" height="13" rx="2"/><path d="M8 21h8M12 17v4"/></svg>',
}[themePref.value]));
function cycleTheme() {
  const order = ['light', 'dark', 'system'];
  const next = order[(order.indexOf(themePref.value) + 1) % order.length];
  themePref.value = next;
  if (window.__bzTheme && window.__bzTheme.setPref) window.__bzTheme.setPref(next);
}
// 双引擎徽标：本地引擎活着=「本地引擎」绿点；否则按模式显示远程后端/自动
const engineBadgeText = computed(() => {
  if (conn.engineLocalAlive) return '本地引擎';
  return conn.engineMode === 'remote' ? '远程后端' : '自动·后端';
});
const engineBadgeTitle = computed(() => {
  if (conn.engineLocalAlive) return '任务跑在本机引擎（不开 NAS 后端也能跑）';
  return '当前连远程后端（设置页可切换引擎模式）';
});
</script>

<template>
  <NConfigProvider :theme="themeRef" :theme-overrides="themeOverrides" class="bz-provider">
    <div class="bz-layout" :class="{ mini: conn.mini }">
      <aside class="bz-sidebar">
        <div class="bz-brand">
          <img class="bz-brand-mark" src="/bz-mark.png" alt="白泽" />
          <div class="bz-brand-txt"><b>白泽</b><span>智能体主控台</span></div>
          <button class="bz-theme-btn" :title="themeTip" @click="cycleTheme" :aria-label="'切换主题：' + themeLabel">
            <span v-html="themeIcon"></span>
          </button>
        </div>
        <div class="bz-agent-sel" :title="'当前引擎通道：' + agentLabel">
          <span class="l"><i class="bz-dot on"></i><span>{{ agentLabel }}</span></span>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg>
        </div>
        <nav class="bz-nav">
          <template v-for="g in NAV" :key="g.title">
            <div class="bz-nav-grp">{{ g.title }}</div>
            <a
              v-for="id in g.ids"
              :key="id"
              :class="['bz-nav-item', { on: currentId === id }]"
              title="切换到 {{ VIEW_META[id] || id }}"
              @click.prevent="openApp(id)"
            >
              <svg class="bz-nav-ico" viewBox="0 0 24 24" aria-hidden="true" fill="none"
                   stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
                <path v-for="(d, i) in iconPaths(id)" :key="i" :d="d" />
              </svg>
              <span class="bz-nav-n">{{ VIEW_META[id] || id }}</span>
              <span v-if="id === 'tasks' && pendingCount > 0" class="bz-nav-badge">{{ pendingCount }}</span>
            </a>
          </template>
        </nav>

        <div class="bz-recent" v-if="recentFlat.length">
          <template v-for="grp in recentGroups" :key="grp.label">
            <div class="bz-grp-h">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/></svg>
              {{ grp.label }}
            </div>
            <div v-for="c in grp.items" :key="c.id" class="bz-recent-item" :title="c.title || '未命名对话'" @click="openApp('conversations')">
              <span class="bz-recent-t">{{ c.title || '未命名对话' }}</span>
              <span class="bz-recent-d">{{ c.direction === '主' ? '主' : c.direction }}</span>
            </div>
          </template>
        </div>

        <div class="bz-sidefoot">
          <div class="bz-status">
            <i class="bz-dot" :class="{ on: conn.connected, err: !conn.connected }"></i>
            <span>{{ conn.connected ? conn.statusText : '连不上后端' }}</span>
          </div>
          <div class="bz-server">{{ conn.serverText }}</div>
        </div>
      </aside>

      <main class="bz-main">
        <header class="bz-topbar">
          <div class="bz-crumb">
            <b>{{ currentTitle }}</b>
          </div>
          <div class="bz-topbar-right">
            <button
              v-if="pendingCount > 0"
              class="bz-chip"
              title="待人工放行的跨端任务"
              @click="openApp('tasks')"
            >
              <i class="bz-chip-dot"></i>{{ pendingCount }} 待审批
            </button>
            <!-- 双引擎徽标：本地引擎活着=绿点+「本地引擎」，否则远程后端 -->
            <span class="bz-engine-badge" :title="engineBadgeTitle">
              <i class="bz-engine-dot" :class="{ on: conn.engineLocalAlive }"></i>{{ engineBadgeText }}
            </span>
            <span class="bz-clock">{{ conn.clock }}</span>
          </div>
        </header>
        <div class="bz-view">
          <router-view />
        </div>
      </main>

      <!-- 危险操作审批弹窗（置顶，全局可用） -->
      <ApprovalModal />
    </div>
  </NConfigProvider>
</template>

<style>
/* 设计系统「墨玉 · 东方蓝图」：深色默认，浅色按 data-theme 覆盖 */
/* v4「清亮 · 天青」设计令牌：白底天蓝强调、深浅双主题、圆角分级、细线无重阴影 */
:root, [data-theme="dark"] {
  --bg: #141414; --bg-elev: #171717; --surface: #1f1f1f; --surface-2: #232323; --surface-3: #282828;
  --line: rgba(255,255,255,.08); --line-strong: rgba(255,255,255,.14);
  --fg: #ececec; --fg-2: #a0a0a0; --fg-3: #737373;
  --accent: #4da3ff; --accent-2: #6cb6ff; --accent-soft: rgba(77,163,255,.16); --accent-ink: #08131f;
  --ok: #3fbf87; --warn: #e5a23c; --err: #e5484d;
  --ub: #2a2a2a; --ub-fg: #ececec;
  --ok-bg: rgba(63,191,135,.12); --ok-bd: rgba(63,191,135,.38);
  --warn-bg: rgba(229,162,60,.12); --warn-bd: rgba(229,162,60,.38);
  --err-bg: rgba(229,72,77,.12); --err-bd: rgba(229,72,77,.38);
  --sb-thumb: rgba(220,228,240,.16); --sb-track: transparent;
  --mono: "SF Mono", "JetBrains Mono", Consolas, monospace;
  --font: "Inter", "PingFang SC", "Microsoft YaHei", "Segoe UI", system-ui, sans-serif;
  --side: #171717; --side-line: rgba(255,255,255,.06);
  --r-xs: 6px; --r-sm: 10px; --r-card: 14px; --r-panel: 18px;
  --sp-1: 4px; --sp-2: 8px; --sp-3: 12px; --sp-4: 16px; --sp-6: 24px; --nav-h: 40px;
  --fg2: var(--fg-2); --fg3: var(--fg-3); --panel: var(--surface); --card: var(--surface);
  /* 兼容部分 views 的 --bz-* 别名（深色下不再落到浅色 fallback） */
  --bz-line: var(--line); --bz-hover: var(--surface-2); --bz-accent: var(--accent);
  --bz-muted: var(--fg-3); --bz-text-2: var(--fg-2); --bz-text: var(--fg);
}
[data-theme="light"] {
  --side: #f4f2ec; --side-line: rgba(20,20,19,.05);
  --bg: #f9f8f4; --bg-elev: #f4f2ec; --surface: #ffffff; --surface-2: #f0eee8; --surface-3: #e8e6df;
  --line: #eae8e7; --line-strong: rgba(20,20,19,.14);
  --fg: rgba(20,20,19,.88); --fg-2: rgba(20,20,19,.65); --fg-3: rgba(20,20,19,.45);
  --accent: #0a84ff; --accent-2: #3a9bff; --accent-soft: rgba(10,132,255,.10); --accent-ink: #ffffff;
  --ok: #22a06b; --warn: #d97706; --err: #e5484d;
  --ub: #e8e6df; --ub-fg: rgba(20,20,19,.88);
  /* QwenPaw 式补充 token（0.11.0）：控件高 / 行高 / 动效 / 阴影 / 状态色 / 滚动条 */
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
/* 全局滚动条（QwenPaw 口径：8px 细条） */
::-webkit-scrollbar { width: 8px; height: 8px; }
::-webkit-scrollbar-thumb { background: var(--sb-thumb); border-radius: 8px; }
::-webkit-scrollbar-track { background: var(--sb-track); }

* { box-sizing: border-box; }
html, body, #app { height: 100%; margin: 0; }
body {
  background: var(--bg); color: var(--fg);
  font: 400 14px/1.55 var(--font);
  -webkit-font-smoothing: antialiased;
}
/* v4 全局 focus 环（键盘可达性） */
:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.bz-provider { height: 100%; }
.n-button { min-width: 0; }
::selection { background: var(--accent-soft); color: var(--fg); }

.bz-layout { display: flex; height: 100vh; background: var(--bg); }
.bz-main { flex: 1; display: flex; flex-direction: column; min-width: 0; }

/* 侧栏 */
.bz-sidebar {
  width: 248px; min-width: 248px; display: flex; flex-direction: column;
  background: var(--side, var(--bg-elev)); border-right: 1px solid var(--line);
}
/* 品牌位：V1 图标 + 站名 + 主题切换 */
.bz-brand { display: flex; align-items: center; gap: 10px; padding: 2px 6px 22px; flex: none; }
.bz-brand-mark { width: 30px; height: 30px; border-radius: 8px; flex: none; }
.bz-brand-txt { display: flex; flex-direction: column; min-width: 0; flex: 1; line-height: 1.25; }
.bz-brand-txt b { font-size: 15px; font-weight: 600; color: var(--fg); letter-spacing: .02em; }
.bz-brand-txt span { font-size: 10px; color: var(--fg-3); white-space: nowrap; }
.bz-theme-btn {
  width: 30px; height: 30px; display: inline-flex; align-items: center; justify-content: center;
  border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--fg-2);
  cursor: pointer; flex: none; transition: background 120ms, color 120ms;
}
.bz-theme-btn:hover { background: var(--surface-2); color: var(--fg); }
.bz-theme-btn svg { width: 16px; height: 16px; }
/* 显式新建对话：首页第一视觉入口 */
/* 通道选择器（QwenPaw AgentSelector 式，0.12.0） */
.bz-agent-sel {
  display: flex; align-items: center; justify-content: space-between; gap: 8px; flex: none;
  height: 36px; margin: 0 2px 18px; padding: 0 10px;
  border: 1px solid var(--line); border-radius: 10px; background: var(--surface);
  font-size: 13px; color: var(--fg-2); cursor: default;
}
.bz-agent-sel .l { display: flex; align-items: center; gap: 8px; min-width: 0; }
.bz-agent-sel .l span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.bz-agent-dot { width: 7px; height: 7px; border-radius: 50%; background: var(--ok); flex: none; }
.bz-agent-sel svg { width: 12px; height: 12px; stroke: var(--fg-3); fill: none; stroke-width: 1.6; flex: none; }
/* 引擎徽标（双引擎：本地引擎/远程后端/自动） */
.bz-engine-badge {
  display: inline-flex; align-items: center; gap: 6px; height: 24px; padding: 0 8px;
  border: 1px solid var(--line); border-radius: 2px; font-size: 11px; color: var(--fg-2);
  font-family: var(--mono); flex: none; white-space: nowrap;
}
.bz-engine-dot { width: 6px; height: 6px; border-radius: 50%; background: var(--fg-3); flex: none; }
.bz-engine-dot.on { background: var(--ok); }

/* 最近对话（侧栏内嵌，借鉴 QwenPaw SidebarSessionList：日期分组） */
.bz-recent { flex: none; overflow-y: auto; padding: 0 10px 8px; }
.bz-grp-h {
  display: flex; align-items: center; gap: 6px; padding: 16px 8px 8px;
  font-size: 11px; color: var(--fg-3);
}
.bz-grp-h svg { width: 12px; height: 12px; stroke: var(--fg-3); fill: none; stroke-width: 1.6; flex: none; }
.bz-recent-item {
  display: flex; align-items: center; gap: 8px; height: 38px; padding: 0 10px;
  border-radius: 9px; cursor: pointer; transition: background 120ms var(--ease);
}
.bz-recent-item:hover { background: var(--surface-2); }
.bz-recent-t { flex: 1; min-width: 0; font-size: 13px; color: var(--fg-2);
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.bz-recent-item:hover .bz-recent-t { color: var(--fg); }
.bz-recent-item.on .bz-recent-t { color: var(--fg); }
.bz-recent-d { flex: none; font-size: 10px; color: var(--fg-3);
  border: 1px solid var(--line); border-radius: 6px; padding: 0 5px; line-height: 18px; }

/* 导航 */
.bz-nav { flex: 1; overflow-y: auto; padding: 0 10px 8px; }
.bz-nav-grp {
  margin: 20px 8px 10px; font-size: 11px; color: var(--fg-3);
  letter-spacing: .08em; line-height: 1.4;
}
.bz-nav-item {
  position: relative; display: flex; align-items: center; gap: 11px;
  height: 42px; margin-bottom: 2px; padding: 0 12px; border-radius: 12px;
  color: var(--fg-2); font-size: 13px; text-decoration: none; cursor: pointer;
  transition: background 150ms cubic-bezier(.2,0,0,1), color 150ms cubic-bezier(.2,0,0,1);
}
.bz-nav-item:hover { background: var(--surface-2); color: var(--fg); }
.bz-nav-item.on { background: var(--accent-soft); color: var(--fg); font-weight: 500; }
.bz-nav-item.on::before {
  content: ""; position: absolute; left: 0; top: 0; bottom: 0; width: 2px;
  background: var(--accent); border-radius: 2px 0 0 2px;
}
.bz-nav-ico { width: 18px; height: 18px; flex: none; opacity: .85; }
.bz-nav-item.on .bz-nav-ico { color: var(--accent); opacity: 1; }
.bz-nav-n { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.bz-nav-badge {
  min-width: 20px; height: 18px; padding: 0 6px; border-radius: 2px;
  display: inline-flex; align-items: center; justify-content: center;
  background: color-mix(in srgb, var(--warn) 14%, transparent); color: var(--warn);
  font-family: var(--mono); font-size: 11px; font-variant-numeric: tabular-nums;
}

/* 侧栏底部 */
.bz-sidefoot { border-top: 1px solid var(--line); padding-top: 16px; padding: 16px 16px 16px; display: flex; flex-direction: column; gap: 6px; }
.bz-status { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--fg-2); line-height: 1.4; }
.bz-dot { width: 6px; height: 6px; border-radius: 50%; background: var(--fg-3); flex: none; }
.bz-dot.on { background: var(--ok); }
.bz-dot.err { background: var(--err); }
.bz-server { font-family: var(--mono); font-size: 11px; color: var(--fg-3); line-height: 1.45; word-break: break-all; }

/* 顶栏 */
.bz-topbar {
  /* v4：顶栏透明融入主区，去掉横线分层 */
  height: 52px; flex: none; display: flex; align-items: center; justify-content: space-between; gap: 16px;
  padding: 0 24px; background: transparent;
}
.bz-crumb { display: flex; align-items: center; gap: 8px; min-width: 0; }
.bz-crumb-brand { font-size: 12px; color: var(--fg-3); flex: none; }
.bz-crumb-sep { font-size: 12px; color: var(--fg-3); opacity: .7; flex: none; }
.bz-crumb b { font-size: 15px; font-weight: 600; color: var(--fg); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.bz-topbar-right { display: flex; align-items: center; gap: 12px; flex: none; }
.bz-chip {
  display: inline-flex; align-items: center; gap: 6px; height: 32px; padding: 0 12px;
  border: 1px solid var(--line); border-radius: 2px; cursor: pointer;
  background: color-mix(in srgb, var(--warn) 12%, transparent); color: var(--warn);
  font-family: inherit; font-size: 11px; font-weight: 600; letter-spacing: .06em;
  transition: background 120ms cubic-bezier(.2,0,0,1);
}
.bz-chip:hover { background: color-mix(in srgb, var(--warn) 20%, transparent); }
.bz-chip-dot { width: 5px; height: 5px; border-radius: 50%; background: var(--warn); }
.bz-clock {
  font-family: var(--mono); font-size: 12px; color: var(--fg-2);
  font-variant-numeric: tabular-nums; min-width: 44px; text-align: right;
}

/* 内容区 */
.bz-view { flex: 1; overflow: auto; padding: 24px; background: var(--bg); min-height: 0; }

/* 页面通用骨架：标题区 / 卡片 / 空状态 */
.bz-page { max-width: 1120px; }
.bz-head { display: flex; align-items: flex-end; justify-content: space-between; gap: 16px; margin-bottom: 18px; }
.bz-head-main { min-width: 0; }
.bz-title { margin: 0; font-family: var(--font); font-size: 20px; font-weight: 600; line-height: 1.3; letter-spacing: 0; color: var(--fg); }
.bz-sub { margin: 4px 0 0; font-size: 12px; color: var(--fg-3); line-height: 1.5; }
.bz-head-actions { display: flex; align-items: center; gap: 8px; flex: none; padding-bottom: 2px; }
.bz-card { background: var(--surface); border: 1px solid var(--line); border-radius: 14px; padding: 16px; }
.bz-card + .bz-card { margin-top: 14px; }
.bz-empty { display: flex; flex-direction: column; align-items: center; text-align: center; padding: 56px 24px; }
.bz-empty-ico { width: 40px; height: 40px; color: var(--fg-3); margin-bottom: 14px; }
.bz-empty-title { font-size: 14px; font-weight: 600; color: var(--fg); }
.bz-empty-desc { margin-top: 6px; max-width: 380px; font-size: 12px; color: var(--fg-3); line-height: 1.65; }
.bz-empty .n-button { margin-top: 18px; }

/* 全局轻提示（各页面 toast() 使用） */
.bz-toast {
  position: fixed; left: 50%; bottom: 28px; transform: translateX(-50%); z-index: 10000;
  padding: 10px 16px; border-radius: 10px;
  background: var(--surface-3); border: 1px solid var(--line); color: var(--fg); font-size: 12px;
  box-shadow: 0 8px 28px rgba(0,0,0,.35);
  animation: bz-toast-in 200ms cubic-bezier(.2,0,0,1);
}
.bz-toast.ok { color: var(--ok); }
.bz-toast.warn { color: var(--warn); }
.bz-toast.err { color: var(--err); }
@keyframes bz-toast-in { from { opacity: 0; transform: translate(-50%, 6px); } to { opacity: 1; transform: translate(-50%, 0); } }

::-webkit-scrollbar { width: 10px; height: 10px; }
::-webkit-scrollbar-thumb { background: var(--surface-3); border: 3px solid transparent; background-clip: content-box; border-radius: 999px; }
::-webkit-scrollbar-track { background: transparent; }

/* 迷你小窗（原生侧把主窗口切成置顶小窗时，藏掉侧栏与顶栏） */
.bz-layout.mini .bz-sidebar, .bz-layout.mini .bz-topbar { display: none; }

/* 全局控件高度（QwenPaw 规范：sm 32 / md 36 / lg 44） */
.n-input.n-input--small-size .n-input-wrapper { min-height: var(--ctl-sm); }
.n-input.n-input--medium-size .n-input-wrapper { min-height: var(--ctl-md); }
.n-input.n-input--large-size .n-input-wrapper { min-height: var(--ctl-lg); }
.n-button.n-button--small-size { min-height: var(--ctl-sm); }
.n-button.n-button--medium-size { min-height: var(--ctl-md); }
.n-button.n-button--large-size { min-height: var(--ctl-lg); }
.n-select .n-base-selection { min-height: var(--ctl-md); }
.n-select.n-select--small-size .n-base-selection { min-height: var(--ctl-sm); }
.n-switch { min-height: 22px; }
.n-switch.n-switch--large-size { min-height: 30px; }
.n-card { border-radius: var(--r-card, 16px); }
.n-modal .n-card { border-radius: var(--r-card, 18px); }
.n-data-table .n-data-table-th { padding: 10px 12px; }
.n-data-table .n-data-table-td { padding: 10px 12px; }
.n-tabs .n-tabs-tab { padding: 10px 4px; }
.n-tabs .n-tabs-rail { height: 48px; }
</style>
