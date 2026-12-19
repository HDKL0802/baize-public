<!-- 模型雷达（m03608 方向④）：每模型一张六边形雷达 + 关键数字。 -->
<script setup>
import { ref, computed, onMounted } from 'vue';
import { API } from '../api.js';

const stats = ref([]);
const AXES = ['完成率', '平均步数', '速度', 'token 用量', '最近活跃', '稳定性'];

const R = 60;
const CX = 70, CY = 70;

function axisPoint(i, ratio) {
  const ang = -Math.PI / 2 + (i * 2 * Math.PI) / AXES.length;
  return [CX + R * ratio * Math.cos(ang), CY + R * ratio * Math.sin(ang)];
}

function polyPoints(ratios) {
  return ratios.map((r, i) => axisPoint(i, Math.max(0, Math.min(1, r))).map(n => n.toFixed(1)).join(',')).join(' ');
}

function gridRings() {
  const rings = [];
  for (let g = 1; g <= 3; g++) {
    rings.push(Array.from({ length: AXES.length }, (_, i) => axisPoint(i, g / 3).map(n => n.toFixed(1)).join(',')).join(' '));
  }
  return rings;
}

function normalize(s, all) {
  const runs = s.runs || 0;
  const completion = runs ? s.done / runs : 0;
  const stability = runs ? 1 - s.failed / runs : 0;
  const maxSteps = Math.max(20, ...all.map(x => x.avgSteps || 0));
  const maxSecs = Math.max(60, ...all.map(x => x.avgSeconds || 0));
  const maxTokens = Math.max(1000, ...all.map(x => x.tokens || 0));
  const now = Date.now();
  const recency = s.lastAt ? Math.max(0, 1 - (now - s.lastAt) / (30 * 24 * 3600 * 1000)) : 0;
  return [
    completion,
    (s.avgSteps || 0) / maxSteps,
    maxSecs ? Math.max(0, 1 - (s.avgSeconds || 0) / maxSecs) : 0,
    (s.tokens || 0) / maxTokens,
    recency,
    stability,
  ];
}

const cards = computed(() => {
  const all = stats.value;
  if (!all.length) return [];
  return all.map(s => ({ ...s, ratios: normalize(s, all) }));
});

function fmtTime(ts) {
  if (!ts) return '从未';
  const d = new Date(ts);
  const p = n => String(n).padStart(2, '0');
  return (d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
}

async function refresh() {
  const r = await API.get('/api/agent/models/stats');
  if (r.ok) stats.value = r.data.stats || [];
}

onMounted(refresh);
</script>

<template>
  <div class="bz-page models-page">
    <header class="bz-head">
      <b>模型雷达</b>
      <span class="models-sub">每模型一张六维雷达（完成率 / 步数 / 速度 / token / 活跃 / 稳定性）</span>
      <NButton size="small" @click="refresh">刷新</NButton>
    </header>
    <div v-if="!cards.length" class="models-empty">
      还没有运行数据。跑几轮任务后这里会出现每模型的雷达图。
    </div>
    <div v-else class="models-grid">
      <div v-for="c in cards" :key="c.provider" class="model-card">
        <svg viewBox="0 0 140 140" class="radar">
          <polygon v-for="(p, gi) in gridRings()" :key="'g' + gi" :points="p" class="ring" />
          <polygon :points="polyPoints(c.ratios)" class="shape" />
          <text v-for="(ax, i) in AXES" :key="'a' + i"
            :x="axisPoint(i, 1.22)[0]" :y="axisPoint(i, 1.22)[1] + 3"
            class="axis-label" text-anchor="middle" font-size="8">{{ ax }}</text>
        </svg>
        <div class="model-name">{{ c.provider }}</div>
        <div class="model-nums">
          <span>运行 {{ c.runs }}</span>
          <span>完成 {{ c.done }}</span>
          <span>失败 {{ c.failed }}</span>
          <span>平均 {{ c.avgSteps.toFixed(1) }} 步</span>
          <span>平均 {{ c.avgSeconds.toFixed(1) }}s</span>
          <span>token {{ c.tokens }}</span>
          <span>最近 {{ fmtTime(c.lastAt) }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.models-page { padding: 12px; }
.models-sub { font-size: 12px; color: var(--bz-muted, #737373); margin-left: 8px; }
.models-empty {
  color: var(--bz-muted, #737373); text-align: center; margin-top: 60px; padding: 0 24px;
}
.models-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 12px; }
.model-card {
  border: 1px solid var(--bz-line, #eae8e7); border-radius: 10px; padding: 8px;
  display: flex; flex-direction: column; align-items: center; gap: 4px;
}
.radar { width: 140px; height: 140px; }
.ring { fill: none; stroke: var(--bz-line, #eae8e7); stroke-width: 0.5; }
.shape {
  fill: var(--accent-soft); stroke: var(--accent); stroke-width: 1.2;
}
.axis-label { fill: var(--bz-muted, #737373); }
.model-name { font-weight: 600; font-size: 13px; }
.model-nums {
  display: flex; flex-wrap: wrap; gap: 4px 10px; font-size: 11px;
  color: var(--bz-muted, #737373); justify-content: center;
}
</style>