<!-- 对话页（v4 样板）：向白泽发指令。
     空态=V1 图标+常用任务 chips；连续消息=中性气泡+AI 头像；输入条=占位符+工具入口+发送。
     后端 /api/agent/chat 接收 {text}，回 {reply}。支持多轮上下文（带 session）。 -->
<script setup>
import { ref, computed, onMounted, nextTick } from 'vue';
import { NButton, NInput, NSelect } from 'naive-ui';
import { API } from '../api.js';

const input = ref('');
const busy = ref(false);
const history = ref([]); // {role: 'user'|'assistant', text, at}
const sessionId = ref(null);
const boxRef = ref(null);

/* Composer 模型选择器（借鉴 QwenPaw Composer 左下角模型下拉，0.11.0） */
const providers = ref([]);
const modelSel = ref(''); // 空 = 按 Router 自动路由
const modelOptions = computed(() => [
  { label: '自动（默认通道）', value: '' },
  ...providers.value.map(p => ({ label: p.name + (p.model ? ' · ' + p.model : ''), value: p.name })),
]);
async function loadProviders() {
  try {
    const r = await API.get('/api/agent/providers');
    if (r.ok && r.data && Array.isArray(r.data.providers)) {
      providers.value = r.data.providers.filter(p => p.usable !== false);
    }
  } catch (e) { /* 后端没起就只留「自动」 */ }
}

// 真实聊天走会话层（/api/agent/conversations/{id}/run）；主对话自动创建
const convId = ref('');
async function ensureConv() {
  if (convId.value) return convId.value;
  const r = await API.get('/api/agent/conversations');
  if (r.ok && r.data && Array.isArray(r.data.conversations)) {
    const main = r.data.conversations.find(c => c.direction === '主') || r.data.conversations[0];
    if (main) convId.value = main.id;
  }
  return convId.value;
}

const SUGGEST = ['整理一下今天的待办', '这台设备在线的有哪些', '把刚才的结论存进知识库', '查一下明天的天气'];

function nowText() {
  const d = new Date(), p = n => String(n).padStart(2, '0');
  return p(d.getHours()) + ':' + p(d.getMinutes());
}

async function send() {
  const text = input.value.trim();
  if (!text || busy.value) return;
  input.value = '';
  history.value.push({ role: 'user', text, at: nowText() });
  busy.value = true;
  await nextTick(); scrollBottom();
  try {
    const id = await ensureConv();
    if (!id) throw new Error('拿不到会话');
    const r = await API.post('/api/agent/conversations/' + id + '/run',
      { text, strictness: 'mid', wait: true, provider: modelSel.value || undefined });
    if (r.ok) {
      history.value.push({ role: 'assistant', text: (r.data && r.data.reply) || r.data.raw || '（空回复）',
        at: nowText(), channel: modelSel.value ? modelSel.value : undefined });
      if (r.data && r.data.sessionId) sessionId.value = r.data.sessionId;
    } else {
      history.value.push({ role: 'assistant', text: '请求失败：' + (r.error || '未知错误'), error: true, at: nowText() });
    }
  } catch (e) {
    history.value.push({ role: 'assistant', text: '请求失败：' + String(e), error: true, at: nowText() });
  } finally {
    busy.value = false;
    await nextTick(); scrollBottom();
  }
}

function scrollBottom() {
  if (boxRef.value) boxRef.value.scrollTop = boxRef.value.scrollHeight;
}

function clear() {
  history.value = [];
  sessionId.value = null;
}

onMounted(() => { scrollBottom(); loadProviders(); });
</script>

<template>
  <div class="bz-page chat-page">
    <div class="chat-box" ref="boxRef">
      <!-- 空态：V1 图标 + 标题 + 常用任务 chips -->
      <div v-if="!history.length && !busy" class="bz-empty chat-empty">
        <img class="bz-empty-mark" src="/bz-mark.png" alt="白泽" />
        <div class="bz-empty-title">开始和白泽对话</div>
        <div class="bz-empty-desc">直接说要做的事；跨端任务会先停下来等你审批。</div>
        <div class="bz-chips">
          <button v-for="s in SUGGEST" :key="s" class="bz-chip-item" @click="input = s">{{ s }}</button>
        </div>
      </div>

      <!-- 连续消息：用户气泡中性色，AI 侧 V1 头像 -->
      <div
        v-for="(m, i) in history"
        :key="i"
        class="chat-msg"
        :class="['chat-' + m.role, { err: m.error }]"
      >
        <img v-if="m.role === 'assistant'" class="chat-ava" src="/bz-mark.png" alt="白泽" />
        <div class="chat-meta">
          <span>{{ m.role === 'user' ? '你' : '白泽' }}</span>
          <span v-if="m.channel" class="chat-channel">{{ m.channel }}</span>
          <span class="chat-time">{{ m.at }}</span>
        </div>
        <div class="chat-text">{{ m.text }}</div>
      </div>

      <div v-if="busy" class="chat-msg chat-assistant">
        <img class="chat-ava" src="/bz-mark.png" alt="白泽" />
        <div class="chat-meta"><span>白泽</span><span class="chat-time">思考中</span></div>
        <div class="chat-thinking"><i class="chat-spinner"></i>正在处理你的指令…</div>
      </div>
    </div>

    <!-- Composer（0.14.0）：整个输入区是一张整体卡，工具/模型/输入/发送共用同一表面色 -->
    <div class="chat-compose">
      <div class="chat-card">
        <div class="composer-top">
          <button class="chat-tool" title="附加文件"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M16 8.5V3.5a1.5 1.5 0 0 0-3 0v5L8.5 11.5a1.5 1.5 0 1 0 2 2L14 9.5h2a1.5 1.5 0 0 0 0-3Z"/></svg></button>
          <button class="chat-tool" title="从知识库引用"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4.5h9l5 5v10h-14z"/><path d="M14 4.5v5h5"/></svg></button>
          <button class="chat-tool" title="调用浏览器"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c2.5 2.6 3.8 5.6 3.8 8.5s-1.3 5.9-3.8 8.5c-2.5-2.6-3.8-5.6-3.8-8.5s1.3-5.9 3.8-8.5Z"/></svg></button>
          <span class="composer-sp"></span>
          <NSelect
            v-model:value="modelSel"
            :options="modelOptions"
            size="small"
            class="chat-model"
            placeholder="模型"
            :consistent-menu-width="false"
            title="选择本次对话的模型通道；自动=按 Router 路由"
          />
        </div>
        <div class="composer-mid">
          <NInput
            v-model:value="input"
            type="textarea"
            :autosize="{ minRows: 1, maxRows: 4 }"
            placeholder="向白泽提问…（回车发送，Shift+回车换行）"
            @keyup.enter.exact.prevent="send"
          />
          <NButton type="primary" :loading="busy" @click="send" :disabled="!input.trim()" class="composer-send">发送</NButton>
        </div>
        <div class="composer-foot">
          <span>Enter 发送 · Shift+Enter 换行</span>
          <span class="composer-sp"></span>
          <span v-if="history.length" class="chat-clear" @click="clear" title="清空对话">清空</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style>
.chat-page { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.chat-box { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 18px; padding: 8px 2px 20px; }
.chat-empty { margin: auto 0; }

/* Composer 模型下拉 */
.chat-model { flex: none; width: 172px; }
.chat-model .n-select.n-select--small { font-size: 12px; }

/* 空态 */
.bz-empty-mark { width: 72px; height: 72px; border-radius: 18px; margin-bottom: 18px; }
.bz-empty-title { font-size: 17px; font-weight: 600; color: var(--fg); }
.bz-empty-desc { margin-top: 8px; font-size: 13px; color: var(--fg-3); line-height: 1.6; }
.bz-chips { display: flex; flex-wrap: wrap; gap: 8px; justify-content: center; margin-top: 20px; }
.bz-chip-item {
  padding: 7px 14px; border: 1px solid var(--line); border-radius: 999px;
  background: var(--surface); color: var(--fg-2); font-family: var(--font); font-size: 12px;
  cursor: pointer; transition: border-color 120ms, color 120ms;
}
.bz-chip-item:hover { border-color: var(--accent); color: var(--accent); }

/* 消息 */
.chat-msg { display: flex; flex-direction: column; max-width: 720px; }
.chat-user { align-self: flex-end; align-items: flex-end; }
.chat-assistant { align-self: flex-start; }
.chat-ava { width: 26px; height: 26px; border-radius: 7px; flex: none; margin-bottom: 6px; }
.chat-meta {
  display: flex; align-items: center; gap: 8px; margin-bottom: 5px;
  font-family: var(--mono); font-size: 11px; color: var(--fg-3); letter-spacing: .02em;
}
.chat-time { font-variant-numeric: tabular-nums; }
.chat-text {
  font-size: 14px; line-height: 1.65; color: var(--fg); white-space: pre-wrap; word-break: break-word;
  padding: 10px 14px; border-radius: 14px;
}
.chat-user .chat-text { background: var(--ub, #e8e6df); color: var(--ub-fg, var(--fg)); border-bottom-right-radius: 4px; }
.chat-assistant .chat-text { background: var(--surface-2); border-bottom-left-radius: 4px; }
.chat-msg.err .chat-text { background: color-mix(in srgb, var(--err) 10%, transparent); color: var(--err); }
.chat-thinking { font-size: 14px; color: var(--fg-2); display: flex; align-items: center; }
.chat-spinner {
  display: inline-block; width: 12px; height: 12px; margin-right: 8px; flex: none;
  border-radius: 50%; border: 2px solid var(--line-strong); border-top-color: var(--accent);
  animation: chspin .8s linear infinite;
}
@keyframes chspin { to { transform: rotate(360deg); } }

/* Composer（0.14.0）：工具 + 模型 pill + 输入 + 发送全部在同一张卡、同一表面色 */
.chat-compose { flex: none; padding: 10px 2px 16px; }
.chat-card {
  display: flex; flex-direction: column; gap: 6px;
  background: var(--surface); border: 1px solid var(--line-strong);
  border-radius: 16px; padding: 8px 10px 8px 12px;
  box-shadow: var(--shadow-sm);
  transition: border-color 140ms var(--ease, ease), box-shadow 140ms var(--ease, ease);
}
.chat-card:focus-within { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
.composer-top { display: flex; align-items: center; gap: 2px; }
.composer-sp { flex: 1; }
.chat-tool {
  width: 30px; height: 30px; display: inline-flex; align-items: center; justify-content: center;
  border: none; background: transparent; color: var(--fg-3); cursor: pointer; border-radius: 9px;
  transition: background 120ms, color 120ms;
}
.chat-tool:hover { background: var(--surface-2); color: var(--fg); }
.chat-tool svg { width: 16px; height: 16px; }
.chat-model { width: 176px; flex: none; }
.chat-model .n-base-selection,
.chat-model .n-base-selection .n-base-selection__border,
.chat-model .n-base-selection .n-base-selection__state-border { border-radius: 999px !important; }
.chat-model .n-base-selection { min-height: 28px !important; }
.chat-model .n-base-selection .n-base-selection-label { height: 28px; line-height: 28px; font-size: 12px; padding: 0 10px; }
.composer-mid { display: flex; align-items: flex-end; gap: 10px; }
.composer-mid .n-input { flex: 1; min-width: 0; }
/* 输入框自身不再画边/画底：整张卡是唯一的输入表面（深色不会再出现发白的内框） */
.chat-card .n-input { background: transparent !important; }
.chat-card .n-input .n-input-wrapper { min-height: 24px !important; padding: 0 !important; background: transparent !important; align-items: center; }
.chat-card .n-input .n-input__border,
.chat-card .n-input .n-input__state-border { display: none !important; }
.chat-card .n-input.n-input--focus { box-shadow: none !important; }
.chat-card .n-input .n-input__textarea-el { padding: 4px 0 !important; font-size: 14px; line-height: 1.55; }
.composer-send { flex: none; height: 34px; min-height: 34px !important; border-radius: 10px; }
.composer-foot { display: flex; align-items: center; gap: 10px; padding: 0 2px 0 4px; font-size: 11px; color: var(--fg-3); }
.chat-clear { font-size: 11px; color: var(--fg-3); cursor: pointer; padding: 0 4px; }
.chat-clear:hover { color: var(--err); }
.chat-channel { color: var(--accent); }
</style>