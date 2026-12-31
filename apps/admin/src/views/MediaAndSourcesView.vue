<script setup lang="ts">
import { reactive, ref } from 'vue';
import {
  Activity,
  ArrowRightLeft,
  Edit3,
  GitMerge,
  HardDriveUpload,
  Plus,
  RefreshCw,
  Save,
  Sparkles,
  Trash2,
} from 'lucide-vue-next';
import { adminApi, type DuplicateGroupItem, type MediaAssetItem, type PlaySourceItem, type SmartOptimizeReport } from '../api/client';
import {
  activeTab,
  confirmAction,
  duplicateGroups,
  healthLogs,
  hotSearches,
  lastHealthReport,
  mediaAssets,
  missingSearches,
  navigate,
  playSources,
  promptInput,
  refreshAll,
  scanDuplicates,
  toastError,
  toastSuccess,
  transcodeJobs,
} from '../stores/adminStore';
import BaseDrawer from '../components/ui/BaseDrawer.vue';
import BaseSwitch from '../components/ui/BaseSwitch.vue';

// --- Play Sources + V2.0 Batch Player Maintenance + V2.1 Smart Optimizer ---
const selectedPSIds = ref<number[]>([]);
const savingSort = ref(false);
const optimizingSources = ref(false);
const autoDisableDead = ref(false);
const lastOptimizeReport = ref<SmartOptimizeReport | null>(null);
const psForm = reactive({ code: '', name: '', source_type: 'external_m3u8', primary_parser: '', fallback_parsers_text: '' });

async function runSmartOptimizeSources() {
  if (optimizingSources.value) return;
  optimizingSources.value = true;
  try {
    const rep = await adminApi.smartOptimizePlaySources({
      auto_rename: true,
      auto_probe: true,
      auto_sort: true,
      auto_disable_dead: autoDisableDead.value,
    });
    lastOptimizeReport.value = rep;
    toastSuccess(
      `智能优选完成：美化 ${rep.renamed} 条名称，修复 ${rep.type_fixed} 条类型，健康 ${rep.healthy} 条 / 偏慢 ${rep.degraded} 条 / 失效 ${rep.dead} 条`,
    );
    await refreshAll();
  } catch (err) {
    toastError(err);
  } finally {
    optimizingSources.value = false;
  }
}

function sourceHealthMeta(ps: PlaySourceItem): { label: string; cls: string; title: string } {
  const cfg = (ps.parser_config ?? {}) as Record<string, unknown>;
  const status = String(cfg.health_status ?? '');
  const ms = Number(cfg.last_latency_ms ?? 0);
  const err = String(cfg.last_error ?? '');
  const checkedAt = cfg.last_checked_at ? ` · 检测于 ${new Date(String(cfg.last_checked_at)).toLocaleString()}` : '';
  if (status === 'healthy') {
    return { label: ms > 0 ? `健康 · ${ms}ms` : '健康', cls: 'green', title: `播放流畅${checkedAt}` };
  }
  if (status === 'degraded') {
    return { label: ms > 0 ? `偏慢 · ${ms}ms` : '异常', cls: 'amber', title: `${err || '响应较慢或非标准 M3U8'}${checkedAt}` };
  }
  if (status === 'dead') {
    return { label: '失效', cls: 'red', title: `${err || '探测超时或 4xx/5xx'}${checkedAt}` };
  }
  if (status === 'empty') {
    return { label: '空线路', cls: '', title: '当前库内暂无关联剧集' };
  }
  return { label: '未测速', cls: '', title: '点击右上角“智能测速优选”检测延迟' };
}

function toggleAllPS(e: Event) {
  const checked = (e.target as HTMLInputElement).checked;
  selectedPSIds.value = checked ? playSources.value.map((p) => p.id) : [];
}

async function runBatchPS(action: string) {
  if (!selectedPSIds.value.length) return toastError('请先勾选至少一条播放线路');
  let primaryParser = '';
  if (action === 'set_parser') {
    const val = await promptInput({
      title: '批量设置解析接口前缀',
      message: `为已勾选的 ${selectedPSIds.value.length} 条线路统一设置主解析接口 URL（留空则清除）：`,
      placeholder: 'https://parse.example.com/?url=',
      confirmText: '应用解析接口',
    });
    if (val === null) return;
    primaryParser = val.trim();
  } else if (action === 'purge_episodes') {
    if (!(await confirmAction({
      title: '批量清空选中线路剧集',
      message: `将永久清空已勾选的 ${selectedPSIds.value.length} 条播放线路在全库中的所有剧集记录（保留影片本身与线路配置）。确认执行？`,
      danger: true,
      confirmText: '清空剧集',
    }))) return;
  } else if (action === 'delete') {
    if (!(await confirmAction({
      title: '批量删除播放线路',
      message: `确认删除已勾选的 ${selectedPSIds.value.length} 条播放线路及其全部关联剧集？此操作不可恢复！`,
      danger: true,
      confirmText: '彻底删除',
    }))) return;
  }
  try {
    const res = await adminApi.batchPlaySources({
      ids: selectedPSIds.value,
      action,
      primary_parser: primaryParser,
    });
    selectedPSIds.value = [];
    toastSuccess(`批量线路运维完成，共影响 ${res.affected} 条记录`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function saveAllPSSort() {
  savingSort.value = true;
  try {
    const items = playSources.value.map((p) => ({ id: p.id, sort_order: Number(p.sort_order) || 0 }));
    const res = await adminApi.savePlaySourcesSort(items);
    toastSuccess(`已保存 ${res.updated} 条播放线路排序权重`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  } finally {
    savingSort.value = false;
  }
}
const editingPS = ref<PlaySourceItem | null>(null);
const psEdit = reactive({
  id: 0,
  code: '',
  name: '',
  source_type: 'external_m3u8',
  sort_order: 0,
  is_enabled: true,
  remarks: '',
  primary_parser: '',
  fallback_parsers_text: '',
  tip: '',
  enable_ad_filter: false,
});

async function addPlaySource() {
  try {
    const fallbacks = psForm.fallback_parsers_text.split('\n').map((s) => s.trim()).filter(Boolean);
    await adminApi.createPlaySource({
      code: psForm.code,
      name: psForm.name,
      source_type: psForm.source_type,
      parser_config: {
        mode: psForm.source_type === 'parser_iframe' ? 'iframe' : 'direct_hls',
        primary_parser: psForm.primary_parser,
        fallback_parsers: fallbacks,
      },
      is_enabled: true,
    });
    psForm.code = '';
    psForm.name = '';
    psForm.primary_parser = '';
    psForm.fallback_parsers_text = '';
    toastSuccess('播放线路已新增');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

function openEditPS(ps: PlaySourceItem) {
  editingPS.value = ps;
  const cfg = (ps.parser_config ?? {}) as Record<string, unknown>;
  const fallbacks = Array.isArray(cfg.fallback_parsers) ? cfg.fallback_parsers.map((x) => String(x)).join('\n') : '';
  Object.assign(psEdit, {
    id: ps.id,
    code: ps.code,
    name: ps.name,
    source_type: ps.source_type,
    sort_order: ps.sort_order ?? 0,
    is_enabled: ps.is_enabled,
    remarks: ps.remarks ?? '',
    primary_parser: String(cfg.primary_parser ?? ''),
    fallback_parsers_text: fallbacks,
    tip: String(cfg.tip ?? ''),
    enable_ad_filter: Boolean(cfg.enable_ad_filter),
  });
}

async function saveEditPS() {
  try {
    const fallbacks = psEdit.fallback_parsers_text.split('\n').map((s) => s.trim()).filter(Boolean);
    const prevCfg = ((editingPS.value?.parser_config ?? {}) as Record<string, unknown>);
    await adminApi.updatePlaySource(psEdit.id, {
      name: psEdit.name.trim(),
      source_type: psEdit.source_type,
      sort_order: psEdit.sort_order,
      is_enabled: psEdit.is_enabled,
      remarks: psEdit.remarks.trim(),
      parser_config: {
        ...prevCfg,
        mode: psEdit.source_type === 'parser_iframe' ? 'iframe' : 'direct_hls',
        primary_parser: psEdit.primary_parser.trim(),
        fallback_parsers: fallbacks,
        tip: psEdit.tip.trim(),
        enable_ad_filter: psEdit.enable_ad_filter,
      },
    });
    editingPS.value = null;
    toastSuccess('播放线路配置已保存');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function togglePS(ps: PlaySourceItem, val: boolean) {
  try {
    await adminApi.updatePlaySource(ps.id, { ...ps, is_enabled: val });
    ps.is_enabled = val;
    toastSuccess(`线路「${ps.name}」已${val ? '启用' : '停用'}`);
  } catch (err) {
    toastError(err);
  }
}

async function removePS(id: number) {
  if (!(await confirmAction({ title: '删除播放线路', message: '确认删除该播放线路？', danger: true }))) return;
  try {
    await adminApi.deletePlaySource(id);
    toastSuccess('播放线路已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Media Upload & Transcode ---
const uploadOpts = reactive({
  preset: 'auto_remux',
  encrypt_hls: true,
  generate_sprite: true,
  delete_source_after_transcode: false,
});
const uploadProgress = ref(0);
const uploadStage = ref('');

async function sha256File(file: File): Promise<string> {
  const buf = await file.arrayBuffer();
  const digest = await crypto.subtle.digest('SHA-256', buf);
  return Array.from(new Uint8Array(digest)).map((b) => b.toString(16).padStart(2, '0')).join('');
}

async function handleVideoUpload(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  try {
    uploadStage.value = '正在计算浏览器端 SHA-256 秒传指纹...';
    uploadProgress.value = 5;
    const fileHash = await sha256File(file);
    const init = await adminApi.initUpload({
      title: file.name.replace(/\.[^.]+$/, ''),
      filename: file.name,
      file_hash: fileHash,
      file_size: file.size,
      ...uploadOpts,
    });
    if (init.instant) {
      uploadProgress.value = 100;
      uploadStage.value = '';
      toastSuccess(`命中 SHA-256 秒传！已复用自有媒资 #${init.asset.id}`);
      await refreshAll();
      return;
    }
    if (init.mode === 's3_direct' && init.upload_url && init.upload_id) {
      uploadStage.value = '正在预签名直传 S3 / Cloudflare R2...';
      const putRes = await fetch(init.upload_url, { method: 'PUT', body: file });
      if (!putRes.ok) throw new Error(`S3 直传失败 (${putRes.status})`);
      uploadProgress.value = 90;
      await adminApi.completeUpload(init.upload_id, 1);
    } else if (init.upload_id) {
      const chunkSize = init.chunk_size || 5 * 1024 * 1024;
      const totalChunks = Math.max(1, Math.ceil(file.size / chunkSize));
      for (let i = 0; i < totalChunks; i++) {
        uploadStage.value = `正在分片上传 (${i + 1}/${totalChunks})...`;
        const slice = file.slice(i * chunkSize, Math.min(file.size, (i + 1) * chunkSize));
        await adminApi.uploadChunk(init.upload_id, i, slice);
        uploadProgress.value = Math.round(((i + 1) / totalChunks) * 90);
      }
      uploadStage.value = '合并分片并提交 FFmpeg 转码队列...';
      await adminApi.completeUpload(init.upload_id, totalChunks);
    }
    uploadProgress.value = 100;
    uploadStage.value = '';
    toastSuccess('上传完成！FFmpeg Worker 已开始切片加密');
    await refreshAll();
  } catch (err) {
    uploadStage.value = '';
    uploadProgress.value = 0;
    toastError(err);
  }
}

async function retranscode(a: MediaAssetItem) {
  try {
    await adminApi.retranscodeAsset(a.id, uploadOpts.preset, uploadOpts.encrypt_hls, uploadOpts.generate_sprite);
    toastSuccess(`媒资 #${a.id} 已重新加入转码队列`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function deleteAsset(id: number) {
  if (!(await confirmAction({ title: '删除自有媒资', message: '确认永久删除该自有媒资及其 HLS 切片文件？', danger: true }))) return;
  try {
    await adminApi.deleteMediaAsset(id);
    toastSuccess('媒资已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

function assetStatusLabel(code: number): string {
  return ['上传中', '排队中', '转码中', '就绪可播', '失败'][code] || '未知';
}

// --- Duplicates ---
async function mergeDup(grp: DuplicateGroupItem, keepId: number) {
  const dropIds = grp.items.filter((i) => i.id !== keepId).map((i) => i.id);
  if (!dropIds.length) return;
  try {
    const rep = await adminApi.mergeDuplicateVideos(keepId, dropIds);
    toastSuccess(`已无损合并 ${rep.merged_videos} 部重名片，迁移 ${rep.moved_episodes} 条剧集至 #${rep.keep_id}`);
    await scanDuplicates();
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Health Probe ---
async function runProbe() {
  try {
    lastHealthReport.value = await adminApi.runHealthProbe(40);
    toastSuccess(`死链巡检完成：检测 ${lastHealthReport.value.checked_total} 条，存活 ${lastHealthReport.value.alive_total}，失效 ${lastHealthReport.value.dead_total}`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <!-- 1. Play Sources + V2.0 Batch Player Maintenance + V2.1 Smart Optimizer -->
  <section v-if="activeTab === 'sources'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>播放线路与智能优选</h1>
        <p>一键美化原始采集代号、并发实测延迟并置顶最快 HLS 线路，同时支持批量解析维护与去广告。</p>
      </div>
      <div class="ops">
        <BaseSwitch v-model="autoDisableDead" size="sm" label="自动停用失效线路" />
        <button type="button" class="btn primary" :disabled="optimizingSources" @click="runSmartOptimizeSources">
          <Sparkles :size="14" /> {{ optimizingSources ? '测速优选中...' : '智能测速优选与美化线路名' }}
        </button>
        <button type="button" class="btn secondary" @click="navigate('seo_ops')">
          <ArrowRightLeft :size="14" /> 批量替换域名
        </button>
        <button type="button" class="btn secondary" :disabled="savingSort" @click="saveAllPSSort">
          <Save :size="14" /> {{ savingSort ? '保存中...' : '保存排序' }}
        </button>
      </div>
    </div>

    <div v-if="lastOptimizeReport" class="batch-bar" style="justify-content:space-between">
      <span>
        <strong>本次智能优选报告：</strong>
        共检测 <span class="num">{{ lastOptimizeReport.total }}</span> 条线路 ·
        美化命名 <strong class="num">{{ lastOptimizeReport.renamed }}</strong> 条 ·
        修复类型 <strong class="num">{{ lastOptimizeReport.type_fixed }}</strong> 条 ·
        健康 <span class="tag green num">{{ lastOptimizeReport.healthy }}</span> ·
        偏慢 <span class="tag amber num">{{ lastOptimizeReport.degraded }}</span> ·
        失效 <span class="tag red num">{{ lastOptimizeReport.dead }}</span>
      </span>
      <button type="button" class="btn text sm" @click="lastOptimizeReport = null">关闭</button>
    </div>

    <form class="toolbar" @submit.prevent="addPlaySource">
      <div class="toolbar-group" style="flex:1">
        <input v-model="psForm.code" placeholder="线路标识（如 ffm3u8）" required style="width:155px" />
        <input v-model="psForm.name" placeholder="展示名称（如 非凡极速）" required style="width:170px" />
        <select v-model="psForm.source_type" style="width:225px">
          <option value="external_m3u8">external_m3u8 (直链 M3U8/MP4)</option>
          <option value="parser_iframe">parser_iframe (网页分享页/外部解析)</option>
          <option value="hosted_hls">hosted_hls (自有切片托管)</option>
        </select>
        <input v-model="psForm.primary_parser" placeholder="主解析前缀 URL（可选）" style="flex:1;min-width:180px" />
      </div>
      <button type="submit" class="btn primary"><Plus :size="15" /> 添加线路</button>
    </form>

    <div v-if="selectedPSIds.length" class="batch-bar">
      <strong>已勾选 {{ selectedPSIds.length }} 条线路：</strong>
      <button type="button" class="btn secondary sm" @click="runBatchPS('enable')">批量启用</button>
      <button type="button" class="btn secondary sm" @click="runBatchPS('disable')">批量停用</button>
      <button type="button" class="btn soft sm" @click="runBatchPS('set_parser')">批量设置解析接口</button>
      <button type="button" class="btn danger sm" @click="runBatchPS('purge_episodes')">清空选中线路全部剧集</button>
      <button type="button" class="btn danger sm" @click="runBatchPS('delete')">批量删除线路</button>
    </div>

    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th style="width:36px"><input type="checkbox" :checked="playSources.length > 0 && selectedPSIds.length === playSources.length" @change="toggleAllPS" /></th>
            <th>ID</th>
            <th>Code</th>
            <th>线路名称</th>
            <th>类型</th>
            <th>健康与延迟</th>
            <th style="width:92px">排序（可改）</th>
            <th>启用</th>
            <th>去广告 / 解析 / 提示横幅</th>
            <th style="width:140px">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="ps in playSources" :key="ps.id">
            <td><input v-model="selectedPSIds" type="checkbox" :value="ps.id" /></td>
            <td><code>#{{ ps.id }}</code></td>
            <td><code>{{ ps.code }}</code></td>
            <td>
              <strong>{{ ps.name }}</strong>
              <small v-if="ps.parser_config?.episode_count" style="display:block;font-size:11px;color:var(--text-muted)">
                {{ Number(ps.parser_config.episode_count).toLocaleString() }} 条剧集
              </small>
            </td>
            <td><span class="tag blue">{{ ps.source_type }}</span></td>
            <td>
              <span class="tag num" :class="sourceHealthMeta(ps).cls" :title="sourceHealthMeta(ps).title">
                {{ sourceHealthMeta(ps).label }}
              </span>
            </td>
            <td><input v-model.number="ps.sort_order" type="number" class="cell-input num" style="width:70px" /></td>
            <td><BaseSwitch :model-value="ps.is_enabled" size="sm" @update:model-value="(val) => togglePS(ps, val)" /></td>
            <td class="mono-truncate">
              <span v-if="ps.parser_config?.enable_ad_filter" class="tag green" style="margin-right:6px">去广告</span>
              {{ ps.parser_config?.tip || ps.parser_config?.primary_parser || '-' }}
            </td>
            <td>
              <div class="ops">
                <button type="button" class="btn soft sm" @click="openEditPS(ps)"><Edit3 :size="12" /> 编辑</button>
                <button type="button" class="btn danger sm icon-only" @click="removePS(ps.id)"><Trash2 :size="12" /></button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <BaseDrawer
      :open="!!editingPS"
      :title="`编辑播放线路 — ${psEdit.code} (#${psEdit.id})`"
      subtitle="配置解析接口、播放页温馨提示横幅与单线路 M3U8 代理去插播广告"
      size="md"
      @close="editingPS = null"
    >
      <div class="form-grid">
        <label class="field">展示名称 <input v-model="psEdit.name" /></label>
        <label class="field">线路类型
          <select v-model="psEdit.source_type">
            <option value="external_m3u8">external_m3u8 (直链 M3U8/MP4，非直链自动回退内嵌)</option>
            <option value="parser_iframe">parser_iframe (网页分享页 / 外部解析 iframe)</option>
            <option value="hosted_hls">hosted_hls (自有切片托管)</option>
          </select>
        </label>
        <label class="field">排序权重 <input v-model.number="psEdit.sort_order" type="number" /></label>
        <label class="field">备注 <input v-model="psEdit.remarks" /></label>
      </div>
      <label class="field" style="margin-top:12px">播放页温馨提示横幅 (tip)
        <input v-model="psEdit.tip" placeholder="如：无需插件极速播放，如遇卡顿请切换线路" />
      </label>
      <label class="field" style="margin-top:12px">主解析接口前缀 URL（填写后自动按解析 / iframe 模式播放）
        <input v-model="psEdit.primary_parser" placeholder="https://parse.example.com/?url=" />
      </label>
      <label class="field" style="margin-top:12px">备用解析接口列表（每行一条）
        <textarea v-model="psEdit.fallback_parsers_text" rows="3" />
      </label>
      <div class="switch-grid" style="margin-top:16px">
        <BaseSwitch v-model="psEdit.is_enabled" label="启用此播放线路" />
        <BaseSwitch v-model="psEdit.enable_ad_filter" label="启用 M3U8 代理智能去插播广告" />
      </div>
      <template #footer>
        <button type="button" class="btn secondary" @click="editingPS = null">取消</button>
        <button type="button" class="btn primary" @click="saveEditPS">保存播放线路配置</button>
      </template>
    </BaseDrawer>
  </section>

  <!-- 2. Self-Hosted Media Upload & FFmpeg Transcode -->
  <section v-else-if="activeTab === 'media'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>自有片源直传与 FFmpeg 加密切片</h1>
        <p>浏览器端 SHA-256 秒传、5MB 分片断点上传、S3/R2 预签名直传与 HLS AES-128 加密。</p>
      </div>
    </div>

    <div class="card" style="margin-bottom:18px">
      <div class="card-header"><h3 class="card-title"><HardDriveUpload :size="16" /> 上传视频原片</h3></div>
      <div class="card-body">
        <div class="form-grid" style="margin-bottom:14px">
          <label class="field">转码预设
            <select v-model="uploadOpts.preset">
              <option value="auto_remux">auto_remux（H.264/AAC 免重编码极速秒切）</option>
              <option value="abr_multi">abr_multi（多清晰度自适应 ABR：1080p+720p+480p）</option>
              <option value="abr_1080p">abr_1080p（1080P 单档转码切片）</option>
              <option value="abr_720p">abr_720p（720P 省流转码切片）</option>
            </select>
          </label>
          <label class="field">选择视频文件 (.mp4 / .mkv / .mov)
            <input type="file" accept="video/*" @change="handleVideoUpload" />
          </label>
        </div>
        <div class="switch-grid">
          <BaseSwitch v-model="uploadOpts.encrypt_hls" label="HLS AES-128 动态加密防盗链" />
          <BaseSwitch v-model="uploadOpts.generate_sprite" label="生成进度条雪碧图 (Sprite VTT)" />
          <BaseSwitch v-model="uploadOpts.delete_source_after_transcode" label="转码完成后删除原片省空间" />
        </div>
        <div v-if="uploadStage" class="batch-bar" style="margin-top:14px;margin-bottom:0">
          <strong>{{ uploadStage }}</strong> <span class="num">({{ uploadProgress }}%)</span>
        </div>
      </div>
    </div>

    <div class="table-wrap" style="margin-bottom:18px">
      <table class="data-table">
        <thead><tr><th>ID</th><th>媒资名称 / SHA-256</th><th>分辨率 / 编码</th><th>时长</th><th>特性</th><th>状态</th><th style="width:155px">操作</th></tr></thead>
        <tbody>
          <tr v-for="a in mediaAssets" :key="a.id">
            <td><code>#{{ a.id }}</code></td>
            <td><strong>{{ a.title }}</strong><div class="mono-truncate">{{ a.file_hash.slice(0, 16) }}...</div></td>
            <td class="num">{{ a.width }}×{{ a.height }} · {{ a.video_codec || '-' }}/{{ a.audio_codec || '-' }}</td>
            <td class="num">{{ a.duration_sec }}s</td>
            <td>
              <span v-if="a.hls_key_id" class="tag green" style="margin-right:4px">AES-128</span>
              <span v-if="a.sprite_vtt_key" class="tag purple">VTT</span>
            </td>
            <td><span class="tag" :class="a.transcode_status === 3 ? 'green' : a.transcode_status === 4 ? 'red' : 'amber'">{{ assetStatusLabel(a.transcode_status) }}</span></td>
            <td>
              <div class="ops">
                <button type="button" class="btn secondary sm" @click="retranscode(a)"><RefreshCw :size="12" /> 重切</button>
                <button type="button" class="btn danger sm icon-only" @click="deleteAsset(a.id)"><Trash2 :size="12" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!mediaAssets.length"><td colspan="7" class="empty-cell">暂无自有上传媒资</td></tr>
        </tbody>
      </table>
    </div>

    <div class="card">
      <div class="card-header"><h3 class="card-title">FFmpeg 实时转码队列 (SSE 推送)</h3></div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>任务ID</th><th>媒资ID</th><th>预设</th><th>AES-128</th><th>进度与状态</th><th>错误信息</th></tr></thead>
          <tbody>
            <tr v-for="j in transcodeJobs" :key="j.id">
              <td><code>#{{ j.id }}</code></td>
              <td><code>#{{ j.asset_id }}</code></td>
              <td><code>{{ j.preset }}</code></td>
              <td>{{ j.encrypt_hls ? '是' : '否' }}</td>
              <td><span class="tag" :class="j.status === 'completed' ? 'green' : j.status === 'failed' ? 'red' : 'amber'">{{ j.status }} ({{ j.progress_pct }}%)</span></td>
              <td class="mono-truncate">{{ j.error_message || '-' }}</td>
            </tr>
            <tr v-if="!transcodeJobs.length"><td colspan="6" class="empty-cell">暂无转码记录</td></tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>

  <!-- 3. Duplicate Video Merger -->
  <section v-else-if="activeTab === 'duplicates'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>重名视频排查与一键无损合并</h1>
        <p>按归一化片名指纹扫描库内重名影片，保留主影片并自动汇聚其余重复记录的全部线路与热度。</p>
      </div>
      <button type="button" class="btn primary" @click="scanDuplicates"><GitMerge :size="15" /> 重新扫描片库</button>
    </div>

    <div v-for="grp in duplicateGroups" :key="grp.normalized_title" class="card" style="margin-bottom:14px">
      <div class="card-header">
        <h3 class="card-title">重名指纹：<code>{{ grp.normalized_title }}</code> <span class="tag amber">{{ grp.count }} 条重复</span></h3>
      </div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>ID</th><th>标题</th><th>年份 / 备注</th><th>剧集数</th><th>总热度</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="item in grp.items" :key="item.id">
              <td><code>#{{ item.id }}</code></td>
              <td><strong>{{ item.title }}</strong></td>
              <td>{{ item.release_year }} · {{ item.remarks }}</td>
              <td class="num">{{ item.episode_count }} 集</td>
              <td class="num">{{ item.hits_total }}</td>
              <td><button type="button" class="btn soft sm" @click="mergeDup(grp, item.id)">保留此条并无损合并其余线路</button></td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <div v-if="!duplicateGroups.length" class="card"><div class="card-body empty-cell">片库干净整洁，当前未发现重名重复影片。</div></div>
  </section>

  <!-- 4. Dead-Link Health Probe & Search Insights -->
  <section v-else-if="activeTab === 'insights'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>片源死链并发巡检与热搜缺片洞察</h1>
        <p>8 协程 SSRF 安全探活检测外链 M3U8 可用性，结合热搜与 0 结果搜索精准指导补片。</p>
      </div>
      <button type="button" class="btn primary" @click="runProbe"><Activity :size="15" /> 立即并发巡检外链</button>
    </div>

    <div v-if="lastHealthReport" class="kpi-grid">
      <div class="kpi-card"><div><div class="kpi-label">本次检测条数</div><div class="kpi-value">{{ lastHealthReport.checked_total }}</div></div></div>
      <div class="kpi-card"><div><div class="kpi-label">存活可用</div><div class="kpi-value" style="color:var(--success)">{{ lastHealthReport.alive_total }}</div></div></div>
      <div class="kpi-card"><div><div class="kpi-label">失效死链</div><div class="kpi-value" style="color:var(--danger)">{{ lastHealthReport.dead_total }}</div></div></div>
    </div>

    <div class="form-grid" style="margin-bottom:18px">
      <div class="card">
        <div class="card-header"><h3 class="card-title">全站热搜榜</h3></div>
        <table class="data-table">
          <thead><tr><th>关键词</th><th>搜索次数</th><th>命中数</th></tr></thead>
          <tbody>
            <tr v-for="s in hotSearches" :key="s.id"><td><strong>{{ s.keyword }}</strong></td><td class="num">{{ s.hit_count }}</td><td class="num">{{ s.last_results }}</td></tr>
            <tr v-if="!hotSearches.length"><td colspan="3" class="empty-cell">暂无搜索统计</td></tr>
          </tbody>
        </table>
      </div>
      <div class="card">
        <div class="card-header"><h3 class="card-title">缺片告警榜（0 结果搜索）</h3></div>
        <table class="data-table">
          <thead><tr><th>用户急需片名</th><th>次数</th><th>最近搜索</th></tr></thead>
          <tbody>
            <tr v-for="m in missingSearches" :key="m.id"><td style="color:var(--warning)"><strong>{{ m.keyword }}</strong></td><td class="num">{{ m.hit_count }}</td><td>{{ new Date(m.last_searched_at).toLocaleString() }}</td></tr>
            <tr v-if="!missingSearches.length"><td colspan="3" class="empty-cell">当前无 0 结果缺片记录</td></tr>
          </tbody>
        </table>
      </div>
    </div>

    <div class="card">
      <div class="card-header"><h3 class="card-title">最近片源探活记录</h3></div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>剧集ID</th><th>线路</th><th>状态</th><th>HTTP / 耗时</th><th>播放地址</th><th>错误信息</th></tr></thead>
          <tbody>
            <tr v-for="h in healthLogs" :key="h.id">
              <td><code>#{{ h.episode_id }}</code></td>
              <td><code>{{ h.source_code }}</code></td>
              <td><span class="tag" :class="h.is_alive ? 'green' : 'red'">{{ h.is_alive ? '存活' : '失效' }}</span></td>
              <td class="num">{{ h.http_status }} · {{ h.latency_ms }}ms</td>
              <td class="mono-truncate">{{ h.play_url }}</td>
              <td class="mono-truncate">{{ h.error_msg || '-' }}</td>
            </tr>
            <tr v-if="!healthLogs.length"><td colspan="6" class="empty-cell">点击右上角按钮执行首次死链巡检</td></tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>
