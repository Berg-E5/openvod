<script setup lang="ts">
import { computed } from 'vue';
import {
  Activity,
  AlertTriangle,
  CloudDownload,
  Cpu,
  ExternalLink,
  Film,
  FolderTree,
  HardDrive,
  Layers,
  MessageSquareWarning,
  Plus,
  Search,
  Store,
  Ticket,
  Users,
} from 'lucide-vue-next';
import {
  activeTheme,
  categoryTree,
  collectLogs,
  hotSearches,
  metricsSummary,
  missingSearches,
  navigate,
  openGuestbookCount,
  openReportsCount,
  orders,
  pendingCommentsCount,
  pluginStates,
  sseConnected,
  stats,
  userTotal,
} from '../stores/adminStore';

const categoryBars = computed(() => {
  const roots = categoryTree.value.filter((c) => (c.model_type || 'video') === 'video');
  const maxVal = Math.max(1, ...roots.map((r) => r.item_count || 0));
  return roots.slice(0, 8).map((r) => ({
    id: r.id,
    name: r.name,
    count: r.item_count || 0,
    childrenCount: (r.children || []).length,
    pct: (r.item_count || 0) > 0 ? Math.max(4, Math.round(((r.item_count || 0) / maxVal) * 100)) : 0,
  }));
});

const enabledPluginsCount = computed(() => pluginStates.value.filter((p) => p.is_enabled).length);
const totalTodos = computed(() => openReportsCount.value + openGuestbookCount.value + pendingCommentsCount.value);
const paidOrdersCount = computed(() => orders.value.filter((o) => o.status === 'paid').length);
</script>

<template>
  <div class="dash-page">
    <!-- Hero Quick-Action Strip -->
    <div class="card hero-strip">
      <div class="hero-left">
        <h1>站长运营工作台</h1>
        <p>实时掌握片库分布、采集与转码状态、待处理工单及全站检索热词。</p>
      </div>
      <div class="ops">
        <button type="button" class="btn primary" @click="navigate('videos')">
          <Plus :size="15" /> 管理影片
        </button>
        <button type="button" class="btn secondary" @click="navigate('categories')">
          <FolderTree :size="15" /> 分类树
        </button>
        <button type="button" class="btn secondary" @click="navigate('collector')">
          <CloudDownload :size="15" /> 采集补片
        </button>
        <button type="button" class="btn secondary" @click="navigate('store')">
          <Store :size="15" /> 应用商店
        </button>
        <a href="/" target="_blank" class="btn soft">
          <ExternalLink :size="14" /> 预览前台
        </a>
      </div>
    </div>

    <!-- 6 KPI Cards -->
    <div class="kpi-grid">
      <div class="kpi-card" @click="navigate('videos')">
        <div>
          <div class="kpi-label">影片片库总数</div>
          <div class="kpi-value">{{ stats.videos_total }}</div>
          <div class="kpi-sub">{{ stats.categories_total }} 个分类节点</div>
        </div>
        <div class="kpi-icon blue"><Film :size="19" /></div>
      </div>

      <div class="kpi-card" @click="navigate('videos')">
        <div>
          <div class="kpi-label">规范化剧集条数</div>
          <div class="kpi-value">{{ stats.episodes_total }}</div>
          <div class="kpi-sub">多线路独立索引表</div>
        </div>
        <div class="kpi-icon purple"><Layers :size="19" /></div>
      </div>

      <div class="kpi-card" @click="navigate('users')">
        <div>
          <div class="kpi-label">注册会员数</div>
          <div class="kpi-value">{{ userTotal }}</div>
          <div class="kpi-sub">含多级 VIP 与积分账本</div>
        </div>
        <div class="kpi-icon green"><Users :size="19" /></div>
      </div>

      <div class="kpi-card" @click="navigate('collector')">
        <div>
          <div class="kpi-label">采集源 / 自有媒资</div>
          <div class="kpi-value">{{ stats.collect_sources }} <small style="font-size:14px;color:var(--text-muted)">/ {{ stats.media_assets }}</small></div>
          <div class="kpi-sub">MacCMS + FFmpeg 切片</div>
        </div>
        <div class="kpi-icon blue"><HardDrive :size="19" /></div>
      </div>

      <div class="kpi-card" @click="navigate(pendingCommentsCount > 0 ? 'comments' : 'feedback')">
        <div>
          <div class="kpi-label">待处理工单与审核</div>
          <div class="kpi-value" :style="{ color: totalTodos > 0 ? 'var(--warning)' : 'var(--text-primary)' }">{{ totalTodos }}</div>
          <div class="kpi-sub">报错 {{ openReportsCount }} · 求片 {{ openGuestbookCount }} · 待审 {{ pendingCommentsCount }}</div>
        </div>
        <div class="kpi-icon" :class="totalTodos > 0 ? 'amber' : 'green'"><MessageSquareWarning :size="19" /></div>
      </div>

      <div class="kpi-card" @click="navigate('cards')">
        <div>
          <div class="kpi-label">可用卡密 / 已付订单</div>
          <div class="kpi-value">{{ stats.unused_cards ?? 0 }} <small style="font-size:14px;color:var(--text-muted)">/ {{ paidOrdersCount }}</small></div>
          <div class="kpi-sub">弹幕 {{ stats.danmaku_total ?? 0 }} · 影评 {{ stats.comments_total ?? 0 }}</div>
        </div>
        <div class="kpi-icon purple"><Ticket :size="19" /></div>
      </div>
    </div>

    <!-- Row 2: Category Distribution + Runtime Health -->
    <div class="dash-grid">
      <section class="card">
        <div class="card-header">
          <h3 class="card-title"><FolderTree :size="16" /> 各频道分类片量分布</h3>
          <button type="button" class="btn text sm" @click="navigate('categories')">配置分类树 →</button>
        </div>
        <div class="card-body">
          <div v-if="categoryBars.length" class="bar-list">
            <div v-for="b in categoryBars" :key="b.id" class="bar-row">
              <div class="bar-meta">
                <strong>{{ b.name }}</strong>
                <span class="bar-sub">
                  <span v-if="b.childrenCount" class="tag" style="margin-right:6px">{{ b.childrenCount }} 子分类</span>
                  <span class="num">{{ b.count }} 部</span>
                </span>
              </div>
              <div class="bar-track">
                <div class="bar-fill" :style="{ width: b.pct + '%' }" />
              </div>
            </div>
          </div>
          <p v-else class="muted-text">暂无视频分类数据</p>
        </div>
      </section>

      <section class="card">
        <div class="card-header">
          <h3 class="card-title"><Cpu :size="16" /> 系统运行环境与实时指标</h3>
          <div class="ops">
            <a href="/metrics" target="_blank" class="btn text sm">/metrics <ExternalLink :size="12" /></a>
            <span class="tag" :class="sseConnected ? 'green' : 'amber'">{{ sseConnected ? 'SSE 在线' : 'SSE 重连中' }}</span>
          </div>
        </div>
        <div class="card-body">
          <div class="env-grid">
            <div class="env-item">
              <span>当前 SSR 主题</span>
              <strong>{{ activeTheme?.name || '未启用' }} <code>{{ activeTheme?.engine || '-' }}</code></strong>
            </div>
            <div class="env-item">
              <span>缓存与限流驱动</span>
              <strong><code>{{ stats.cache_mode || 'memory' }}</code> · 命中率 {{ metricsSummary ? metricsSummary.cache_hit_rate_pct + '%' : '-' }}</strong>
            </div>
            <div class="env-item">
              <span>HTTP 吞吐与平均耗时</span>
              <strong class="num">{{ metricsSummary ? `${metricsSummary.requests_total} 次 · ${metricsSummary.avg_latency_ms} ms` : '-' }}</strong>
            </div>
            <div class="env-item">
              <span>Go 运行时 / 插件沙箱</span>
              <strong class="num">{{ metricsSummary ? `${metricsSummary.goroutines} 协程 · ${metricsSummary.mem_alloc_mb} MB` : `${enabledPluginsCount} / ${pluginStates.length} 插件` }}</strong>
            </div>
          </div>

          <div class="form-section-title" style="margin-top:16px">最近采集任务流水</div>
          <div v-if="collectLogs.length" class="mini-log-list">
            <div v-for="log in collectLogs.slice(0, 4)" :key="log.id" class="mini-log-row">
              <span><code>#{{ log.id }}</code> 源 {{ log.collect_source_id }} · 第 {{ log.current_page }}/{{ log.total_pages }} 页</span>
              <span class="ops">
                <small class="num">+{{ log.created_count }} / ~{{ log.updated_count }}</small>
                <span class="tag" :class="log.status === 'completed' ? 'green' : log.status === 'failed' ? 'red' : 'amber'">{{ log.status }}</span>
              </span>
            </div>
          </div>
          <p v-else class="muted-text" style="margin:6px 0 0">暂无近期采集任务记录</p>
        </div>
      </section>
    </div>

    <!-- Row 3: Hot Search & Missing Content Alerts -->
    <div class="dash-grid" style="margin-top:16px">
      <section class="card">
        <div class="card-header">
          <h3 class="card-title"><Search :size="16" /> 全站热搜词 TOP 6</h3>
          <button type="button" class="btn text sm" @click="navigate('insights')">完整分析 →</button>
        </div>
        <div class="card-body">
          <div v-if="hotSearches.length" class="rank-list">
            <div v-for="(s, idx) in hotSearches.slice(0, 6)" :key="s.id" class="rank-row">
              <span class="rank-num" :class="{ top: idx < 3 }">{{ idx + 1 }}</span>
              <strong style="flex:1">{{ s.keyword }}</strong>
              <span class="tag blue num">{{ s.hit_count }} 次</span>
              <span class="muted-inline num">{{ s.last_results }} 命中</span>
            </div>
          </div>
          <p v-else class="muted-text">暂无搜索热度记录</p>
        </div>
      </section>

      <section class="card">
        <div class="card-header">
          <h3 class="card-title"><AlertTriangle :size="16" style="color:var(--warning)" /> 缺片告警榜（0 结果搜索）</h3>
          <button type="button" class="btn soft sm" @click="navigate('collector')">
            <Activity :size="13" /> 前往精准补片
          </button>
        </div>
        <div class="card-body">
          <div v-if="missingSearches.length" class="rank-list">
            <div v-for="m in missingSearches.slice(0, 6)" :key="m.id" class="rank-row">
              <strong style="flex:1;color:var(--warning)">{{ m.keyword }}</strong>
              <span class="tag amber num">搜过 {{ m.hit_count }} 次</span>
              <span class="muted-inline">{{ new Date(m.last_searched_at).toLocaleDateString() }}</span>
            </div>
          </div>
          <p v-else class="muted-text">太棒了，当前没有 0 结果缺片记录。</p>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.hero-strip {
  padding: 18px 22px;
  margin-bottom: 16px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  background: linear-gradient(135deg, var(--bg-surface) 60%, var(--brand-soft) 100%);
}
.hero-left h1 {
  margin: 0;
  font-size: 19px;
  font-weight: 700;
}
.hero-left p {
  margin: 3px 0 0;
  font-size: 13px;
  color: var(--text-muted);
}

.dash-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.bar-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.bar-meta {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 13px;
  margin-bottom: 5px;
}
.bar-sub {
  display: inline-flex;
  align-items: center;
  color: var(--text-secondary);
  font-size: 12.5px;
}
.bar-track {
  height: 8px;
  border-radius: 999px;
  background: var(--bg-subtle);
  overflow: hidden;
  border: 1px solid var(--border-subtle);
}
.bar-fill {
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(90deg, var(--brand), #60a5fa);
  transition: width 0.35s ease;
}

.env-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}
.env-item {
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.env-item span { font-size: 12px; color: var(--text-muted); }
.env-item strong { font-size: 13px; color: var(--text-primary); }

.mini-log-list, .rank-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.mini-log-row, .rank-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--bg-subtle);
  font-size: 12.5px;
}
.rank-num {
  width: 22px;
  height: 22px;
  border-radius: 6px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  display: grid;
  place-items: center;
  font-size: 11.5px;
  font-weight: 700;
  color: var(--text-muted);
}
.rank-num.top {
  background: var(--brand);
  border-color: var(--brand);
  color: #ffffff;
}
.muted-text { font-size: 13px; color: var(--text-muted); text-align: center; padding: 18px 0; margin: 0; }
.muted-inline { font-size: 12px; color: var(--text-muted); }

@media (max-width: 960px) {
  .dash-grid { grid-template-columns: 1fr; }
}
</style>
