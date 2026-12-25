<!-- 设置页：连接 + 本机设备 + 外观（替换旧 renderSettings 的核心部分）。 -->
<script setup>
import { ref, onMounted } from 'vue';
import { NButton, NInput, NCheckbox, NSelect } from 'naive-ui';
import { API, localDeviceInfo } from '../api.js';

function toast(msg, kind) {
  const t = document.createElement('div');
  t.className = 'bz-toast ' + (kind || '');
  t.textContent = msg;
  document.body.appendChild(t);
  setTimeout(() => t.remove(), 3800);
}

const server = ref('');
const token = ref('');
const info = ref({});
const device = ref({});
const themePref = ref('system');
const THEMES = [
  { v: 'light', label: '浅色' },
  { v: 'dark', label: '深色' },
  { v: 'system', label: '跟随系统' },
];

/* 强调色预设（与 App.vue 同源；切换走 window 事件，App.vue 统一落 CSS 变量 + Naive overrides） */
const ACCENTS = [
  { id: 'sky', name: '清亮天蓝' },
  { id: 'codex', name: 'Codex 蓝' },
  { id: 'ayu', name: 'Ayu 琥珀' },
  { id: 'catppuccin', name: 'Catppuccin 紫' },
  { id: 'dracula', name: 'Dracula 粉' },
  { id: 'everforest', name: 'Everforest 绿' },
];
const accentId = ref((() => { try { return localStorage.getItem('bz-accent') || 'sky'; } catch (e) { return 'sky'; } })());
function pickAccent(id) {
  accentId.value = id;
  try { localStorage.setItem('bz-accent', id); } catch (e) { /* 忽略 */ }
  window.dispatchEvent(new CustomEvent('bz-accent', { detail: { id } }));
}

/* ---- 语音通道（tts / stt，item 23） ---- */
const VOICE_PROTOCOLS = [
  { v: 'dashscope', label: '阿里百炼 dashscope（qwen-tts / paraformer）' },
  { v: 'openai', label: 'OpenAI 兼容（tts-1 / whisper-1）' },
];
const voice = ref({
  enabled: false, protocol: 'dashscope', baseUrl: '', apiKey: '', ttsModel: '', sttModel: '',
  voice: '', autoSpeak: false, speed: 1, hasApiKey: false, ready: false, voices: [], loading: false,
});
const voiceBusy = ref(false);

async function loadVoice() {
  voice.value.loading = true;
  try {
    const r = await API.get('/api/agent/voice');
    if (r && r.ok !== false) {
      voice.value = {
        enabled: !!r.enabled, protocol: r.protocol || 'dashscope', baseUrl: r.baseUrl || '',
        apiKey: '', ttsModel: r.ttsModel || '', sttModel: r.sttModel || '', voice: r.voice || '',
        autoSpeak: !!r.autoSpeak, speed: r.speed || 1, hasApiKey: !!r.hasApiKey,
        ready: !!r.ready, voices: r.voices || [], loading: false,
      };
    } else { voice.value.loading = false; }
  } catch (e) { voice.value.loading = false; }
}

async function saveVoice() {
  voiceBusy.value = true;
  const r = await API.post('/api/agent/voice/config', {
    enabled: voice.value.enabled, protocol: voice.value.protocol, baseUrl: voice.value.baseUrl,
    apiKey: voice.value.apiKey, ttsModel: voice.value.ttsModel, sttModel: voice.value.sttModel,
    voice: voice.value.voice, autoSpeak: voice.value.autoSpeak, speed: voice.value.speed,
  });
  voiceBusy.value = false;
  if (r && r.ok !== false) {
    voice.value.apiKey = '';
    toast('语音通道已保存', 'ok');
    await loadVoice();
  } else {
    toast('保存失败：' + ((r && r.error) || '未知'), 'err');
  }
}

/* ---- 3D 生成通道（item 12：文/图 → 3D，Hyper3D Rodin Gen-2） ---- */
const M3D_TIERS = [
  { v: 'Gen-2', label: 'Gen-2 标准档（约 0.5 积分/次）' },
  { v: 'Gen-2.5-Low', label: 'Gen-2.5-Low 轻量档' },
  { v: 'Gen-2.5-Medium', label: 'Gen-2.5-Medium 精细档' },
];
const M3D_FORMATS = [
  { v: 'glb', label: 'GLB（Web/AR 通用）' },
  { v: 'obj', label: 'OBJ（通用）' },
  { v: 'fbx', label: 'FBX（游戏引擎）' },
  { v: 'stl', label: 'STL（3D 打印）' },
];
const m3d = ref({
  enabled: false, baseUrl: 'https://api.hyper3d.com', apiKey: '', tier: 'Gen-2',
  quality: 'medium', material: 'PBR', format: 'glb', hasApiKey: false, ready: false, loading: false,
});
const m3dBusy = ref(false);

async function loadM3D() {
  m3d.value.loading = true;
  try {
    const r = await API.get('/api/agent/media3d');
    if (r && r.ok !== false) {
      m3d.value = {
        enabled: !!r.enabled, baseUrl: r.baseUrl || 'https://api.hyper3d.com', apiKey: '',
        tier: r.tier || 'Gen-2', quality: r.quality || 'medium', material: r.material || 'PBR',
        format: r.format || 'glb', hasApiKey: !!r.hasApiKey, ready: !!r.ready, loading: false,
      };
    } else { m3d.value.loading = false; }
  } catch (e) { m3d.value.loading = false; }
}

async function saveM3D() {
  m3dBusy.value = true;
  const r = await API.post('/api/agent/media3d/config', {
    enabled: m3d.value.enabled, baseUrl: m3d.value.baseUrl, apiKey: m3d.value.apiKey,
    tier: m3d.value.tier, quality: m3d.value.quality, material: m3d.value.material, format: m3d.value.format,
  });
  m3dBusy.value = false;
  if (r && r.ok !== false) {
    m3d.value.apiKey = '';
    toast('3D 生成通道已保存', 'ok');
    await loadM3D();
  } else {
    toast('保存失败：' + ((r && r.error) || '未知'), 'err');
  }
}

/* ---- 图生视频通道（item 10/11：图 + prompt → MP4，Agnes Video 2.5 Flash 兼容协议） ---- */
const vg = ref({
  enabled: false, baseUrl: 'https://apihub.agnes-ai.com/v1', apiKey: '', model: 'agnes-video-2.5-flash',
  seconds: 5, size: '720P', aspectRatio: '9:16', uploadUrl: '',
  hasApiKey: false, ready: false, loading: false,
});
const vgBusy = ref(false);

async function loadVG() {
  vg.value.loading = true;
  try {
    const r = await API.get('/api/agent/videogen');
    if (r && r.ok !== false) {
      vg.value = {
        enabled: !!r.enabled, baseUrl: r.baseUrl || 'https://apihub.agnes-ai.com/v1', apiKey: '',
        model: r.model || 'agnes-video-2.5-flash', seconds: r.seconds || 5,
        size: r.size || '720P', aspectRatio: r.aspectRatio || '9:16', uploadUrl: r.uploadUrl || '',
        hasApiKey: !!r.hasApiKey, ready: !!r.ready, loading: false,
      };
    }
  } finally {
    vg.value.loading = false;
  }
}

async function saveVG() {
  vgBusy.value = true;
  const r = await API.post('/api/agent/videogen/config', {
    enabled: vg.value.enabled, baseUrl: vg.value.baseUrl, apiKey: vg.value.apiKey,
    model: vg.value.model, seconds: Number(vg.value.seconds), size: vg.value.size,
    aspectRatio: vg.value.aspectRatio, uploadUrl: vg.value.uploadUrl,
  });
  vgBusy.value = false;
  if (r && r.ok !== false) {
    vg.value.apiKey = '';
    toast('图生视频通道已保存', 'ok');
    await loadVG();
  } else {
    toast('保存失败：' + ((r && r.error) || '未知'), 'err');
  }
}
/* ---- 文生图通道（item 9：prompt → 图，OpenAI images 兼容协议） ---- */
const ig = ref({
  enabled: false, baseUrl: 'https://apihub.agnes-ai.com/v1', apiKey: '', model: 'pavo-flash',
  size: '1024x1024', hasApiKey: false, ready: false, loading: false,
});
const igBusy = ref(false);

async function loadIG() {
  ig.value.loading = true;
  try {
    const r = await API.get('/api/agent/imggen');
    if (r && r.ok !== false) {
      ig.value = {
        enabled: !!r.enabled, baseUrl: r.baseUrl || 'https://apihub.agnes-ai.com/v1', apiKey: '',
        model: r.model || 'pavo-flash', size: r.size || '1024x1024',
        hasApiKey: !!r.hasApiKey, ready: !!r.ready, loading: false,
      };
    }
  } finally {
    ig.value.loading = false;
  }
}

async function saveIG() {
  igBusy.value = true;
  const r = await API.post('/api/agent/imggen/config', {
    enabled: ig.value.enabled, baseUrl: ig.value.baseUrl, apiKey: ig.value.apiKey,
    model: ig.value.model, size: ig.value.size,
  });
  igBusy.value = false;
  if (r && r.ok !== false) {
    ig.value.apiKey = '';
    toast('文生图通道已保存', 'ok');
    await loadIG();
  } else {
    toast('保存失败：' + ((r && r.error) || '未知'), 'err');
  }
}

onMounted(async () => {
  const c = await API.localConfig();
  server.value = c.server || '';
  info.value = c;
  device.value = await localDeviceInfo();
  themePref.value = localStorage.getItem('bz_theme') || 'system';
  loadVoice();
  loadM3D();
  loadIG();
  loadVG();
});

// 主题交由 main.js 的 __bzTheme 统一处理，data-theme 变化会同步到 Naive 主题
function swatchColor(id) {
  const map = {
    sky: '#0a84ff', codex: '#2563eb', ayu: '#c56a00',
    catppuccin: '#7c3aed', dracula: '#c0268f', everforest: '#2f7d4b',
  };
  return map[id] || '#0a84ff';
}

function applyTheme() {
  if (window.__bzTheme) window.__bzTheme.setPref(themePref.value);
  toast('已应用主题：' + themePref.value, 'ok');
}

function pickTheme(v) {
  themePref.value = v;
  applyTheme();
}

async function saveConfig() {
  const r = await API.localPost('/config', { server: server.value, token: token.value });
  if (r.ok !== false) {
    token.value = '';
    toast('已保存连接配置', 'ok');
  } else {
    toast('保存失败：' + (r.error || '未知'), 'err');
  }
}

async function testConn() {
  toast('正在测试连接…', 'warn');
  try {
    const r = await API.localPost('/config/test', { server: server.value, token: token.value });
    toast(r.ok ? '连接正常' : ('连接失败：' + (r.error || '未知')), r.ok ? 'ok' : 'err');
  } catch (e) {
    toast('连接失败：' + e.message, 'err');
  }
}

/* ---- 桌面端更新：走 Go 壳的 /api/local/update/*，不依赖后端连接 ---- */
const dupd = ref({ current: '', latest: '', hasUpdate: false, notes: '', sizeBytes: 0, releasedAt: '' });
const dupdBusy = ref(false);
const dupdMsg = ref('');
const dupdChecked = ref(false);

async function checkDesktopUpdate(silent) {
  dupdBusy.value = true;
  if (!silent) dupdMsg.value = '正在从 GitHub / Gitee 检查桌面端版本…';
  try {
    const r = await API.localGet('/update/check');
    dupdChecked.value = true;
    if (r && r.ok !== false && r.current) {
      dupd.value = r;
      dupdMsg.value = `当前 ${r.current} · 最新 ${r.latest || '—'}${r.releasedAt ? '（' + r.releasedAt + '）' : ''}`;
      if (!silent) toast(r.hasUpdate ? '发现桌面端新版本：' + r.latest : '桌面端已是最新版本', r.hasUpdate ? 'warn' : 'ok');
    } else {
      dupdMsg.value = '检查失败：' + ((r && r.error) || '本机服务没有返回版本信息');
      if (!silent) toast(dupdMsg.value, 'err');
    }
  } catch (e) {
    dupdMsg.value = '检查失败：' + e.message;
    if (!silent) toast(dupdMsg.value, 'err');
  } finally {
    dupdBusy.value = false;
  }
}

async function applyDesktopUpdate() {
  if (!window.confirm('将下载新安装包并替换当前程序，完成后白泽会自动重启。现在继续？')) return;
  dupdBusy.value = true;
  dupdMsg.value = '正在下载并校验更新包…（完成后会自动重启）';
  try {
    const r = await API.localPost('/update/apply', {});
    if (r && r.ok !== false) {
      dupdMsg.value = '更新已应用，程序即将重启；若没有自动打开，请手动启动白泽。';
      toast('桌面端更新完成', 'ok');
    } else {
      dupdMsg.value = '更新失败：' + ((r && r.error) || '未知');
      toast(dupdMsg.value, 'err');
    }
  } catch (e) {
    dupdMsg.value = '更新失败：' + e.message;
    toast(dupdMsg.value, 'err');
  } finally {
    dupdBusy.value = false;
  }
}

/* ---- 后端更新：由后端自己从 Gitee / GitHub 拉新二进制，重启容器后生效 ---- */
const upd = ref({ current: '', latest: '', mirror: '', hasUpdate: false, inDocker: false });
const updBusy = ref(false);
const updMsg = ref('');

async function checkBackendUpdate(silent) {
  updBusy.value = true;
  if (!silent) updMsg.value = '正在检查后端版本…';
  try {
    const r = await API.get('/api/agent/update');
    if (r.ok && r.data && r.data.current) {
      upd.value = r.data;
      updMsg.value = `当前 ${r.data.current} · 最新 ${r.data.latest || '—'}${r.data.mirror ? '（' + r.data.mirror + '）' : ''}`;
      if (!silent) toast(r.data.hasUpdate ? '发现新版本：' + r.data.latest : '后端已是最新版本', r.data.hasUpdate ? 'warn' : 'ok');
    } else {
      updMsg.value = '检查失败：' + (r.error || '未知');
      if (!silent) toast(updMsg.value, 'err');
    }
  } catch (e) {
    updMsg.value = '检查失败：' + e.message;
    if (!silent) toast(updMsg.value, 'err');
  } finally {
    updBusy.value = false;
  }
}

async function applyBackendUpdate() {
  updBusy.value = true;
  updMsg.value = '正在下载新后端并校验 sha256…';
  try {
    const r = await API.post('/api/agent/update', { mirror: upd.value.mirror || '' });
    if (r.ok && r.data && r.data.ok) {
      updMsg.value = r.data.inDocker
        ? `已装好 ${r.data.to}，容器会在几秒内自动重启，稍后刷新即可`
        : `已装好 ${r.data.to}，重启后端进程后生效`;
      toast('后端更新完成', 'ok');
      setTimeout(() => checkBackendUpdate(true), 8000);
    } else {
      updMsg.value = '更新失败：' + ((r.data && r.data.error) || r.error || '未知');
      toast(updMsg.value, 'err');
    }
  } catch (e) {
    updMsg.value = '更新失败：' + e.message;
    toast(updMsg.value, 'err');
  } finally {
    updBusy.value = false;
  }
}

/* ---- 双引擎：本地引擎 vs 远程后端（用户 m03608） ---- */
const engineModeNow = ref('auto');
const engineLocalAlive = ref(false);
const engineSnap = ref(null);
const ENGINE_MODES = [
  { v: 'auto', label: '自动（本地活着用本地）' },
  { v: 'remote', label: '远程后端（NAS）' },
  { v: 'local', label: '本地引擎（本机 bzcore）' },
];
async function pollEngine() {
  const r = await API.localGet('/engine');
  if (r && r.ok) { engineModeNow.value = r.mode || 'auto'; engineLocalAlive.value = !!r.localAlive; }
}
async function setEngineMode(m) {
  const r = await API.localPost('/engine', { mode: m });
  if (r && r.ok !== false) {
    engineModeNow.value = r.mode || m;
    engineLocalAlive.value = !!r.localAlive;
    if (r.snap) engineSnap.value = r.snap;
    toast('引擎模式已切换：' + (ENGINE_MODES.find(x => x.v === m) || {}).label, 'ok');
    setTimeout(pollEngine, 1200);
  } else {
    toast('切换失败：' + ((r && r.error) || '未知'), 'err');
  }
}

onMounted(() => { checkDesktopUpdate(true); checkBackendUpdate(true); pollEngine(); });
</script>

<template>
  <div class="bz-page set-page">
    <header class="bz-head">
      <div class="bz-head-main">
        <h1 class="bz-title">设置</h1>
        <p class="bz-sub">本机配置只保存在这台电脑上，配对令牌不会进入网页。</p>
      </div>
    </header>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">连接</h2>
        <p class="set-sec-desc">填写 NAS 后端地址与配对令牌；留空令牌表示沿用已保存的那一个。</p>
      </div>
      <div class="set-field">
        <label class="set-label">后端地址</label>
        <NInput v-model:value="server" placeholder="http://192.168.1.100:8787" />
      </div>
      <div class="set-field">
        <label class="set-label">配对令牌（留空 = 不改）</label>
        <NInput v-model:value="token" type="password" placeholder="留空则保留已保存的" show-eye-on-hover />
      </div>
      <div class="set-actions">
        <NButton type="primary" @click="saveConfig">保存配置</NButton>
        <NButton @click="testConn">连接测试</NButton>
      </div>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">语音通道</h2>
        <p class="set-sec-desc">白泽「自己说话」：启用后 Agent 可用 tts 工具把文字合成成 WAV（工作目录内），桌面壳/手机壳直接播。听写 stt 走同一通道。密钥只写不回显。</p>
      </div>
      <div class="set-rows">
        <div class="set-row">
          <span class="set-row-label">启用语音</span>
          <span class="set-row-value">
            <NCheckbox :checked="voice.enabled" @update:checked="v => voice.enabled = v" />
            <span v-if="voice.hasApiKey" class="set-status on"><i class="bz-dot on"></i>已配 Key</span>
            <span v-else class="set-status off"><i class="bz-dot"></i>未配 Key</span>
          </span>
        </div>
        <div class="set-row">
          <span class="set-row-label">协议</span>
          <span class="set-row-value">
            <NSelect size="small" style="width: 240px" :value="voice.protocol"
              :options="VOICE_PROTOCOLS.map(p => ({ value: p.v, label: p.label }))"
              @update:value="v => voice.protocol = v" />
          </span>
        </div>
        <div class="set-row" v-if="voice.protocol === 'openai'">
          <span class="set-row-label">Base URL</span>
          <span class="set-row-value"><NInput v-model:value="voice.baseUrl" size="small" placeholder="https://api.openai.com/v1" style="width: 260px" /></span>
        </div>
      </div>
      <div class="set-grid2">
        <div class="set-field">
          <label class="set-label">API Key（留空 = 不改）</label>
          <NInput v-model:value="voice.apiKey" type="password" size="small" placeholder="sk-…" show-eye-on-hover />
        </div>
        <div class="set-field">
          <label class="set-label">合成模型（tts）</label>
          <NInput v-model:value="voice.ttsModel" size="small" placeholder="dashscope 用 qwen-tts；openai 用 tts-1" />
        </div>
        <div class="set-field">
          <label class="set-label">听写模型（stt）</label>
          <NInput v-model:value="voice.sttModel" size="small" placeholder="dashscope 用 paraformer-realtime-v2；openai 用 whisper-1" />
        </div>
        <div class="set-field">
          <label class="set-label">默认音色</label>
          <NSelect size="small" style="width: 100%" :value="voice.voice || undefined"
            :options="voice.voices.map(v => ({ value: v.id, label: v.label || v.id }))"
            placeholder="用协议默认音色" @update:value="v => voice.voice = v || ''" />
        </div>
      </div>
      <div class="set-actions">
        <NButton type="primary" :loading="voiceBusy" @click="saveVoice">保存语音通道</NButton>
        <span v-if="voice.ready" class="set-status on"><i class="bz-dot on"></i>通道就绪</span>
        <span v-else class="set-status off"><i class="bz-dot"></i>未就绪{{ voice.hasApiKey ? '（缺模型）' : '（缺 Key）' }}</span>
      </div>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">3D 生成通道</h2>
        <p class="set-sec-desc">白泽「自己造 3D」：文生 3D / 图生 3D，产物是工作目录里的 GLB/OBJ/FBX/STL，桌面可用 Blender 精修。走 Hyper3D Rodin Gen-2，密钥只写不回显。</p>
      </div>
      <div class="set-rows">
        <div class="set-row">
          <span class="set-row-label">启用 3D 生成</span>
          <span class="set-row-value">
            <NCheckbox :checked="m3d.enabled" @update:checked="v => m3d.enabled = v" />
            <span v-if="m3d.hasApiKey" class="set-status on"><i class="bz-dot on"></i>已配 Key</span>
            <span v-else class="set-status off"><i class="bz-dot"></i>未配 Key</span>
          </span>
        </div>
        <div class="set-row">
          <span class="set-row-label">档位</span>
          <span class="set-row-value">
            <NSelect size="small" style="width: 240px" :value="m3d.tier"
              :options="M3D_TIERS.map(x => ({ value: x.v, label: x.label }))"
              @update:value="v => m3d.tier = v" />
          </span>
        </div>
        <div class="set-row">
          <span class="set-row-label">产物格式</span>
          <span class="set-row-value">
            <NSelect size="small" style="width: 200px" :value="m3d.format"
              :options="M3D_FORMATS.map(x => ({ value: x.v, label: x.label }))"
              @update:value="v => m3d.format = v" />
          </span>
        </div>
      </div>
      <div class="set-grid2">
        <div class="set-field">
          <label class="set-label">API Key（留空 = 不改）</label>
          <NInput v-model:value="m3d.apiKey" type="password" size="small" placeholder="Hyper3D Bearer token" show-eye-on-hover />
        </div>
        <div class="set-field">
          <label class="set-label">Base URL</label>
          <NInput v-model:value="m3d.baseUrl" size="small" placeholder="https://api.hyper3d.com" />
        </div>
        <div class="set-field">
          <label class="set-label">质量 / 材质</label>
          <NSelect size="small" style="width: 100%" :value="m3d.quality"
            :options="[{ value: 'medium', label: '质量 medium' }, { value: 'high', label: '质量 high' }]"
            @update:value="v => m3d.quality = v" />
        </div>
      </div>
      <div class="set-actions">
        <NButton type="primary" :loading="m3dBusy" @click="saveM3D">保存 3D 通道</NButton>
        <span v-if="m3d.ready" class="set-status on"><i class="bz-dot on"></i>通道就绪</span>
        <span v-else class="set-status off"><i class="bz-dot"></i>未就绪{{ m3d.hasApiKey ? '' : '（缺 Key）' }}</span>
      </div>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">图生视频通道</h2>
        <p class="set-sec-desc">白泽「让镜头动起来」：image_to_video 把关键帧图 + 动作描述生成 MP4（漫剧逐镜头成片）。默认 Agnes Video 2.5 Flash 免费档；本地首帧图需配公网上传端点，或改传公网 imageUrl，绝不静默把本地路径当 URL。</p>
      </div>
      <div class="set-rows">
        <div class="set-row">
          <span class="set-row-label">启用图生视频</span>
          <span class="set-row-value">
            <NCheckbox :checked="vg.enabled" @update:checked="v => vg.enabled = v" />
            <span v-if="vg.hasApiKey" class="set-status on"><i class="bz-dot on"></i>已配 Key</span>
            <span v-else class="set-status off"><i class="bz-dot"></i>未配 Key</span>
          </span>
        </div>
      </div>
      <div class="set-grid2">
        <div class="set-field">
          <label class="set-label">API Key（留空 = 不改）</label>
          <NInput v-model:value="vg.apiKey" type="password" size="small" placeholder="Bearer token / API Key" show-eye-on-hover />
        </div>
        <div class="set-field">
          <label class="set-label">Base URL</label>
          <NInput v-model:value="vg.baseUrl" size="small" placeholder="https://apihub.agnes-ai.com/v1" />
        </div>
        <div class="set-field">
          <label class="set-label">模型 / 秒数</label>
          <div style="display:flex;gap:8px">
            <NInput v-model:value="vg.model" size="small" placeholder="agnes-video-2.5-flash" style="flex:1" />
            <NInput v-model:value="vg.seconds" size="small" placeholder="5" style="width:80px" />
          </div>
        </div>
        <div class="set-field">
          <label class="set-label">分辨率 / 画幅</label>
          <div style="display:flex;gap:8px">
            <NInput v-model:value="vg.size" size="small" placeholder="720P" style="width:100px" />
            <NInput v-model:value="vg.aspectRatio" size="small" placeholder="9:16" style="flex:1" />
          </div>
        </div>
        <div class="set-field">
          <label class="set-label">本地首帧图上传端点（可选）</label>
          <NInput v-model:value="vg.uploadUrl" size="small" placeholder="POST multipart file → {url}" />
        </div>
      </div>
      <div class="set-actions">
        <NButton type="primary" :loading="vgBusy" @click="saveVG">保存图生视频通道</NButton>
        <span v-if="vg.ready" class="set-status on"><i class="bz-dot on"></i>通道就绪</span>
        <span v-else class="set-status off"><i class="bz-dot"></i>未就绪{{ vg.hasApiKey ? '' : '（缺 Key）' }}</span>
      </div>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">文生图通道</h2>
        <p class="set-sec-desc">白泽「自己画图」：gen_image 把画面描述生成图片落回工作目录（漫剧场景图 / 角色立绘 / 封面配图）。走 OpenAI images 兼容协议，BaseURL + 模型名哪家兼容填哪家，密钥只写不回显。</p>
      </div>
      <div class="set-rows">
        <div class="set-row">
          <span class="set-row-label">启用文生图</span>
          <span class="set-row-value">
            <NCheckbox :checked="ig.enabled" @update:checked="v => ig.enabled = v" />
            <span v-if="ig.hasApiKey" class="set-status on"><i class="bz-dot on"></i>已配 Key</span>
            <span v-else class="set-status off"><i class="bz-dot"></i>未配 Key</span>
          </span>
        </div>
      </div>
      <div class="set-grid2">
        <div class="set-field">
          <label class="set-label">API Key（留空 = 不改）</label>
          <NInput v-model:value="ig.apiKey" type="password" size="small" placeholder="Bearer token / API Key" show-eye-on-hover />
        </div>
        <div class="set-field">
          <label class="set-label">Base URL</label>
          <NInput v-model:value="ig.baseUrl" size="small" placeholder="https://apihub.agnes-ai.com/v1" />
        </div>
        <div class="set-field">
          <label class="set-label">模型 / 尺寸</label>
          <div style="display:flex;gap:8px">
            <NInput v-model:value="ig.model" size="small" placeholder="pavo-flash" style="flex:1" />
            <NInput v-model:value="ig.size" size="small" placeholder="1024x1024" style="width:120px" />
          </div>
        </div>
      </div>
      <div class="set-actions">
        <NButton type="primary" :loading="igBusy" @click="saveIG">保存文生图通道</NButton>
        <span v-if="ig.ready" class="set-status on"><i class="bz-dot on"></i>通道就绪</span>
        <span v-else class="set-status off"><i class="bz-dot"></i>未就绪{{ ig.hasApiKey ? '' : '（缺 Key）' }}</span>
      </div>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">强调色</h2>
        <p class="set-sec-desc">全局强调色（按钮、链接、选中态）。借鉴 QwenPaw 主题预设：浅色深色各取一版，切换即时生效。</p>
      </div>
      <div class="acc-row">
        <button
          v-for="a in ACCENTS"
          :key="a.id"
          class="acc-swatch"
          :class="{ on: accentId === a.id }"
          :style="{ '--acc': swatchColor(a.id) }"
          :title="a.name"
          @click="pickAccent(a.id)"
        >
          <i class="acc-dot"></i>
          <span>{{ a.name }}</span>
        </button>
      </div>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">引擎模式</h2>
        <p class="set-sec-desc">双引擎：本地引擎 = 本机跑 bzcore，<b>不开 NAS 后端也能跑任务</b>；自动 = 本地引擎活着就用它，否则连远程后端。切到本地时会拉一次接入快照（技能/模型/MCP 计数），只提示不自动合并，避免覆盖你在远程的改动。</p>
      </div>
      <div class="set-rows">
        <div class="set-row" v-for="m in ENGINE_MODES" :key="m.v">
          <span class="set-row-label">{{ m.label }}</span>
          <span class="set-row-value">
            <NButton size="small" :type="engineModeNow === m.v ? 'primary' : 'default'" :disabled="engineModeNow === m.v" @click="setEngineMode(m.v)">{{ engineModeNow === m.v ? '当前' : '切换' }}</NButton>
          </span>
        </div>
        <div class="set-row">
          <span class="set-row-label">本地引擎状态</span>
          <span class="set-row-value set-status" :class="engineLocalAlive ? 'on' : 'off'">
            <i class="bz-dot" :class="{ on: engineLocalAlive }"></i>{{ engineLocalAlive ? '运行中' : '未运行' }}
          </span>
        </div>
      </div>
      <p v-if="engineSnap && engineSnap.ok === false" class="set-sec-desc">{{ engineSnap.error }}</p>
      <p v-if="engineSnap && engineSnap.ok" class="set-sec-desc">接入快照：技能 {{ engineSnap.counts.skills_count || 0 }} · 模型 {{ engineSnap.counts.providers_count || 0 }} · MCP {{ engineSnap.counts.mcp_count || 0 }}</p>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">本机设备</h2>
        <p class="set-sec-desc">这台电脑在 NAS 上的设备身份，用于把任务派回来执行。</p>
      </div>
      <div class="set-rows">
        <div class="set-row">
          <span class="set-row-label">设备 ID</span>
          <span class="set-row-value set-mono">{{ device.deviceId || '—' }}</span>
        </div>
        <div class="set-row">
          <span class="set-row-label">平台</span>
          <span class="set-row-value">{{ device.platform || '—' }}</span>
        </div>
        <div class="set-row">
          <span class="set-row-label">在线状态</span>
          <span class="set-row-value set-status" :class="device.online ? 'on' : 'off'">
            <i class="bz-dot" :class="{ on: device.online }"></i>{{ device.online ? '在线' : '离线' }}
          </span>
        </div>
      </div>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">桌面端更新</h2>
        <p class="set-sec-desc">直接走本机 Go 壳，从 GitHub / Gitee 检查并安装新版本——<b>后端连不上也能用</b>。下载后会校验 sha256，再替换程序并自动重启。</p>
      </div>
      <div class="set-rows">
        <div class="set-row">
          <span class="set-row-label">当前版本</span>
          <span class="set-row-value set-mono">{{ dupd.current || '—' }}</span>
        </div>
        <div class="set-row">
          <span class="set-row-label">最新版本</span>
          <span class="set-row-value set-mono">{{ dupd.latest || '—' }}</span>
        </div>
        <div class="set-row">
          <span class="set-row-label">发布时间</span>
          <span class="set-row-value">{{ dupd.releasedAt || '—' }}</span>
        </div>
        <div class="set-row">
          <span class="set-row-label">包大小</span>
          <span class="set-row-value set-mono">{{ dupd.sizeBytes ? (dupd.sizeBytes / 1048576).toFixed(1) + ' MB' : '—' }}</span>
        </div>
      </div>
      <p v-if="dupdMsg" class="set-sec-desc">{{ dupdMsg }}</p>
      <div class="set-actions">
        <NButton :loading="dupdBusy" @click="checkDesktopUpdate(false)">检查桌面端更新</NButton>
        <NButton type="primary" :disabled="!dupd.hasUpdate || dupdBusy" @click="applyDesktopUpdate">下载并安装</NButton>
      </div>
      <p class="set-sec-desc">后端未连接时：这里仍可完成全流程；另外也可手动从 GitHub Releases 下载安装包覆盖安装。</p>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">后端更新</h2>
        <p class="set-sec-desc">从 Gitee（国内）/ GitHub（国外）拉最新后端二进制，校验 sha256 后切换。NAS 容器部署会自己重启，桌面端只需重启后台程序。</p>
      </div>
      <div class="set-rows">
        <div class="set-row">
          <span class="set-row-label">当前版本</span>
          <span class="set-row-value set-mono">{{ upd.current || '—' }}</span>
        </div>
        <div class="set-row">
          <span class="set-row-label">最新版本</span>
          <span class="set-row-value set-mono">{{ upd.latest || '—' }}</span>
        </div>
        <div class="set-row">
          <span class="set-row-label">下载源</span>
          <span class="set-row-value">{{ upd.mirror || '自动' }}{{ upd.inDocker ? ' · 容器部署' : '' }}</span>
        </div>
      </div>
      <p v-if="updMsg" class="set-sec-desc">{{ updMsg }}</p>
      <div class="set-actions">
        <NButton :loading="updBusy" @click="checkBackendUpdate(false)">检查更新</NButton>
        <NButton type="primary" :disabled="!upd.hasUpdate || updBusy" @click="applyBackendUpdate">更新后端</NButton>
      </div>
    </section>

    <section class="bz-card set-sec">
      <div class="set-sec-head">
        <h2 class="set-sec-title">外观</h2>
        <p class="set-sec-desc">主题作用于整个控制台与临时浮窗。「跟随系统」跟 Windows 的浅色 / 深色设置走。</p>
      </div>
      <div class="set-theme">
        <button
          v-for="opt in THEMES"
          :key="opt.v"
          class="set-theme-btn"
          :class="{ on: themePref === opt.v }"
          @click="pickTheme(opt.v)"
        >{{ opt.label }}</button>
      </div>
    </section>
  </div>
</template>

<style>
.set-page { display: flex; flex-direction: column; max-width: 720px; }
.set-sec { display: flex; flex-direction: column; gap: 14px; }
.set-sec-head { display: flex; flex-direction: column; gap: 3px; }
.set-sec-title { margin: 0; font-size: 13px; font-weight: 600; color: var(--fg); }
.set-sec-desc { margin: 0; font-size: 12px; color: var(--fg-3); line-height: 1.55; }
.set-field { display: flex; flex-direction: column; gap: 5px; }
.set-grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.set-label { font-size: 11px; color: var(--fg-3); letter-spacing: .04em; }
.set-actions { display: flex; gap: 8px; padding-top: 2px; }
.set-rows { display: flex; flex-direction: column; }
.set-row {
  display: flex; align-items: center; gap: 12px;
  min-height: 44px; border-top: 1px solid var(--line);
}
.set-row:first-child { border-top: 0; }
.set-row-label { flex: none; width: 76px; font-size: 12px; color: var(--fg-3); }
.set-row-value { min-width: 0; font-size: 13px; color: var(--fg); word-break: break-all; }
.set-mono { font-family: var(--mono); font-size: 12px; color: var(--fg-2); }
.set-status { display: inline-flex; align-items: center; gap: 6px; }
.set-status.on { color: var(--ok); }
.set-status.off { color: var(--fg-3); }
.set-theme { display: flex; gap: 8px; flex-wrap: wrap; }
.set-theme-btn {
  height: 32px; min-width: 88px; padding: 0 14px; border-radius: 4px;
  border: 1px solid var(--line); background: var(--surface-2); color: var(--fg-2);
  font-family: inherit; font-size: 13px; cursor: pointer;
  transition: background 120ms cubic-bezier(.2,0,0,1), color 120ms cubic-bezier(.2,0,0,1), border-color 120ms cubic-bezier(.2,0,0,1);
}
.set-theme-btn:hover { border-color: var(--line-strong); color: var(--fg); }
.set-theme-btn.on { background: var(--accent-soft); border-color: var(--accent-soft); color: var(--accent); font-weight: 500; }
/* 强调色色卡 */
.acc-row { display: flex; flex-wrap: wrap; gap: 10px; }
.acc-swatch {
  display: inline-flex; align-items: center; gap: 8px; height: 34px; padding: 0 12px;
  border: 1px solid var(--line); border-radius: 10px; background: var(--surface-2);
  color: var(--fg-2); font-size: 12.5px; cursor: pointer;
  transition: border-color 120ms var(--ease), color 120ms var(--ease);
}
.acc-swatch:hover { border-color: var(--line-strong); color: var(--fg); }
.acc-swatch.on { border-color: var(--acc); color: var(--fg); }
.acc-dot { width: 14px; height: 14px; border-radius: 50%; background: var(--acc); flex: none; }
</style>
