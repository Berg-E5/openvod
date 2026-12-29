<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import {
  Edit3,
  Link2,
  Play,
  Plus,
  RotateCcw,
  Save,
  Search,
  Sparkles,
  Trash2,
  Wifi,
  XCircle,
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

const subTab = ref<'sources' | 'rules'>('sources');
const csForm = reactive({ name: '', api_url: '', rate_limit_qps: 5, cron_expr: '@hourly' });
const testMsg = ref('');

// Edit CollectSource Drawer
const editingSource = ref<CollectSourceItem | null>(null);
const csEditForm = reactive({
  id: 0,
  name: '',
  api_url: '',
  protocol: 'maccms_json',
  rate_limit_qps: 5,
  cron_expr: '@hourly',
  is_enabled: true,
  attach_param: '',
  data_opt: 0,
  filter_from: '',
  filter_year: '',
  sync_pic_opt: 'default',
});

// Mapping Drawer
const mappingSource = ref<CollectSourceItem | null>(null);
const remoteCats = ref<RemoteCategory[]>([]);
const mappingSelections = reactive<Record<string, number>>({});

// Cherry-Pick Browser Drawer
const browseSource = ref<CollectSourceItem | null>(null);
const browseKeyword = ref('');
const browsePage = ref(1);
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
  try {
    await adminApi.createCollectSource({ ...csForm, protocol: 'maccms_json', is_enabled: true });
    csForm.name = '';
    csForm.api_url = '';
    toastSuccess('MacCMS 采集源已添加');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

function openEditSource(src: CollectSourceItem) {
  editingSource.value = src;
  testMsg.value = '';
  const pol = (src.sync_policy ?? {}) as Record<string, unknown>;
  Object.assign(csEditForm, {
    id: src.id,
    name: src.name,
    api_url: src.api_url,
    protocol: src.protocol || 'maccms_json',
    rate_limit_qps: src.rate_limit_qps || 5,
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
  try {
    await adminApi.updateCollectSource(csEditForm.id, {
      name: csEditForm.name.trim(),
      api_url: csEditForm.api_url.trim(),
      protocol: csEditForm.protocol,
      rate_limit_qps: csEditForm.rate_limit_qps,
      cron_expr: csEditForm.cron_expr.trim(),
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
    toastSuccess('采集源配置与独立入库策略已保存');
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

async function triggerCollect(srcId: number, hours: number) {
  try {
    await adminApi.runCollect(srcId, hours);
    toastSuccess(`已启动异步采集（${hours === 0 ? '全量同步' : '最近 ' + hours + ' 小时'}）`);
    await refreshAll();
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
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function cancelJob(logId: number) {
  try {
    await adminApi.cancelCollect(logId);
    toastSuccess('已发送任务取消信号');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function openMapping(src: CollectSourceItem) {
  mappingSource.value = src;
  remoteCats.value = [];
  Object.keys(mappingSelections).forEach((k) => delete mappingSelections[k]);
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
  }
}

async function autoMap() {
  if (!mappingSource.value) return;
  try {
    const res = await adminApi.autoMapSource(mappingSource.value.id);
    for (const m of res.mappings ?? []) {
      mappingSelections[m.remote_type_id] = m.local_category_id;
    }
    toastSuccess(`智能一键匹配并保存了 ${res.mapped_count} 条分类绑定规则！`);
  } catch (err) {
    toastError(err);
  }
}

async function saveMappings() {
  if (!mappingSource.value) return;
  const payload: CollectMappingItem[] = remoteCats.value
    .filter((rc) => mappingSelections[rc.type_id] > 0)
    .map((rc) => ({
      remote_type_id: rc.type_id,
      remote_type_name: rc.type_name,
      local_category_id: mappingSelections[rc.type_id],
    }));
  try {
    await adminApi.saveMappings(mappingSource.value.id, payload);
    toastSuccess(`已保存 ${payload.length} 条远端分类映射`);
    mappingSource.value = null;
  } catch (err) {
    toastError(err);
  }
}

async function openBrowse(src: CollectSourceItem) {
  browseSource.value = src;
  browseKeyword.value = '';
  browsePage.value = 1;
  browseSelectedIds.value = [];
  if (!browseTargetCat.value && categories.value.length) browseTargetCat.value = categories.value[0].id;
  await searchBrowse();
}

async function searchBrowse() {
  if (!browseSource.value) return;
  try {
    const res = await adminApi.browseRemoteSource(browseSource.value.id, browseKeyword.value, browsePage.value);
    browseItems.value = res.items ?? [];
  } catch (err) {
    toastError(err);
  }
}

async function cherryPick() {
  if (!browseSource.value || !browseSelectedIds.value.length) return toastError('请勾选至少一部影片');
  try {
    const rep = await adminApi.cherryPickSource(browseSource.value.id, browseSelectedIds.value, browseTargetCat.value);
    toastSuccess(`精准补片完成：新增 ${rep.created} 部，更新 ${rep.updated} 部，跳过 ${rep.skipped} 部`);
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
        <h1>MacCMS 智能采集与精准补片</h1>
        <p>支持 JSON/XML 自动协议识别、单源过滤入库策略、实时浏览精准补片与火车头推送。</p>
      </div>
      <div class="seg-tabs" style="margin:0">
        <button type="button" class="seg-tab" :class="{ active: subTab === 'sources' }" @click="subTab = 'sources'">采集源与任务日志</button>
        <button type="button" class="seg-tab" :class="{ active: subTab === 'rules' }" @click="subTab = 'rules'">过滤净化与火车头推送</button>
      </div>
    </div>

    <template v-if="subTab === 'sources'">
      <form class="toolbar" @submit.prevent="addCollectSource">
        <div class="toolbar-group" style="flex:1">
          <input v-model="csForm.name" placeholder="资源站名称" required style="width:170px" />
          <input v-model="csForm.api_url" placeholder="MacCMS JSON/XML 接口 URL" required style="flex:1;min-width:260px" />
          <input v-model="csForm.cron_expr" placeholder="定时如 0 3 * * * 或 @hourly" style="width:170px" />
        </div>
        <div class="toolbar-group">
          <button type="button" class="btn secondary" @click="testConnectivity(csForm.api_url)">
            <Wifi :size="14" /> 测试连通性
          </button>
          <button type="submit" class="btn primary">
            <Plus :size="15" /> 新增采集源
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
              <th>定时与单源策略</th>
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
                <code>{{ s.cron_expr || '手动' }}</code>
                <span v-if="s.sync_policy?.data_opt" class="tag amber" style="margin-left:6px">
                  {{ Number(s.sync_policy.data_opt) === 1 ? '仅新增' : '仅更新' }}
                </span>
                <span v-if="s.sync_policy?.filter_from" class="tag" style="margin-left:4px">限:{{ s.sync_policy.filter_from }}</span>
              </td>
              <td>
                <div class="ops">
                  <button type="button" class="btn soft sm" @click="openBrowse(s)"><Search :size="12" /> 补片</button>
                  <button type="button" class="btn secondary sm" @click="openEditSource(s)"><Edit3 :size="12" /> 编辑</button>
                  <button type="button" class="btn secondary sm" @click="openMapping(s)"><Link2 :size="12" /> 绑定</button>
                  <button type="button" class="btn secondary sm" @click="triggerCollect(s.id, 24)"><Play :size="12" /> 今日</button>
                  <button type="button" class="btn secondary sm" @click="triggerCollect(s.id, 0)">全量</button>
                  <button type="button" class="btn secondary sm icon-only" title="断点续采" @click="resumeCollect(s)"><RotateCcw :size="12" /></button>
                  <button type="button" class="btn danger sm icon-only" title="删除" @click="removeSource(s.id)"><Trash2 :size="12" /></button>
                </div>
              </td>
            </tr>
            <tr v-if="!collectSources.length"><td colspan="5" class="empty-cell">尚未添加外部 MacCMS 采集源</td></tr>
          </tbody>
        </table>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title">最近采集任务执行日志</h3>
        </div>
        <div style="overflow-x:auto">
          <table class="data-table">
            <thead><tr><th>任务ID</th><th>源ID</th><th>状态</th><th>页进度</th><th>新增 / 更新 / 跳过 / 失败</th><th>错误信息</th><th>操作</th></tr></thead>
            <tbody>
              <tr v-for="log in collectLogs" :key="log.id">
                <td><code>#{{ log.id }}</code></td>
                <td class="num">{{ log.collect_source_id }}</td>
                <td><span class="tag" :class="log.status === 'completed' ? 'green' : log.status === 'failed' ? 'red' : 'amber'">{{ log.status }}</span></td>
                <td class="num">{{ log.current_page }} / {{ log.total_pages }}</td>
                <td class="num">+{{ log.created_count }} / ~{{ log.updated_count }} / ⏭{{ log.skipped_count }} / ✕{{ log.failed_count }}</td>
                <td class="mono-truncate">{{ log.error_summary || '-' }}</td>
                <td>
                  <button v-if="log.status === 'running'" type="button" class="btn danger sm" @click="cancelJob(log.id)">
                    <XCircle :size="12" /> 取消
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

    <!-- Drawer 1: Edit CollectSource & SyncPolicy -->
    <BaseDrawer
      :open="!!editingSource"
      :title="`编辑采集源 #${csEditForm.id} — ${csEditForm.name}`"
      subtitle="实时测试接口连通性自动识别协议，并配置单源入库过滤策略"
      size="lg"
      @close="editingSource = null"
    >
      <div class="form-section-title">基础接口配置</div>
      <div class="form-grid">
        <label class="field">资源站名称 <input v-model="csEditForm.name" /></label>
        <label class="field">接口协议（测试连通性自动识别）
          <select v-model="csEditForm.protocol">
            <option value="maccms_json">MacCMS JSON (推荐)</option>
            <option value="maccms_xml">MacCMS XML</option>
          </select>
        </label>
        <label class="field">限速 QPS <input v-model.number="csEditForm.rate_limit_qps" type="number" min="1" max="50" /></label>
        <label class="field">定时 Cron 表达式（支持标准 5 位 Cron） <input v-model="csEditForm.cron_expr" placeholder="0 3 * * * / */30 * * * * / @hourly" /></label>
      </div>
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
          <BaseSwitch v-model="csEditForm.is_enabled" label="启用此采集源定时任务" />
        </div>
      </div>

      <template #footer>
        <button type="button" class="btn secondary" @click="editingSource = null">取消</button>
        <button type="button" class="btn primary" @click="saveEditSource">保存采集源配置</button>
      </template>
    </BaseDrawer>

    <!-- Drawer 2: Remote Category Mapping -->
    <BaseDrawer
      :open="!!mappingSource"
      :title="`绑定远端分类 — ${mappingSource?.name || ''}`"
      subtitle="将上游资源站分类映射至本地分类，支持一键智能识别并跳过垃圾分类"
      size="md"
      @close="mappingSource = null"
    >
      <div style="margin-bottom:14px;display:flex;justify-content:flex-end">
        <button type="button" class="btn soft sm" @click="autoMap"><Sparkles :size="13" /> 智能一键匹配分类</button>
      </div>
      <div class="map-list">
        <div v-for="rc in remoteCats" :key="rc.type_id" class="map-row">
          <span style="min-width:155px"><code>#{{ rc.type_id }}</code> <strong>{{ rc.type_name }}</strong></span>
          <select v-model.number="mappingSelections[rc.type_id]" style="flex:1">
            <option :value="0">-- 跳过不采集 --</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">本地：{{ c.parent_id ? '├ ' : '' }}{{ c.name }}</option>
          </select>
        </div>
        <div v-if="!remoteCats.length" class="empty-cell">正在拉取远端分类或上游未返回分类列表...</div>
      </div>
      <template #footer>
        <button type="button" class="btn secondary" @click="mappingSource = null">取消</button>
        <button type="button" class="btn primary" @click="saveMappings">保存映射规则</button>
      </template>
    </BaseDrawer>

    <!-- Drawer 3: Live Resource Station Cherry-Pick Browser -->
    <BaseDrawer
      :open="!!browseSource"
      :title="`实时预览与精准补片 — ${browseSource?.name || ''}`"
      subtitle="直接检索上游资源站，勾选单部影片秒级补录到本地指定分类"
      size="lg"
      @close="browseSource = null"
    >
      <div class="toolbar">
        <div class="toolbar-group" style="flex:1">
          <input v-model="browseKeyword" placeholder="输入片名检索资源站..." style="flex:1" @keyup.enter="browsePage = 1; searchBrowse()" />
          <button type="button" class="btn secondary" @click="browsePage = 1; searchBrowse()"><Search :size="14" /> 检索</button>
        </div>
        <div class="toolbar-group">
          <select v-model.number="browseTargetCat" style="width:150px">
            <option v-for="c in categories" :key="c.id" :value="c.id">入库至：{{ c.name }}</option>
          </select>
          <button type="button" class="btn primary" :disabled="!browseSelectedIds.length" @click="cherryPick">
            精准采入 ({{ browseSelectedIds.length }})
          </button>
        </div>
      </div>
      <div class="map-list">
        <label v-for="it in browseItems" :key="it.vod_id" class="map-row" style="cursor:pointer">
          <input v-model="browseSelectedIds" type="checkbox" :value="it.vod_id" />
          <code>#{{ it.vod_id }}</code>
          <strong style="flex:1">{{ it.vod_name }}</strong>
          <span class="tag blue">{{ it.type_name }}</span>
          <span style="font-size:12px;color:var(--text-muted)">{{ it.vod_year }} · {{ it.vod_remarks }}</span>
        </label>
        <div v-if="!browseItems.length" class="empty-cell">输入关键词检索资源站影片</div>
      </div>
    </BaseDrawer>
  </section>
</template>

<style scoped>
.map-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.map-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 12px;
  border-radius: 8px;
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
  font-size: 13px;
}
</style>
