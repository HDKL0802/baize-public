<!-- 会话页（主子对话，m03608 方向④）：主对话 + 按方向派单的子对话。 -->
<script setup>
import { ref, computed, onMounted, nextTick } from 'vue';
import { NButton, NInput, NIcon } from 'naive-ui';
import { API } from '../api.js';

const list = ref([]);          // 会话列表
const activeId = ref('');     // 当前打开的会话
const active = ref(null);     // 当前会话（含消息）
const input = ref('');
const busy = ref(false);
const newDir = ref('');        // 新子对话方向
const newTitle = ref('');
const boxRef = ref(null);

const activeMsgs = computed(() => (active.value && active.value.messages) || []);

// 会话树：主对话置顶，其余按 parentId 挂主对话下（0.8.7 起列表即树）
const tree = computed(() => {
  const main = list.value.filter(c => !c.parentId);
  const kids = list.value.filter(c => c.parentId);
  return { main, kids };
});

async function feedToMain(childId) {
  const r = await API.post('/api/agent/conversations/conv-main/feed', { childId });
  if (!r.ok) { alert('回传失败：' + (r.error || '未知错误')); return; }
  await refreshList();
  if (activeId.value === 'conv-main') open('conv-main');
}

async function deleteConv(id) {
  if (!window.confirm('删除这个会话？子会话会挂回主对话。')) return;
  const r = await API.call('/api/agent/conversations/' + id, 'DELETE');
  if (!r.ok) { alert('删除失败：' + (r.error || '未知错误')); return; }
  if (activeId.value === id) activeId.value = '';
  await refreshList();
  if (!activeId.value && list.value.length) open(list.value[0].id);
  else if (active.value) open(activeId.value);
}

function nowText() {
  const d = new Date(), p = n => String(n).padStart(2, '0');
  return p(d.getHours()) + ':' + p(d.getMinutes());
}

async function refreshList() {
  const r = await API.get('/api/agent/conversations');
  if (r.ok) {
    list.value = r.data.conversations || [];
    if (!activeId.value && list.value.length) open(list.value[0].id);
  }
}

async function open(id) {
  activeId.value = id;
  const r = await API.get('/api/agent/conversations/' + id);
  active.value = r.ok ? r.data : null;
  await nextTick(); scrollBottom();
}

async function createSub() {
  const dir = newDir.value.trim();
  if (!dir) return;
  const r = await API.post('/api/agent/conversations', {
    direction: dir,
    title: newTitle.value.trim() || dir + '子对话',
    parentId: 'conv-main',
  });
  if (r.ok) {
    newDir.value = ''; newTitle.value = '';
    await refreshList();
    open(r.data.id);
  }
}

async function send() {
  const text = input.value.trim();
  if (!text || busy.value || !activeId.value) return;
  input.value = '';
  busy.value = true;
  await nextTick(); scrollBottom();
  const r = await API.post('/api/agent/conversations/' + activeId.value + '/run',
    { text, strictness: 'mid', wait: true });
  if (r.ok && r.data && r.data.reply) {
    active.value.messages.push({
      role: 'assistant', text: r.data.reply, direction: active.value.direction,
      createdAt: Date.now(),
    });
    active.value.messageCount = (active.value.messageCount || 0) + 1;
  } else {
    active.value.messages.push({
      role: 'assistant',
      text: '请求失败：' + ((r.data && r.data.error) || r.error || '未知错误'),
      direction: active.value.direction, createdAt: Date.now(), error: true,
    });
  }
  busy.value = false;
  await nextTick(); scrollBottom();
}

function scrollBottom() {
  if (boxRef.value) boxRef.value.scrollTop = boxRef.value.scrollHeight;
}

onMounted(refreshList);
</script>

<template>
  <div class="bz-page conv-page">
    <aside class="conv-list">
      <div class="conv-list-head">会话</div>
      <div
        v-for="c in tree.main"
        :key="c.id"
        class="conv-item main"
        :class="{ on: c.id === activeId }"
        @click="open(c.id)"
      >
        <span class="conv-dir">{{ c.direction }}</span>
        <span class="conv-title">{{ c.title || c.direction }}</span>
        <span class="conv-count">{{ c.messageCount || 0 }}</span>
      </div>
      <div
        v-for="c in tree.kids"
        :key="c.id"
        class="conv-item child"
        :class="{ on: c.id === activeId }"
        @click="open(c.id)"
      >
        <span class="conv-dir">{{ c.direction }}</span>
        <span class="conv-title">{{ c.title || c.direction }}</span>
        <span class="conv-count">{{ c.messageCount || 0 }}</span>
        <NButton size="tiny" :disabled="!(c.messageCount > 0)" @click.stop="feedToMain(c.id)">回传</NButton>
        <NButton size="tiny" quaternary @click.stop="deleteConv(c.id)">删</NButton>
      </div>
      <div class="conv-new">
        <NInput v-model:value="newDir" placeholder="方向（如：汇编）" size="small" />
        <NInput v-model:value="newTitle" placeholder="标题（可选）" size="small" />
        <NButton size="small" type="primary" :disabled="!newDir.trim()" @click="createSub">
          新建子对话
        </NButton>
      </div>
    </aside>
    <section class="conv-main">
      <header class="bz-head">
        <b>{{ active ? active.direction + ' · ' + (active.title || '') : '会话' }}</b>
        <span class="conv-sub" v-if="active && active.parentId">挂主对话</span>
      </header>
      <div class="conv-msgs" ref="boxRef">
        <div v-if="!activeMsgs.length" class="conv-empty">还没有消息</div>
        <div
          v-for="(m, i) in activeMsgs"
          :key="i"
          class="msg"
          :class="[m.role, { err: m.error, feed: m.isFeed }]"
        >
          <span v-if="m.isFeed" class="feed-tag">{{ m.direction }}</span>
          <div class="msg-text">{{ m.text }}</div>
        </div>
      </div>
      <footer class="conv-composer">
        <NInput
          v-model:value="input"
          type="textarea"
          :autosize="{ minRows: 1, maxRows: 4 }"
          placeholder="给这个会话发消息…"
          :disabled="busy"
          @keydown.enter.exact.prevent="send"
        />
        <NButton type="primary" :loading="busy" :disabled="!input.trim()" @click="send">
          发送
        </NButton>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.conv-page { display: flex; height: 100%; }
.conv-list {
  width: 220px; flex: none; border-right: 1px solid var(--bz-line, #eae8e7);
  padding: 8px; overflow-y: auto; display: flex; flex-direction: column; gap: 4px;
}
.conv-list-head { font-weight: 600; padding: 4px 6px 8px; }
.conv-item {
  display: flex; align-items: center; gap: 6px; padding: 6px 8px;
  border-radius: 6px; cursor: pointer; font-size: 13px;
}
.conv-item:hover { background: var(--bz-hover, #f0eee8); }
.conv-item.on { background: var(--bz-hover, #e8e6df); }
.conv-item.main { font-weight: 600; }
.conv-item.child { padding-left: 20px; }
.conv-item .n-button { flex: none; }
.feed-tag {
  flex: none; font-size: 10px; color: #fff; background: var(--bz-accent, #0a84ff);
  border-radius: 3px; padding: 0 4px; margin-bottom: 3px; display: inline-block;
}
.msg.feed { border-left: 3px solid var(--bz-accent, #0a84ff); }
.conv-dir {
  flex: none; font-size: 11px; color: var(--bz-muted, #737373);
  border: 1px solid var(--bz-line, #eae8e7); border-radius: 4px; padding: 0 4px;
}
.conv-title { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.conv-count { flex: none; font-size: 11px; color: var(--bz-muted, #737373); }
.conv-new { display: flex; flex-direction: column; gap: 6px; margin-top: 10px; }
.conv-main { flex: 1; display: flex; flex-direction: column; min-width: 0; }
.conv-sub { font-size: 12px; color: var(--bz-muted, #737373); margin-left: 8px; }
.conv-msgs { flex: 1; overflow-y: auto; padding: 12px 16px; display: flex; flex-direction: column; gap: 10px; }
.conv-empty { color: var(--bz-muted, #737373); text-align: center; margin-top: 40px; }
.msg { max-width: 78%; padding: 8px 12px; border-radius: 10px; font-size: 14px; line-height: 1.6; white-space: pre-wrap; }
.msg.user { align-self: flex-end; background: var(--ub, #e8e6df); color: var(--ub-fg, var(--fg)); }
.msg.assistant { align-self: flex-start; background: var(--surface-2); }
.msg.err { background: color-mix(in srgb, var(--err) 10%, transparent); color: var(--err); }
.msg-text { white-space: pre-wrap; }
.conv-composer {
  display: flex; gap: 8px; padding: 10px 12px; border-top: 1px solid var(--bz-line, #eae8e7);
}
.conv-composer .n-input { flex: 1; }
</style>