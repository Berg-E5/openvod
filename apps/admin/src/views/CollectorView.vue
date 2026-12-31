<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import {
  Check,
  ChevronLeft,
  ChevronRight,
  Edit3,
  FolderOpen,
  Layers,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  Sparkles,
  Trash2,
  Wifi,
  XCircle,
  Zap,
} from 'lucide-vue-next';
import {
  adminApi,
  type CollectMappingItem,
  type CollectRules,
  type CollectSourceItem,
  type RemoteCategory,
  type RemotePreviewItem,
} from '../api/client';
import {
  categories,
  collectLogs,
  collectRules,
  collectSources,
  confirmAction,
  originURL,
  promptInput,
  refreshAll,
  toastError,
  toastSuccess,
} from '../stores/adminStore';
import BaseDrawer from '../components/ui/BaseDrawer.vue';
import BaseSwitch from '../components/ui/BaseSwitch.vue';

const CRON_PRESETS = [
  { value: '', label: '关闭定时（仅手动）' },
  { value: '*/30 * * * *', label: '每 30 分钟增量同步' },
  { value: '@hourly', label: '每小时增量同步' },
  { value: '0 */6 * * *', label: '每 6 小时增量同步' },
  { value: '0 3 * * *', label: '每天凌晨 3:00 同步' },
  { value: '__custom__', label: '自定义 Cron 表达式...' },
];

function cronLabel(expr?: string): string {
  const e = (expr || '').trim();
  if (!e) return '仅手动';
  const hit = CRON_PRESETS.find((p) => p.value === e);
  return hit ? hit.label : e;
}

function resolvePreset(expr?: string): string {
  const e = (expr || '').trim();
  return CRON_PRESETS.some((p) => p.value === e && p.value !== '__custom__') ? e : '__custom__';
}

const subTab = ref<'sources' | 'rules'>('sources');
const csForm = reactive({ name: '', api_url: '', rate_limit_qps: 5, cron_preset: '@hourly', cron_custom: '' });
const testMsg = ref('');
const runningAll = ref(false);

// Live 2s polling while any collect job is running
const hasRunningJobs = computed(() => collectLogs.value.some((l) => l.status === 'running'));
let pollTimer: ReturnType<typeof setInterval> | null = null;
let wasRunning = false;

function syncPolling() {
  if (hasRunningJobs.value) {
    wasRunning = true;
    if (!pollTimer) {
      pollTimer = setInterval(async () => {
        try {
          const res = await adminApi.listCollectLogs();
          collectLogs.value = res.items ?? [];
          if (!collectLogs.value.some((l) => l.status === 'running') && wasRunning) {
            wasRunning = false;
            stopPolling();
            toastSuccess('后台采集任务已完成，片库数据已更新');
            void refreshAll();
          }
        } catch {
          // ignore transient poll errors
        }
      }, 2000);
    }
  } else {
    stopPolling();
  }
}

function stopPolling() {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
}

watch(hasRunningJobs, syncPolling, { immediate: true });
onUnmounted(stopPolling);

function progressPct(cur: number, total: number): number {
  if (!total || total <= 0) return cur > 0 ? 50 : 5;
  return Math.min(100, Math.max(5, Math.round((cur / total) * 100)));
}

// Edit CollectSource Drawer
const editingSource = ref<CollectSourceItem | null>(null);
const csEditForm = reactive({
  id: 0,
  name: '',
  api_url: '',
  protocol: 'maccms_json',
  rate_limit_qps: 5,
  cron_preset: '@hourly',
  cron_expr: '@hourly',
  is_enabled: true,
  attach_param: '',
  data_opt: 0,
  filter_from: '',
  filter_year: '',
  sync_pic_opt: 'default',
});

// Unified Resource Hub Drawer (Category Binding + Filtered Live Browser + Collect-by-Category)
const hubSource = ref<CollectSourceItem | null>(null);
const hubLoadingCats = ref(false);
const hubLoadingList = ref(false);
const hubSyncingCats = ref(false);
const remoteCats = ref<RemoteCategory[]>([]);
const mappingSelections = reactive<Record<string, number>>({});
const bindingRemoteId = ref<string | null>(null);
const browseTypeId = ref('');
const browseKeyword = ref('');
const browsePage = ref(1);
const browseTotalPages = ref(1);
const browseTotal = ref(0);
const browseItems = ref<RemotePreviewItem[]>([]);
const browseSelectedIds = ref<number[]>([]);
const browseTargetCat = ref(0);

// Global Rules Form
const rulesForm = reactive({
  filter_keywords_text: '',
  replace_rules_text: '',
  update_fields: ['episodes', 'remarks', 'downloads'] as string[],
  min_year: 0,
  random_hits_min: 0,
  random_hits_max: 0,
  default_status: 1,
  sync_downloads: true,
  push_secret: '',
});

watch(
  collectRules,
  (cr) => {
    rulesForm.filter_keywords_text = (cr.filter_keywords ?? []).join(', ');
    rulesForm.replace_rules_text = (cr.replace_rules ?? []).join('\n');
    rulesForm.update_fields = cr.update_fields ?? ['episodes', 'remarks', 'downloads'];
    rulesForm.min_year = cr.min_year ?? 0;
    rulesForm.random_hits_min = cr.random_hits_min ?? 0;
    rulesForm.random_hits_max = cr.random_hits_max ?? 0;
    rulesForm.default_status = cr.default_status ?? 1;
    rulesForm.sync_downloads = cr.sync_downloads ?? true;
    rulesForm.push_secret = cr.push_secret ?? '';
  },
  { immediate: true },
);

function localCatName(catId: number): string {
  const c = categories.value.find((x) => x.id === catId);
  return c ? c.name : '';
}

async function testConnectivity(apiUrl: string, attachParam = '', updateEdit = false) {
  if (!apiUrl.trim()) return toastError('请先填写资源站接口地址');
  testMsg.value = '正在测试远端连通性...';
  try {
    const res = await adminApi.testCollectSource(apiUrl.trim(), attachParam.trim());
    testMsg.value = res.message;
    if (updateEdit && res.protocol) csEditForm.protocol = res.protocol;
    toastSuccess(res.message);
  } catch (err) {
    testMsg.value = '';
    toastError(err);
  }
}

async function addCollectSource() {
  const cronExpr = csForm.cron_preset === '__custom__' ? csForm.cron_custom.trim() : csForm.cron_preset;
  try {
    await adminApi.createCollectSource({
      name: csForm.name,
      api_url: csForm.api_url,
      rate_limit_qps: csForm.rate_limit_qps,
      cron_expr: cronExpr,
      protocol: 'maccms_json',
      is_enabled: true,
    });
    csForm.name = '';
    csForm.api_url = '';
    toastSuccess('MacCMS 采集源已添加，点击「进入资源库」一键绑定分类并采集');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function runAllToday() {
  if (!collectSources.value.length) return toastError('请先添加至少一个采集源');
  runningAll.value = true;
  try {
    const res = await adminApi.runCollectAll(24);
    toastSuccess(`已为 ${res.started} 个已启用采集源启动今日增量同步！`);
    const logsRes = await adminApi.listCollectLogs();
    collectLogs.value = logsRes.items ?? [];
    syncPolling();
  } catch (err) {
    toastError(err);
  } finally {
    runningAll.value = false;
  }
}

function openEditSource(src: CollectSourceItem) {
  editingSource.value = src;
  testMsg.value = '';
  const pol = (src.sync_policy ?? {}) as Record<string, unknown>;
  const preset = resolvePreset(src.cron_expr);
  Object.assign(csEditForm, {
    id: src.id,
    name: src.name,
    api_url: src.api_url,
    protocol: src.protocol || 'maccms_json',
    rate_limit_qps: src.rate_limit_qps || 5,
    cron_preset: preset,
    cron_expr: src.cron_expr || '',
    is_enabled: src.is_enabled,
    attach_param: String(pol.attach_param ?? ''),
    data_opt: Number(pol.data_opt ?? 0),
    filter_from: String(pol.filter_from ?? ''),
    filter_year: String(pol.filter_year ?? ''),
    sync_pic_opt: String(pol.sync_pic_opt ?? 'default'),
  });
}

async function saveEditSource() {
  const cronFinal = csEditForm.cron_preset === '__custom__' ? csEditForm.cron_expr.trim() : csEditForm.cron_preset;
  try {
    await adminApi.updateCollectSource(csEditForm.id, {
      name: csEditForm.name.trim(),
      api_url: csEditForm.api_url.trim(),
      protocol: csEditForm.protocol,
      rate_limit_qps: csEditForm.rate_limit_qps,
      cron_expr: cronFinal,
      is_enabled: csEditForm.is_enabled,
      sync_policy: {
        attach_param: csEditForm.attach_param.trim(),
        data_opt: csEditForm.data_opt,
        filter_from: csEditForm.filter_from.trim(),
        filter_year: csEditForm.filter_year.trim(),
        sync_pic_opt: csEditForm.sync_pic_opt,
      },
    });
    editingSource.value = null;
    toastSuccess('采集源配置与定时计划已保存');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function removeSource(id: number) {
  if (!(await confirmAction({ title: '删除采集源', message: '确认删除该资源站采集源及其分类绑定关系？', danger: true }))) return;
  try {
    await adminApi.deleteCollectSource(id);
    toastSuccess('采集源已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function triggerCollect(srcId: number, hours: number, remoteTypeId = '') {
  try {
    await adminApi.runCollect(srcId, hours, 1, remoteTypeId);
    const label = remoteTypeId ? `指定分类 #${remoteTypeId} ` : '';
    toastSuccess(`已启动 ${label}${hours === 0 ? '全量同步' : '最近 ' + hours + ' 小时采集'}，实时进度已在下方开启追踪`);
    const logsRes = await adminApi.listCollectLogs();
    collectLogs.value = logsRes.items ?? [];
    syncPolling();
  } catch (err) {
    toastError(err);
  }
}

async function resumeCollect(src: CollectSourceItem) {
  const def = src.last_cursor || '1';
  const input = await promptInput({
    title: `断点续采 — ${src.name}`,
    message: `请输入续采起始页码（上次中断游标：第 ${def} 页）`,
    defaultValue: def,
    placeholder: '页码如 1',
    confirmText: '开始续采',
  });
  if (!input) return;
  try {
    const page = Math.max(1, Number(input) || 1);
    await adminApi.runCollect(src.id, 0, page);
    toastSuccess(`已从第 ${page} 页启动断点续采`);
    const logsRes = await adminApi.listCollectLogs();
    collectLogs.value = logsRes.items ?? [];
    syncPolling();
  } catch (err) {
    toastError(err);
  }
}

async function cancelJob(logId: number) {
  try {
    await adminApi.cancelCollect(logId);
    toastSuccess('已发送任务取消信号');
    const logsRes = await adminApi.listCollectLogs();
    collectLogs.value = logsRes.items ?? [];
  } catch (err) {
    toastError(err);
  }
}

// --- Unified MacCMS Resource Hub Drawer ---
async function openResourceHub(src: CollectSourceItem) {
  hubSource.value = src;
  remoteCats.value = [];
  browseItems.value = [];
  browseTypeId.value = '';
  browseKeyword.value = '';
  browsePage.value = 1;
  browseSelectedIds.value = [];
  bindingRemoteId.value = null;
  Object.keys(mappingSelections).forEach((k) => delete mappingSelections[k]);
  if (!browseTargetCat.value && categories.value.length) browseTargetCat.value = categories.value[0].id;

  hubLoadingCats.value = true;
  try {
    const [rem, existing] = await Promise.all([
      adminApi.fetchRemoteCategories(src.id),
      adminApi.getMappings(src.id),
    ]);
    remoteCats.value = rem.items ?? [];
    for (const m of existing.items ?? []) {
      mappingSelections[m.remote_type_id] = m.local_category_id;
    }
  } catch (err) {
    toastError(err);
  } finally {
    hubLoadingCats.value = false;
  }
  await searchBrowse();
}

async function persistMappingsSilent() {
  if (!hubSource.value) return;
  const payload: CollectMappingItem[] = remoteCats.value
    .filter((rc) => mappingSelections[rc.type_id] > 0)
    .map((rc) => ({
      remote_type_id: rc.type_id,
      remote_type_name: rc.type_name,
      local_category_id: mappingSelections[rc.type_id],
    }));
  try {
    await adminApi.saveMappings(hubSource.value.id, payload);
    toastSuccess(`分类绑定已保存（当前共绑定 ${payload.length} 个远端分类）`);
  } catch (err) {
    toastError(err);
  }
}

async function setInlineBinding(rc: RemoteCategory, localId: number) {
  mappingSelections[rc.type_id] = localId;
  bindingRemoteId.value = null;
  await persistMappingsSilent();
}

async function autoMapHub() {
  if (!hubSource.value) return;
  try {
    const res = await adminApi.autoMapSource(hubSource.value.id);
    for (const m of res.mappings ?? []) {
      mappingSelections[m.remote_type_id] = m.local_category_id;
    }
    toastSuccess(`智能匹配现有本地分类完成，已绑定 ${res.mapped_count} 个分类！`);
  } catch (err) {
    toastError(err);
  }
}

async function syncMissingCatsAndMap() {
  if (!hubSource.value) return;
  if (!(await confirmAction({
    title: '一键同步缺失分类并自动绑定',
    message: `将自动检测「${hubSource.value.name}」的远端分类，为本地尚未存在的分类自动建栏并归类到电影/电视剧/动漫/综艺大类下，同时完成全部绑定。确认执行？`,
    confirmText: '一键同步并绑定',
  }))) return;
  hubSyncingCats.value = true;
  try {
    const rep = await adminApi.syncCollectCategories(hubSource.value.id);
    await refreshAll();
    for (const m of rep.mappings ?? []) {
      mappingSelections[m.remote_type_id] = m.local_category_id;
    }
    toastSuccess(`同步完成：自动新建 ${rep.created_categories} 个本地分类，共绑定 ${rep.mapped_count} 个远端分类！`);
  } catch (err) {
    toastError(err);
  } finally {
    hubSyncingCats.value = false;
  }
}

function selectHubCategory(tid: string) {
  browseTypeId.value = tid;
  browsePage.value = 1;
  browseSelectedIds.value = [];
  if (tid && mappingSelections[tid] > 0) {
    browseTargetCat.value = mappingSelections[tid];
  }
  void searchBrowse();
}

async function searchBrowse() {
  if (!hubSource.value) return;
  hubLoadingList.value = true;
  try {
    const res = await adminApi.browseRemoteSource(
      hubSource.value.id,
      browseKeyword.value,
      browsePage.value,
      browseTypeId.value,
    );
    browseItems.value = res.items ?? [];
    browseTotalPages.value = Math.max(1, res.pagecount || 1);
    browseTotal.value = res.total || browseItems.value.length;
  } catch (err) {
    toastError(err);
  } finally {
    hubLoadingList.value = false;
  }
}

function toggleAllBrowse(e: Event) {
  const checked = (e.target as HTMLInputElement).checked;
  browseSelectedIds.value = checked ? browseItems.value.map((i) => i.vod_id) : [];
}

async function cherryPick() {
  if (!hubSource.value || !browseSelectedIds.value.length) return toastError('请勾选至少一部影片');
  try {
    const rep = await adminApi.cherryPickSource(hubSource.value.id, browseSelectedIds.value, browseTargetCat.value);
    toastSuccess(`采入完成：新增 ${rep.created} 部，更新 ${rep.updated} 部，跳过 ${rep.skipped} 部`);
    browseSelectedIds.value = [];
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function saveRules() {
  try {
    const payload: CollectRules = {
      filter_keywords: rulesForm.filter_keywords_text.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean),
      replace_rules: rulesForm.replace_rules_text.split('\n').map((s) => s.trim()).filter(Boolean),
      update_fields: [...rulesForm.update_fields],
      min_year: rulesForm.min_year,
      random_hits_min: rulesForm.random_hits_min,
      random_hits_max: rulesForm.random_hits_max,
      default_status: rulesForm.default_status,
      sync_downloads: rulesForm.sync_downloads,
      push_secret: rulesForm.push_secret.trim(),
    };
    await adminApi.saveCollectRules(payload);
    toastSuccess('全局采集过滤、广告净化与火车头推送配置已保存！');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <section>
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>资源采集中心 <span v-if="hasRunningJobs" class="tag amber" style="margin-left:6px">实时采集中</span></h1>
        <p>MacCMS 一体化资源库：一键全源采当天、可视化定时计划、内置分类绑定与实时进度追踪。</p>
      </div>
      <div class="ops">
        <button type="button" class="btn primary" :disabled="runningAll" @click="runAllToday">
          <Zap :size="14" /> {{ runningAll ? '启动中...' : '一键全源采当天' }}
        </button>
        <div class="seg-tabs" style="margin:0">
          <button type="button" class="seg-tab" :class="{ active: subTab === 'sources' }" @click="subTab = 'sources'">资源站与实时进度</button>
          <button type="button" class="seg-tab" :class="{ active: subTab === 'rules' }" @click="subTab = 'rules'">过滤净化与火车头推送</button>
        </div>
      </div>
    </div>

    <template v-if="subTab === 'sources'">
      <form class="toolbar" @submit.prevent="addCollectSource">
        <div class="toolbar-group" style="flex:1">
          <input v-model="csForm.name" placeholder="资源站名称" required style="width:175px" />
          <input v-model="csForm.api_url" placeholder="MacCMS JSON/XML 接口 URL" required style="flex:1;min-width:240px" />
          <select v-model="csForm.cron_preset" style="width:165px">
            <option v-for="p in CRON_PRESETS" :key="p.value" :value="p.value">{{ p.label }}</option>
          </select>
          <input v-if="csForm.cron_preset === '__custom__'" v-model="csForm.cron_custom" placeholder="如 0 3 * * *" style="width:120px" />
        </div>
        <div class="toolbar-group">
          <button type="button" class="btn secondary" @click="testConnectivity(csForm.api_url)">
            <Wifi :size="14" /> 测试连通性
          </button>
          <button type="submit" class="btn primary">
            <Plus :size="15" /> 新增资源站
          </button>
        </div>
      </form>

      <div v-if="testMsg && !editingSource" class="batch-bar" style="margin-bottom:14px">
        <Wifi :size="15" /> <span>{{ testMsg }}</span>
      </div>

      <div class="table-wrap" style="margin-bottom:20px">
        <table class="data-table">
          <thead>
            <tr>
              <th style="width:55px">ID</th>
              <th>资源站 / 协议</th>
              <th>接口地址</th>
              <th>定时计划与单源策略</th>
              <th style="width:390px">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="s in collectSources" :key="s.id">
              <td><code>#{{ s.id }}</code></td>
              <td>
                <strong>{{ s.name }}</strong>
                <span class="tag blue" style="margin-left:6px">{{ s.protocol === 'maccms_xml' ? 'XML' : 'JSON' }}</span>
                <span v-if="!s.is_enabled" class="tag red" style="margin-left:4px">已停用</span>
              </td>
              <td class="mono-truncate">{{ s.api_url }}</td>
              <td>
                <span class="tag" :class="s.cron_expr ? 'green' : ''">{{ cronLabel(s.cron_expr) }}</span>
                <span v-if="s.sync_policy?.data_opt" class="tag amber" style="margin-left:6px">
                  {{ Number(s.sync_policy.data_opt) === 1 ? '仅新增' : '仅更新' }}
                </span>
                <span v-if="s.sync_policy?.filter_from" class="tag" style="margin-left:4px">限:{{ s.sync_policy.filter_from }}</span>
              </td>
              <td>
                <div class="ops">
                  <button type="button" class="btn primary sm" @click="openResourceHub(s)"><FolderOpen :size="12" /> 进入资源库</button>
                  <button type="button" class="btn soft sm" @click="triggerCollect(s.id, 24)"><Play :size="12" /> 采当天</button>
                  <button type="button" class="btn secondary sm" @click="triggerCollect(s.id, 168)">采本周</button>
                  <button type="button" class="btn secondary sm" @click="triggerCollect(s.id, 0)">采全量</button>
                  <button type="button" class="btn secondary sm icon-only" title="编辑与定时设置" @click="openEditSource(s)"><Edit3 :size="12" /></button>
                  <button type="button" class="btn secondary sm icon-only" title="断点续采" @click="resumeCollect(s)"><RotateCcw :size="12" /></button>
                  <button type="button" class="btn danger sm icon-only" title="删除" @click="removeSource(s.id)"><Trash2 :size="12" /></button>
                </div>
              </td>
            </tr>
            <tr v-if="!collectSources.length"><td colspan="5" class="empty-cell">尚未添加外部 MacCMS 采集源，填写上方接口地址即可一键接入</td></tr>
          </tbody>
        </table>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title">
            采集任务实时进度与日志
            <span v-if="hasRunningJobs" class="tag amber" style="margin-left:8px">每 2 秒自动刷新进度</span>
          </h3>
          <button type="button" class="btn secondary sm" @click="refreshAll"><RefreshCw :size="12" /> 刷新</button>
        </div>
        <div style="overflow-x:auto">
          <table class="data-table">
            <thead><tr><th>任务ID</th><th>源ID / 触发</th><th>状态</th><th style="min-width:190px">实时页进度</th><th>新增 / 更新 / 跳过 / 失败</th><th>错误信息</th><th>操作</th></tr></thead>
            <tbody>
              <tr v-for="log in collectLogs" :key="log.id">
                <td><code>#{{ log.id }}</code></td>
                <td class="num">#{{ log.collect_source_id }} <small style="color:var(--text-muted)">{{ log.trigger_type }}</small></td>
                <td>
                  <span class="tag" :class="log.status === 'completed' ? 'green' : log.status === 'failed' ? 'red' : log.status === 'running' ? 'blue' : 'amber'">
                    {{ log.status === 'running' ? '采集中' : log.status === 'completed' ? '已完成' : log.status === 'cancelled' ? '已取消' : '失败' }}
                  </span>
                </td>
                <td>
                  <div class="prog-row">
                    <div class="prog-track">
                      <div
                        class="prog-fill"
                        :class="{ done: log.status === 'completed', err: log.status === 'failed' }"
                        :style="{ width: (log.status === 'completed' ? 100 : progressPct(log.current_page, log.total_pages)) + '%' }"
                      />
                    </div>
                    <span class="num" style="font-size:11.5px;min-width:68px;text-align:right">{{ log.current_page }} / {{ log.total_pages || '?' }} 页</span>
                  </div>
                </td>
                <td class="num">
                  <span style="color:var(--success)">+{{ log.created_count }}</span> /
                  <span style="color:var(--brand)">~{{ log.updated_count }}</span> /
                  <span>跳过{{ log.skipped_count }}</span> /
                  <span :style="log.failed_count ? 'color:var(--danger)' : ''">错{{ log.failed_count }}</span>
                </td>
                <td class="mono-truncate">{{ log.error_summary || '-' }}</td>
                <td>
                  <button v-if="log.status === 'running'" type="button" class="btn danger sm" @click="cancelJob(log.id)">
                    <XCircle :size="12" /> 终止
                  </button>
                </td>
              </tr>
              <tr v-if="!collectLogs.length"><td colspan="7" class="empty-cell">暂无采集任务日志</td></tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>

    <!-- SubTab 2: Global Rules & Locoy Push -->
    <div v-else class="card">
      <div class="card-header">
        <h3 class="card-title">采集过滤黑名单、广告净化、二次更新与火车头推送</h3>
        <button type="button" class="btn primary sm" @click="saveRules"><Save :size="13" /> 保存规则</button>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <label class="field">过滤词黑名单（逗号分隔，命中自动跳过）
            <input v-model="rulesForm.filter_keywords_text" placeholder="预告片, 花絮, 伦理, 抢先版" />
          </label>
          <label class="field">最低年份限制（0 为不限）
            <input v-model.number="rulesForm.min_year" type="number" min="0" />
          </label>
          <label class="field">冷启动随机点击量（最小）
            <input v-model.number="rulesForm.random_hits_min" type="number" min="0" />
          </label>
          <label class="field">冷启动随机点击量（最大）
            <input v-model.number="rulesForm.random_hits_max" type="number" min="0" />
          </label>
          <label class="field">新采集影片默认状态
            <select v-model.number="rulesForm.default_status">
              <option :value="1">直接发布上线</option>
              <option :value="0">进入草稿箱待审核</option>
            </select>
          </label>
          <label class="field">火车头 (Locoy) / Python 爬虫外部推送密钥
            <input v-model="rulesForm.push_secret" placeholder="留空禁用外部推送接口" />
          </label>
        </div>

        <label class="field" style="margin-top:14px">文本广告清洗与替换规则（每行一条：旧词=新词，留空右值即删除）
          <textarea v-model="rulesForm.replace_rules_text" rows="4" placeholder="【某资源站赌博广告】=&#10;旧译名=标准片名" />
        </label>

        <div class="form-section-title">二次采集更新字段白名单</div>
        <div class="switch-grid">
          <label class="inline-row"><input v-model="rulesForm.update_fields" type="checkbox" value="episodes" /> 剧集线路</label>
          <label class="inline-row"><input v-model="rulesForm.update_fields" type="checkbox" value="remarks" /> 集数备注</label>
          <label class="inline-row"><input v-model="rulesForm.update_fields" type="checkbox" value="downloads" /> 网盘下载</label>
          <label class="inline-row"><input v-model="rulesForm.update_fields" type="checkbox" value="poster_url" /> 覆盖海报</label>
          <label class="inline-row"><input v-model="rulesForm.update_fields" type="checkbox" value="synopsis" /> 覆盖简介</label>
          <BaseSwitch v-model="rulesForm.sync_downloads" label="自动解析网盘/磁力下载链接" />
        </div>

        <div v-if="rulesForm.push_secret" class="batch-bar" style="margin-top:16px;margin-bottom:0">
          <span>火车头推送接口：<code>POST {{ originURL }}/api/v1/public/collect/push?secret={{ rulesForm.push_secret }}</code></span>
        </div>
      </div>
    </div>

    <!-- Drawer 1: Edit CollectSource & Visual Schedule Picker -->
    <BaseDrawer
      :open="!!editingSource"
      :title="`编辑采集源 #${csEditForm.id} — ${csEditForm.name}`"
      subtitle="可视化配置定时采集周期、连通性测试与单源过滤策略"
      size="lg"
      @close="editingSource = null"
    >
      <div class="form-section-title">基础接口与定时计划</div>
      <div class="form-grid">
        <label class="field">资源站名称 <input v-model="csEditForm.name" /></label>
        <label class="field">接口协议（测试连通性自动识别）
          <select v-model="csEditForm.protocol">
            <option value="maccms_json">MacCMS JSON (推荐)</option>
            <option value="maccms_xml">MacCMS XML</option>
          </select>
        </label>
        <label class="field">限速 QPS <input v-model.number="csEditForm.rate_limit_qps" type="number" min="1" max="50" /></label>
        <label class="field">定时自动采集计划
          <select v-model="csEditForm.cron_preset">
            <option v-for="p in CRON_PRESETS" :key="p.value" :value="p.value">{{ p.label }}</option>
          </select>
        </label>
      </div>
      <label v-if="csEditForm.cron_preset === '__custom__'" class="field" style="margin-top:12px">
        自定义 5 位 Cron 表达式（分 时 日 月 周，如 <code>0 3 * * *</code> 或 <code>@every 2h</code>）
        <input v-model="csEditForm.cron_expr" placeholder="0 3 * * *" />
      </label>
      <label class="field" style="margin-top:12px">接口地址 URL
        <div class="inline-row">
          <input v-model="csEditForm.api_url" style="flex:1" />
          <button type="button" class="btn soft" @click="testConnectivity(csEditForm.api_url, csEditForm.attach_param, true)">
            <Wifi :size="14" /> 测试连通性
          </button>
        </div>
      </label>
      <div v-if="testMsg" class="batch-bar" style="margin-top:10px;margin-bottom:0">{{ testMsg }}</div>

      <div class="form-section-title">单源入库过滤策略 (SyncPolicy)</div>
      <div class="form-grid">
        <label class="field">附加请求参数 (attach_param) <input v-model="csEditForm.attach_param" placeholder="如 ct=1" /></label>
        <label class="field">数据入库模式 (data_opt)
          <select v-model.number="csEditForm.data_opt">
            <option :value="0">新增 + 更新（全量同步）</option>
            <option :value="1">仅新增（跳过已有影片）</option>
            <option :value="2">仅更新（不入新片，仅补剧集）</option>
          </select>
        </label>
        <label class="field">限定采集播放器代码 (filter_from) <input v-model="csEditForm.filter_from" placeholder="如 feifanm3u8,wolongm3u8" /></label>
        <label class="field">限定采集年份 (filter_year) <input v-model="csEditForm.filter_year" placeholder="如 2025,2026" /></label>
        <label class="field">海报本地化策略 (sync_pic_opt)
          <select v-model="csEditForm.sync_pic_opt">
            <option value="default">跟随全局配置</option>
            <option value="disable">禁用此源本地化（存外链）</option>
          </select>
        </label>
        <div style="display:flex;align-items:center;padding-top:18px">
          <BaseSwitch v-model="csEditForm.is_enabled" label="启用此采集源（含全源采集与定时任务）" />
        </div>
      </div>

      <template #footer>
        <button type="button" class="btn secondary" @click="editingSource = null">取消</button>
        <button type="button" class="btn primary" @click="saveEditSource">保存采集源配置</button>
      </template>
    </BaseDrawer>

    <!-- Drawer 2: Unified MacCMS Resource Library Hub (Categories Bind + Live Browse + Category Collect) -->
    <BaseDrawer
      :open="!!hubSource"
      :title="`资源库工作台 — ${hubSource?.name || ''}`"
      subtitle="上部点选分类即刻绑定并筛选，下部一键勾选补片或按分类批量采入（对齐苹果CMS资源库体验）"
      size="xl"
      @close="hubSource = null"
    >
      <!-- Top Section: Inline Remote Category Binding Pills -->
      <div class="hub-cats-box">
        <div class="hub-cats-head">
          <strong>远端分类绑定与筛选（{{ remoteCats.length }} 个）</strong>
          <div class="ops">
            <button type="button" class="btn secondary sm" :disabled="hubLoadingCats" @click="autoMapHub">
              <Sparkles :size="12" /> 智能匹配现有分类
            </button>
            <button type="button" class="btn primary sm" :disabled="hubSyncingCats" @click="syncMissingCatsAndMap">
              <Layers :size="12" /> {{ hubSyncingCats ? '同步中...' : '一键同步缺失分类并绑定' }}
            </button>
          </div>
        </div>

        <div v-if="hubLoadingCats" class="empty-cell" style="padding:14px">正在拉取远端分类列表...</div>
        <div v-else class="cat-pills-grid">
          <div class="cat-pill-card" :class="{ active: browseTypeId === '' }">
            <button type="button" class="cat-pill-name" @click="selectHubCategory('')">全部远端分类</button>
          </div>

          <div
            v-for="rc in remoteCats"
            :key="rc.type_id"
            class="cat-pill-card"
            :class="{ active: browseTypeId === rc.type_id, bound: mappingSelections[rc.type_id] > 0 }"
          >
            <button type="button" class="cat-pill-name" @click="selectHubCategory(rc.type_id)">
              <span>{{ rc.type_name }}</span>
            </button>
            <select
              v-if="bindingRemoteId === rc.type_id"
              :value="mappingSelections[rc.type_id] || 0"
              class="cat-bind-select"
              @change="setInlineBinding(rc, Number(($event.target as HTMLSelectElement).value))"
              @blur="bindingRemoteId = null"
            >
              <option :value="0">不绑定/跳过</option>
              <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.parent_id ? '├ ' : '' }}{{ c.name }}</option>
            </select>
            <button
              v-else
              type="button"
              class="cat-bind-badge"
              :class="{ ok: mappingSelections[rc.type_id] > 0 }"
              title="点击修改本地绑定分类"
              @click.stop="bindingRemoteId = rc.type_id"
            >
              <Check v-if="mappingSelections[rc.type_id] > 0" :size="10" />
              {{ mappingSelections[rc.type_id] > 0 ? localCatName(mappingSelections[rc.type_id]) : '点此绑定' }}
            </button>
          </div>
        </div>
      </div>

      <!-- Middle Toolbar: Search + Cherry Pick + Collect Category/Source -->
      <div class="toolbar" style="margin-top:14px">
        <div class="toolbar-group" style="flex:1">
          <input
            v-model="browseKeyword"
            placeholder="在当前资源站检索片名..."
            style="flex:1;min-width:180px"
            @keyup.enter="browsePage = 1; searchBrowse()"
          />
          <button type="button" class="btn secondary" @click="browsePage = 1; searchBrowse()"><Search :size="14" /> 检索</button>
        </div>
        <div class="toolbar-group">
          <select v-model.number="browseTargetCat" style="width:145px" title="勾选精准采入的目标分类">
            <option v-for="c in categories" :key="c.id" :value="c.id">入库：{{ c.name }}</option>
          </select>
          <button type="button" class="btn primary sm" :disabled="!browseSelectedIds.length" @click="cherryPick">
            采勾选 ({{ browseSelectedIds.length }})
          </button>
          <button
            v-if="browseTypeId"
            type="button"
            class="btn soft sm"
            @click="triggerCollect(hubSource!.id, 24, browseTypeId)"
          >
            <Play :size="12" /> 采本分类当天
          </button>
          <button type="button" class="btn secondary sm" @click="triggerCollect(hubSource!.id, 24)">
            采本源当天
          </button>
        </div>
      </div>

      <!-- Bottom Table: Remote Video List -->
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th style="width:36px"><input type="checkbox" :checked="browseItems.length > 0 && browseSelectedIds.length === browseItems.length" @change="toggleAllBrowse" /></th>
              <th style="width:76px">远端 ID</th>
              <th>影片名称</th>
              <th style="width:110px">远端分类</th>
              <th style="width:160px">年份 / 备注</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="hubLoadingList"><td colspan="5" class="empty-cell">正在从上游资源站加载影片列表...</td></tr>
            <tr v-for="it in browseItems" v-else :key="it.vod_id">
              <td><input v-model="browseSelectedIds" type="checkbox" :value="it.vod_id" /></td>
              <td><code>#{{ it.vod_id }}</code></td>
              <td><strong>{{ it.vod_name }}</strong></td>
              <td><span class="tag blue">{{ it.type_name }}</span></td>
              <td style="font-size:12px;color:var(--text-muted)">{{ it.vod_year }} · {{ it.vod_remarks }}</td>
            </tr>
            <tr v-if="!hubLoadingList && !browseItems.length"><td colspan="5" class="empty-cell">未检索到匹配的远端影片</td></tr>
          </tbody>
        </table>
        <div class="pager-bar">
          <span class="num">第 {{ browsePage }} / {{ browseTotalPages }} 页 · 远端约 {{ browseTotal }} 条</span>
          <div class="ops">
            <button type="button" class="btn secondary sm" :disabled="browsePage <= 1" @click="browsePage--; searchBrowse()">
              <ChevronLeft :size="13" /> 上一页
            </button>
            <button type="button" class="btn secondary sm" :disabled="browsePage >= browseTotalPages" @click="browsePage++; searchBrowse()">
              下一页 <ChevronRight :size="13" />
            </button>
          </div>
        </div>
      </div>
    </BaseDrawer>
  </section>
</template>

<style scoped>
.prog-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.prog-track {
  flex: 1;
  height: 7px;
  border-radius: 999px;
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
  overflow: hidden;
  min-width: 80px;
}
.prog-fill {
  height: 100%;
  border-radius: 999px;
  background: var(--brand);
  transition: width 0.35s ease;
}
.prog-fill.done { background: var(--success); }
.prog-fill.err { background: var(--danger); }

.hub-cats-box {
  padding: 12px 14px;
  border-radius: 10px;
  background: var(--bg-subtle);
  border: 1px solid var(--border-color);
}
.hub-cats-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 10px;
  flex-wrap: wrap;
  font-size: 13px;
}
.cat-pills-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  max-height: 175px;
  overflow-y: auto;
}
.cat-pill-card {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 6px 3px 10px;
  border-radius: 8px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  font-size: 12.5px;
}
.cat-pill-card.active {
  border-color: var(--brand);
  background: var(--brand-soft);
}
.cat-pill-name {
  border: none;
  background: transparent;
  color: var(--text-primary);
  font-size: 12.5px;
  font-weight: 500;
  padding: 2px 0;
  cursor: pointer;
}
.cat-bind-badge {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 2px 6px;
  border-radius: 5px;
  border: 1px dashed var(--border-strong);
  background: var(--bg-subtle);
  color: var(--text-muted);
  font-size: 11px;
  cursor: pointer;
}
.cat-bind-badge.ok {
  border-style: solid;
  border-color: rgba(16, 185, 129, 0.35);
  background: rgba(16, 185, 129, 0.12);
  color: var(--success);
  font-weight: 600;
}
.cat-bind-select {
  height: 24px;
  font-size: 11.5px;
  padding: 0 4px;
  width: 110px;
}
</style>
