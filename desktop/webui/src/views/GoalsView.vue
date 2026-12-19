<!-- 持续目标页（/goal 循环）：立目标 → 反复推进（每轮跑 Agent，产出并进进展注记）→ 完成/暂停。 -->
<script setup>
import { ref, computed, onMounted } from 'vue';
import { NButton, NInput } from 'naive-ui';
import { API } from '../api.js';

const list = ref([]);
const activeId = ref('');
const active = ref(null);
const newTitle = ref('');
const newMax = ref('');
const busy = ref(false);

const STATUS_TEXT = { active: '推进中', paused: '已暂停', done: '已完成' };
const STATUS_CLS = { active: 'st-active', paused: 'st-paused', done: 'st-done' };

async function refreshList() {
  const r = await API.get('/api/agent/goals');
  if (r.ok) {
    list.value = r.data.goals || [];
    if (!activeId.value && list.value.length) open(list.value[0].id);
  }
}

async function open(id) {
  activeId.value = id;
  const r = await API.get('/api/agent/goals/' + id);
  active.value = r.ok ? r.data : null;
}

async function createGoal() {
  const title = newTitle.value.trim();
  if (!title) return;
  const maxRuns = parseInt(newMax.value, 10) || 0;
  const r = await API.post('/api/agent/goals', { title, maxRuns });
  if (r.ok) {
    newTitle.value = ''; newMax.value = '';
    await refreshList();
    open(r.data.id);
  } else {
    alert('立目标失败：' + (r.error || '未知错误'));
  }
}

async function advance() {
  if (!activeId.value || busy.value) return;
  busy.value = true;
  const r = await API.post('/api/agent/goals/' + activeId.value + '/advance', {});
  busy.value = false;
  if (r.ok && r.data && r.data.reply) {
    await open(activeId.value);
    await refreshList();
  } else {
    alert('推进失败：' + ((r.data && r.data.error) || r.error || '未知错误'));
  }
}

async function setStatus(status) {
  const r = await API.post('/api/agent/goals/' + activeId.value + '/status', { status });
  if (r.ok) { await open(activeId.value); await refreshList(); }
  else alert('改状态失败：' + (r.error || '未知错误'));
}

async function removeGoal() {
  if (!window.confirm('删除这个目标？')) return;
  const r = await API.call('/api/agent/goals/' + activeId.value, 'DELETE');
  if (r.ok) { activeId.value = ''; await refreshList(); }
  else alert('删除失败：' + (r.error || '未知错误'));
}

onMounted(refreshList);
</script>

<template>
  <div class="bz-page goals-page">
    <aside class="goals-list">
      <div class="goals-list-head">持续目标</div>
      <div
        v-for="g in list"
        :key="g.id"
        class="goal-item"
        :class="{ on: g.id === activeId }"
        @click="open(g.id)">
        <span class="goal-title">{{ g.title }}</span>
        <span class="goal-meta">{{ STATUS_TEXT[g.status] }} · {{ g.runCount }}轮</span>
      </div>
      <div class="goal-new">
        <NInput v-model:value="newTitle" placeholder="目标一句话（如：把待办清单整理成三档）" size="small" />
        <div class="goal-new-row">
          <NInput v-model:value="newMax" placeholder="max=N（可选）" size="small" />
          <NButton size="small" type="primary" :disabled="!newTitle.trim()" @click="createGoal">立目标</NButton>
        </div>
      </div>
    </aside>
    <section class="goals-main">
      <header class="bz-head">
        <b>{{ active ? active.title : '目标' }}</b>
        <span class="goal-status" :class="STATUS_CLS[active && active.status]" v-if="active">{{ STATUS_TEXT[active.status] }}</span>
        <span class="goal-actions" v-if="active">
          <NButton size="small" type="primary" :loading="busy" :disabled="active.status !== 'active'" @click="advance">推进一次</NButton>
          <NButton size="small" v-if="active.status === 'active'" @click="setStatus('paused')">暂停</NButton>
          <NButton size="small" v-if="active.status === 'paused'" @click="setStatus('active')">恢复</NButton>
          <NButton size="small" v-if="active.status !== 'done'" @click="setStatus('done')">完成</NButton>
          <NButton size="small" quaternary @click="removeGoal">删</NButton>
        </span>
      </header>
      <div class="goal-note" v-if="active && active.note">
        <div class="goal-note-title">进展注记</div>
        <pre class="goal-note-body">{{ active.note }}</pre>
      </div>
      <div class="goal-empty" v-else-if="active">还没有进展，点「推进一次」开始</div>
      <div class="goal-empty" v-else>立一个目标开始</div>
    </section>
  </div>
</template>

<style scoped>
.goals-page { display: flex; height: 100%; }
.goals-list {
  width: 240px; flex: none; border-right: 1px solid var(--bz-line, #eae8e7);
  padding: 8px; overflow-y: auto; display: flex; flex-direction: column; gap: 4px;
}
.goals-list-head { font-weight: 600; padding: 4px 6px 8px; }
.goal-item {
  padding: 8px; border-radius: 6px; cursor: pointer; font-size: 13px;
  display: flex; flex-direction: column; gap: 2px;
}
.goal-item:hover { background: var(--bz-hover, #f0eee8); }
.goal-item.on { background: var(--bz-hover, #e8e6df); }
.goal-title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.goal-meta { font-size: 11px; color: var(--bz-muted, #737373); }
.goal-new { display: flex; flex-direction: column; gap: 6px; margin-top: 10px; }
.goal-new-row { display: flex; gap: 6px; }
.goal-main { flex: 1; display: flex; flex-direction: column; min-width: 0; padding: 16px; }
.goals-main { flex: 1; display: flex; flex-direction: column; min-width: 0; padding: 16px; gap: 12px; }
.goal-status { font-size: 12px; margin-left: 8px; }
.st-active { color: var(--ok); }
.st-paused { color: var(--warn); }
.st-done { color: var(--bz-muted, #737373); }
.goal-actions { margin-left: auto; display: flex; gap: 6px; }
.goal-note { flex: 1; overflow: auto; background: var(--bz-hover, #f0eee8); border: 1px solid var(--bz-line, #eae8e7); border-radius: 8px; padding: 12px; }
.goal-note-title { font-weight: 600; margin-bottom: 8px; }
.goal-note-body { white-space: pre-wrap; font: inherit; margin: 0; }
.goal-empty { color: var(--bz-muted, #737373); margin-top: 40px; text-align: center; }
</style>
