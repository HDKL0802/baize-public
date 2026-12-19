<template>
  <div class="chat-view">
    <div class="chat-top-grad"></div>

    <!-- 顶部 -->
    <header class="chat-hdr">
      <div class="chat-brand">
        <img class="chat-mark" src="/bz-mark.png" alt="白泽" />
        <b>白泽</b>
      </div>
      <div class="chat-hdr-acts">
        <button class="chat-hdr-btn" title="新会话" @click="onNewChat">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4.5H6.5A2.5 2.5 0 0 0 4 7v9.5A2.5 2.5 0 0 0 6.5 19H16a2.5 2.5 0 0 0 2.5-2.5V11"/><path d="M16.2 4.3l3.5 3.5L12.5 15l-3.8.6.6-3.8 6.9-7.5z"/></svg>
        </button>
      </div>
    </header>

    <!-- 消息区 -->
    <div ref="listEl" class="chat-list">
      <div v-if="!msgs.length" class="m-empty">
        <img class="m-empty-mark" src="/bz-mark.png" alt="白泽" />
        <p>还没有对话，在下方说第一句话吧</p>
      </div>
      <template v-else>
        <div class="chat-today">{{ dayLabel }}</div>
        <div v-for="(m, i) in msgs" :key="m.id" :class="['msg-row', m.role === 'user' ? 'mine' : 'agent']">
          <!-- 卡片消息 -->
          <div v-if="m.kind === 'card' && m.card" class="msg-card">
            <div class="m-card-title">{{ m.card.title || '确认' }}</div>
            <div class="msg-card-body">{{ m.card.text || m.card.detail || '' }}</div>
            <div v-if="m.pending" class="msg-card-actions">
              <button class="m-btn sm" @click="onCardOk(m, i)">确认</button>
              <button class="m-btn ghost" @click="onCardCancel(m, i)">取消</button>
            </div>
            <div v-else-if="m.cardResult" class="msg-card-result">{{ m.cardResult }}</div>
          </div>
          <!-- 用户气泡 -->
          <div v-else-if="m.role === 'user'" class="bubble-user">
            <span class="msg-text">{{ m.text }}</span>
            <span v-if="m.ts" class="msg-time">{{ fmtTime(m.ts) }}</span>
          </div>
          <!-- 白泽正文（无气泡） -->
          <div v-else class="msg-agent">
            <span class="msg-text">{{ m.text }}</span>
            <span v-if="m.ts" class="msg-time">{{ fmtTime(m.ts) }}</span>
          </div>
        </div>
      </template>
      <div v-if="sending" class="msg-row agent">
        <div class="msg-agent typing">白泽思考中…</div>
      </div>
    </div>

    <!-- 底部输入区 -->
    <div class="chat-bottom">
      <!-- 附件菜单 -->
      <div v-if="attachMenu" class="chat-attach-menu">
        <button class="attach-item" @click="onAttach('todo')">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="3.5" width="17" height="17" rx="3"/><path d="M8 12l2.8 2.8L16.5 9"/></svg>
          添加待办卡片
        </button>
        <button class="attach-item" @click="onAttach('password')">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="14" r="4"/><path d="M11 11l8-8M16 4l3 3M14 6l2.5 2.5"/></svg>
          添加密码卡片
        </button>
        <button class="attach-item" @click="onAttach('file')">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/></svg>
          添加文件（暂不支持）
        </button>
      </div>
      <div class="input-card">
        <button class="roundbtn tool" title="附件" @click="attachMenu = !attachMenu">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12l-8.5 8.5a5 5 0 0 1-7-7L14 5a3.5 3.5 0 0 1 5 5L10.5 17"/></svg>
        </button>
        <input
          v-model="draft"
          class="input-text"
          type="text"
          placeholder="给白泽说点什么…"
          @keyup.enter="onSend"
        />
        <button class="roundbtn send" title="发送" :disabled="sending || !draft.trim()" @click="onSend">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V5M6 11l6-6 6 6"/></svg>
        </button>
      </div>
      <div class="chat-foot">
        <select class="chat-agent" v-model="agentName">
          <option value="">白泽（默认）</option>
          <option v-for="a in agents" :key="a" :value="a">{{ a }}</option>
        </select>
        <span class="chat-hint">Enter 发送</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue';
import { useStore } from '../store.js';
import { agentRun, uid, fmtTime } from '../api.js';

const store = useStore();

const msgs = computed(() => store.getChat());
const agents = computed(() => store.settings.chatAgents || []);
const agentName = ref('');
const draft = ref('');
const sending = ref(false);
const attachMenu = ref(false);
const listEl = ref(null);

const agentLabel = computed(() => agentName.value || '白泽');

const dayLabel = computed(() => {
  const first = msgs.value[0];
  const ts = first && first.ts ? new Date(first.ts) : new Date();
  const now = new Date();
  const sameDay =
    ts.getFullYear() === now.getFullYear() &&
    ts.getMonth() === now.getMonth() &&
    ts.getDate() === now.getDate();
  return sameDay ? '今天' : (ts.getMonth() + 1) + '月' + ts.getDate() + '日';
});

function scrollBottom() {
  nextTick(() => {
    if (listEl.value) listEl.value.scrollTop = listEl.value.scrollHeight;
  });
}

watch(msgs, scrollBottom, { immediate: true });

let saveTimer = null;
let pendingMsgs = null;
function queueSave() {
  if (saveTimer) clearTimeout(saveTimer);
  saveTimer = setTimeout(() => {
    store.saveChat(pendingMsgs);
    pendingMsgs = null;
    saveTimer = null;
  }, 500);
}
function pushMsg(m) {
  pendingMsgs = msgs.value.concat(m);
  queueSave();
}
onBeforeUnmount(() => {
  if (pendingMsgs && saveTimer) {
    clearTimeout(saveTimer);
    store.saveChat(pendingMsgs);
    pendingMsgs = null;
    saveTimer = null;
  }
});

async function onSend() {
  const text = draft.value.trim();
  if (!text || sending.value) return;
  draft.value = '';
  attachMenu.value = false;
  pushMsg({ id: uid(), role: 'user', text, ts: Date.now() });
  await runAgent(text);
}

async function runAgent(goal) {
  sending.value = true;
  try {
    const r = await agentRun(goal, true, agentName.value || undefined);
    if (r.ok) {
      const reply = (r.data && (r.data.reply || r.data.text || r.data.result)) || '（白泽已处理，没有返回文字）';
      pushMsg({ id: uid(), role: 'agent', text: String(reply), ts: Date.now() });
    } else {
      pushMsg({ id: uid(), role: 'agent', text: '出错了：' + (r.error || '未知'), ts: Date.now(), err: true });
    }
  } finally {
    sending.value = false;
  }
}

function onNewChat() {
  store.newChat();
}

/* ---------- 卡片消息 ---------- */
function onAttach(kind) {
  attachMenu.value = false;
  if (kind === 'todo') {
    pushMsg({
      id: uid(), role: 'agent', kind: 'card', ts: Date.now(), pending: true,
      card: { type: 'todo', title: '要加一条待办', text: '「' + (draft.value || '新待办') + '」', detail: '' },
    });
    draft.value = '';
  } else if (kind === 'password') {
    pushMsg({
      id: uid(), role: 'agent', kind: 'card', ts: Date.now(), pending: true,
      card: { type: 'password', title: '要存一条密码', text: '「' + (draft.value || '新密码条目') + '」', detail: '' },
    });
    draft.value = '';
  } else {
    pushMsg({ id: uid(), role: 'agent', text: '文件附件功能开发中，敬请期待。', ts: Date.now() });
  }
}

function onCardOk(m, i) {
  m.pending = false;
  m.cardResult = '已确认（演示）';
  pendingMsgs = msgs.value;
  queueSave();
  if (m.card.type === 'todo') {
    // 顺带把内容落到待办里
    const list = store.getTodos();
    list.push({ id: uid(), title: (m.card.text || '').replace(/^「|」$/g, '') || '新待办', done: false, ts: Date.now(), owner: '我' });
    store.saveTodos(list);
  }
}

function onCardCancel(m, i) {
  m.pending = false;
  m.cardResult = '已取消';
  store.saveChat(msgs.value);
}

onMounted(() => {
  store.loadChats();
});
</script>

<style scoped>
.chat-view {
  position: relative;
  display: flex;
  flex-direction: column;
  height: 100vh;
  height: 100dvh;
  background: var(--bg);
  overflow: hidden;
}
.chat-top-grad {
  position: absolute;
  left: 0; right: 0; top: 0;
  height: 230px;
  background: linear-gradient(180deg, var(--top-a) 0%, var(--top-b) 55%, transparent 100%);
  pointer-events: none;
}
.chat-hdr {
  position: relative;
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: calc(8px + env(safe-area-inset-top, 0px)) 18px 10px;
}
.chat-brand { display: flex; align-items: center; gap: 9px; min-width: 0; }
.chat-mark { width: 28px; height: 28px; border-radius: 9px; display: block; }
.chat-brand b { font-size: 17px; font-weight: 600; letter-spacing: .01em; }
.chat-hdr-acts { display: flex; gap: 6px; }
.chat-hdr-btn {
  width: 34px; height: 34px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border-radius: 12px;
  border: 1px solid var(--line);
  background: color-mix(in srgb, var(--surface) 55%, transparent);
  color: var(--fg-2);
  cursor: pointer;
  transition: background 120ms var(--ease-in), color 120ms var(--ease-in);
}
.chat-hdr-btn svg { width: 17px; height: 17px; display: block; }
.chat-hdr-btn:active { background: var(--surface-2); color: var(--fg); }

.chat-list {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 2px 22px 14px;
}
.chat-today {
  text-align: center;
  font-size: 11.5px;
  color: var(--fg-3);
  letter-spacing: .04em;
  margin: 6px 0 2px;
}
.msg-row { display: flex; }
.msg-row.mine { justify-content: flex-end; }
.msg-row.agent { justify-content: flex-start; }
.msg-text { white-space: pre-wrap; word-break: break-word; }
.bubble-user {
  max-width: 78%;
  background: var(--ub, #e8e6df);
  color: var(--ub-fg, var(--fg));
  border-radius: 18px 18px 5px 18px;
  padding: 9px 14px;
  font-size: 14.5px;
  line-height: 1.55;
}
.bubble-user .msg-text { display: block; }
.msg-agent {
  max-width: 100%;
  font-size: 15.5px;
  line-height: 1.68;
  letter-spacing: .005em;
  color: var(--fg);
}
.msg-agent .msg-text { display: block; }
.msg-agent.typing { color: var(--fg-2); }
.msg-time {
  display: block;
  margin-top: 4px;
  font-size: 10px;
  color: var(--fg-3);
}
.bubble-user .msg-time { text-align: right; }

/* 卡片消息 */
.msg-card {
  max-width: 84%;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 14px;
  padding: 14px;
  box-shadow: var(--shadow-sm);
}
.msg-card .m-card-title { margin-bottom: 6px; }
.msg-card-body {
  font-size: 13px;
  color: var(--fg-2);
  margin-bottom: 10px;
  word-break: break-word;
}
.msg-card-actions { display: flex; gap: 8px; }
.msg-card-result { font-size: 11px; color: var(--fg-3); }

/* 底部输入区 */
.chat-bottom {
  position: relative;
  flex: none;
  padding: 18px 16px calc(var(--nav-h) + 24px + env(safe-area-inset-bottom, 0px) + 4px);
  background: linear-gradient(180deg, var(--bot-a) 0%, var(--bot-b) 38%, var(--bot-c) 100%);
}
.input-card {
  display: flex;
  align-items: center;
  gap: 8px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 24px;
  padding: 6px 6px 6px 10px;
  box-shadow: 0 4px 16px rgba(20,20,19,.08);
  transition: border-color 120ms var(--ease-in);
}
.input-card:focus-within { border-color: color-mix(in srgb, var(--accent) 55%, var(--line)); }
.input-text {
  flex: 1;
  min-width: 0;
  border: 0;
  background: none;
  outline: none;
  font: inherit;
  font-size: 15px;
  line-height: 1.4;
  color: var(--fg);
  padding: 6px 0;
}
.input-text::placeholder { color: var(--fg-3); }
.roundbtn {
  flex: none;
  width: 36px; height: 36px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: 0;
  border-radius: 50%;
  cursor: pointer;
  transition: background 120ms var(--ease-in), opacity 120ms var(--ease-in);
}
.roundbtn svg { width: 18px; height: 18px; display: block; }
.roundbtn.tool { background: transparent; color: var(--fg-2); }
.roundbtn.tool:active { background: var(--surface-2); color: var(--fg); }
.roundbtn.send { background: var(--accent); color: #fff; }
.roundbtn.send:active { background: var(--accent-2); }
.roundbtn.send:disabled { opacity: .45; cursor: default; }

.chat-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 10px;
  padding: 0 6px;
}
.chat-agent {
  height: 30px;
  max-width: 160px;
  padding: 0 10px;
  background: color-mix(in srgb, var(--surface) 65%, transparent);
  border: 1px solid var(--line);
  border-radius: 999px;
  color: var(--fg-2);
  font: inherit;
  font-size: 12px;
  outline: none;
}
.chat-agent:focus { border-color: var(--accent); }
.chat-hint { font-size: 11px; letter-spacing: .04em; color: var(--fg-3); }

/* 附件菜单 */
.chat-attach-menu {
  display: flex;
  flex-direction: column;
  margin-bottom: 10px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 16px;
  overflow: hidden;
  box-shadow: var(--shadow-md);
}
.attach-item {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 50px;
  padding: 0 14px;
  background: none;
  border: none;
  border-bottom: 1px solid var(--line);
  color: var(--fg);
  font: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}
.attach-item:last-child { border-bottom: none; }
.attach-item svg { width: 18px; height: 18px; color: var(--fg-3); flex: none; }
.attach-item:active { background: var(--surface-2); }
</style>
