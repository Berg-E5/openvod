<script setup lang="ts">
import { reactive, ref } from 'vue';
import {
  ArrowDownUp,
  ChevronLeft,
  ChevronRight,
  Download,
  Edit3,
  Film,
  Filter,
  ImagePlus,
  Layers,
  ListOrdered,
  Plus,
  RotateCcw,
  Scissors,
  Search,
  Sparkles,
  Star,
  Trash2,
  Upload,
} from 'lucide-vue-next';
import {
  adminApi,
  type EpisodeItem,
  type PlayLineGroup,
  type VideoDownloadItem,
  type VideoItem,
} from '../api/client';
import {
  categories,
  confirmAction,
  mediaAssets,
  playSources,
  promptInput,
  refreshAll,
  toastError,
  toastSuccess,
  videoFilterCat,
  videoFilterPic,
  videoFilterSource,
  videoFilterStatus,
  videoPage,
  videoRecycle,
  videoRecycleCount,
  videos,
  videoSearch,
  videoSort,
  videoTotal,
  videoTotalPages,
} from '../stores/adminStore';
import BaseDrawer from '../components/ui/BaseDrawer.vue';
import BaseSwitch from '../components/ui/BaseSwitch.vue';

const selectedVideoIds = ref<number[]>([]);
const batchCategoryId = ref<number>(0);

// Video Edit Drawer
const videoDrawerOpen = ref(false);
const videoTab = ref<'basic' | 'commerce' | 'tmdb'>('basic');
const tmdbApiKey = ref('');
const uploadingImg = ref<'' | 'poster' | 'backdrop'>('');
const videoForm = reactive({
  id: 0,
  category_id: 1,
  title: '',
  sub_title: '',
  slug: '',
  poster_url: '',
  backdrop_url: '',
  release_year: 2026,
  region: '中国大陆',
  language: '国语',
  directors_text: '',
  actors_text: '',
  genres_text: '',
  remarks: 'HD',
  rating: 8.5,
  letter: '',
  schedule_weekday: 0,
  tvod_price_cents: 0,
  points_play: 0,
  synopsis: '',
  status: 1,
  is_featured: false,
  lock_manual_edits: true,
});

// Filter-Based Global Batch Drawer (MacCMS vod/batch)
const filterBatchOpen = ref(false);
const filterBatchMatched = ref<number | null>(null);
const filterBatchForm = reactive({
  category_id: 0,
  status: '',
  source_id: 0,
  pic: '',
  keyword: '',
  action: 'publish',
  target_category_id: 0,
  target_source_id: 0,
  hits_min: 200,
  hits_max: 3000,
});

// Dual-Mode Episodes Drawer (Bulk Text Mode <-> Table Mode)
const epModalVideo = ref<VideoItem | null>(null);
const epPlayLines = ref<PlayLineGroup[]>([]);
const selectedSourceId = ref<number>(0);
const editableEpisodes = ref<EpisodeItem[]>([]);
const epEditMode = ref<'text' | 'table'>('text');
const bulkEpisodeText = ref('');

// Downloads Drawer
const dlModalVideo = ref<VideoItem | null>(null);
const editableDownloads = ref<VideoDownloadItem[]>([]);

function switchRecycleMode(isRec: boolean) {
  videoRecycle.value = isRec;
  videoPage.value = 1;
  selectedVideoIds.value = [];
  void refreshAll();
}

function toggleSelectAll(e: Event) {
  const checked = (e.target as HTMLInputElement).checked;
  selectedVideoIds.value = checked ? videos.value.map((v) => v.id) : [];
}

async function changePage(next: number) {
  videoPage.value = Math.max(1, Math.min(videoTotalPages.value, next));
  selectedVideoIds.value = [];
  await refreshAll();
}

async function inlineToggleStatus(v: VideoItem) {
  const next = v.status === 1 ? 0 : 1;
  try {
    await adminApi.batchVideos({ ids: [v.id], action: next === 1 ? 'publish' : 'unpublish' });
    v.status = next;
    toastSuccess(`《${v.title}》已切换为${next === 1 ? '已上线' : '草稿箱'}`);
  } catch (err) {
    toastError(err);
  }
}

async function inlineToggleFeatured(v: VideoItem) {
  const next = !v.is_featured;
  try {
    await adminApi.batchVideos({ ids: [v.id], action: next ? 'feature' : 'unfeature' });
    v.is_featured = next;
    toastSuccess(`《${v.title}》已${next ? '设为首页推荐' : '取消推荐'}`);
  } catch (err) {
    toastError(err);
  }
}

async function runBatch(action: string) {
  if (!selectedVideoIds.value.length) return toastError('请先勾选至少一部影片');
  if (action === 'delete' && !(await confirmAction({ title: '移入回收站', message: `确认将已勾选的 ${selectedVideoIds.value.length} 部影片移入回收站？稍后可随时恢复。`, danger: true, confirmText: '移入回收站' }))) return;
  try {
    const payload: Record<string, unknown> = { ids: selectedVideoIds.value, action };
    if (action === 'move_category') payload.category_id = batchCategoryId.value || categories.value[0]?.id;
    if (action === 'set_vip') payload.preview_sec = 300;
    if (action === 'random_hits') {
      payload.hits_min = 200;
      payload.hits_max = 3000;
    }
    const res = await adminApi.batchVideos(payload);
    selectedVideoIds.value = [];
    toastSuccess(`批量操作成功，共影响 ${res.affected} 条记录`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function restoreSelected(ids: number[]) {
  if (!ids.length) return toastError('请先勾选要恢复的影片');
  try {
    const res = await adminApi.restoreVideos(ids);
    selectedVideoIds.value = [];
    toastSuccess(`已从回收站恢复 ${res.restored} 部影片`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function purgeSelected(ids: number[], all = false) {
  const msg = all
    ? `确认彻底清空回收站全部 ${videoRecycleCount.value} 部影片及其关联剧集？此操作不可恢复！`
    : `确认彻底永久删除已勾选的 ${ids.length} 部影片及其剧集？此操作不可恢复！`;
  if (!(await confirmAction({ title: '彻底永久删除', message: msg, danger: true, confirmText: '永久删除' }))) return;
  try {
    const res = await adminApi.purgeVideos(ids, all);
    selectedVideoIds.value = [];
    toastSuccess(`已彻底删除 ${res.purged} 部影片`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Filter-Based Global Batch ---
function openFilterBatch() {
  filterBatchMatched.value = null;
  Object.assign(filterBatchForm, {
    category_id: videoFilterCat.value,
    status: videoFilterStatus.value,
    source_id: videoFilterSource.value,
    pic: videoFilterPic.value,
    keyword: videoSearch.value,
    action: 'publish',
    target_category_id: categories.value[0]?.id ?? 0,
    target_source_id: playSources.value[0]?.id ?? 0,
    hits_min: 200,
    hits_max: 3000,
  });
  filterBatchOpen.value = true;
}

function buildFilterBatchPayload(dryRun: boolean) {
  const payload: Record<string, unknown> = {
    category_id: filterBatchForm.category_id,
    source_id: filterBatchForm.source_id,
    pic: filterBatchForm.pic,
    keyword: filterBatchForm.keyword,
    action: filterBatchForm.action,
    target_category_id: filterBatchForm.target_category_id,
    target_source_id: filterBatchForm.target_source_id,
    hits_min: filterBatchForm.hits_min,
    hits_max: filterBatchForm.hits_max,
    dry_run: dryRun,
  };
  if (filterBatchForm.status !== '') payload.status = Number(filterBatchForm.status);
  return payload;
}

async function previewFilterBatch() {
  try {
    const res = await adminApi.batchVideosByFilter(buildFilterBatchPayload(true));
    filterBatchMatched.value = res.matched;
    toastSuccess(`当前筛选条件共命中全库 ${res.matched} 部影片`);
  } catch (err) {
    toastError(err);
  }
}

async function executeFilterBatch() {
  if (!(await confirmAction({
    title: '确认执行按条件全库批处理？',
    message: `即将对全库所有符合筛选条件的影片执行「${filterBatchForm.action}」操作（${filterBatchMatched.value !== null ? '预计影响 ' + filterBatchMatched.value + ' 部' : '建议先点预览命中数'}），确认继续？`,
    danger: filterBatchForm.action === 'delete' || filterBatchForm.action === 'purge_source_episodes',
    confirmText: '立即执行',
  }))) return;
  try {
    const res = await adminApi.batchVideosByFilter(buildFilterBatchPayload(false));
    toastSuccess(`全库批处理完成：命中 ${res.matched} 部，成功处理 ${res.affected} 条记录`);
    filterBatchOpen.value = false;
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Video Create / Edit & Image Upload ---
function splitCSV(raw: string): string[] {
  return raw.split(/[,，/\n]/).map((s) => s.trim()).filter(Boolean);
}

function openCreateVideo() {
  videoTab.value = 'basic';
  Object.assign(videoForm, {
    id: 0,
    category_id: categories.value[0]?.id ?? 1,
    title: '',
    sub_title: '',
    slug: '',
    poster_url: '',
    backdrop_url: '',
    release_year: 2026,
    region: '中国大陆',
    language: '国语',
    directors_text: '',
    actors_text: '',
    genres_text: '',
    remarks: 'HD',
    rating: 8.0,
    letter: '',
    schedule_weekday: 0,
    tvod_price_cents: 0,
    points_play: 0,
    synopsis: '',
    status: 1,
    is_featured: false,
    lock_manual_edits: true,
  });
  videoDrawerOpen.value = true;
}

function openEditVideo(v: VideoItem) {
  videoTab.value = 'basic';
  Object.assign(videoForm, {
    id: v.id,
    category_id: v.category_id,
    title: v.title,
    sub_title: v.sub_title || '',
    slug: v.slug,
    poster_url: v.poster_url,
    backdrop_url: v.backdrop_url || '',
    release_year: v.release_year || 2026,
    region: v.region,
    language: v.language || '',
    directors_text: (v.directors ?? []).join(', '),
    actors_text: (v.actors ?? []).join(', '),
    genres_text: (v.genres ?? []).join(', '),
    remarks: v.remarks,
    rating: v.rating,
    letter: v.letter ?? '',
    schedule_weekday: v.schedule_weekday ?? 0,
    tvod_price_cents: v.tvod_price_cents ?? 0,
    points_play: v.points_play ?? 0,
    synopsis: v.synopsis,
    status: v.status,
    is_featured: v.is_featured,
    lock_manual_edits: true,
  });
  videoDrawerOpen.value = true;
}

async function handleImageUpload(field: 'poster' | 'backdrop', e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  uploadingImg.value = field;
  try {
    const res = await adminApi.uploadImage(file);
    if (field === 'poster') videoForm.poster_url = res.url;
    else videoForm.backdrop_url = res.url;
    toastSuccess('图片上传成功，已自动回填地址');
  } catch (err) {
    toastError(err);
  } finally {
    uploadingImg.value = '';
  }
}

async function saveVideo() {
  const payload = {
    category_id: videoForm.category_id,
    title: videoForm.title,
    sub_title: videoForm.sub_title,
    slug: videoForm.slug,
    poster_url: videoForm.poster_url,
    backdrop_url: videoForm.backdrop_url,
    release_year: videoForm.release_year,
    region: videoForm.region,
    language: videoForm.language,
    directors: splitCSV(videoForm.directors_text),
    actors: splitCSV(videoForm.actors_text),
    genres: splitCSV(videoForm.genres_text),
    remarks: videoForm.remarks,
    rating: videoForm.rating,
    letter: videoForm.letter,
    schedule_weekday: videoForm.schedule_weekday,
    tvod_price_cents: videoForm.tvod_price_cents,
    points_play: videoForm.points_play,
    synopsis: videoForm.synopsis,
    status: videoForm.status,
    is_featured: videoForm.is_featured,
    lock_manual_edits: videoForm.lock_manual_edits,
  };
  try {
    if (videoForm.id === 0) {
      await adminApi.createVideo(payload);
      toastSuccess('影片创建成功');
    } else {
      await adminApi.updateVideo(videoForm.id, payload);
      toastSuccess('影片已保存（手动修改字段已自动加锁防采集覆盖）');
    }
    videoDrawerOpen.value = false;
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function scrapeTMDB() {
  if (!videoForm.id) return toastError('请先保存影片后再执行 TMDB 刮削');
  try {
    const updated = await adminApi.scrapeTMDB(videoForm.id, {
      api_key: tmdbApiKey.value,
      query: videoForm.title,
      lock_all: true,
    });
    Object.assign(videoForm, {
      poster_url: updated.poster_url,
      backdrop_url: updated.backdrop_url || videoForm.backdrop_url,
      release_year: updated.release_year,
      rating: updated.rating,
      synopsis: updated.synopsis,
      directors_text: (updated.directors ?? []).join(', '),
      actors_text: (updated.actors ?? []).join(', '),
      genres_text: (updated.genres ?? []).join(', '),
    });
    toastSuccess(`TMDB 刮削成功 (${updated.tmdb_id})，高清海报与简介已自动锁定！`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function removeVideo(id: number) {
  if (!(await confirmAction({ title: '移入回收站', message: '确认将该影片移入回收站？可在回收站随时恢复或彻底删除。', danger: true, confirmText: '移入回收站' }))) return;
  try {
    await adminApi.deleteVideo(id);
    toastSuccess('影片已移入回收站');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Dual-Mode Episode Editor (MacCMS vod/info Text <-> Table) ---
function episodesToText(eps: EpisodeItem[]): string {
  return eps.map((e, i) => `${e.title || `第${String(i + 1).padStart(2, '0')}集`}$${e.play_url || ''}`).join('\n');
}

function textToEpisodes(text: string, prev: EpisodeItem[]): EpisodeItem[] {
  const byUrl = new Map<string, EpisodeItem>();
  for (const p of prev) {
    if (p.play_url) byUrl.set(p.play_url.trim(), p);
  }
  const lines = text.split(/\r?\n/).map((l) => l.trim()).filter(Boolean);
  return lines.map((line, idx) => {
    let title = `第${String(idx + 1).padStart(2, '0')}集`;
    let play_url = line;
    const sep = line.indexOf('$');
    if (sep >= 0) {
      const left = line.slice(0, sep).trim();
      const right = line.slice(sep + 1).trim();
      if (left) title = left;
      play_url = right;
    }
    const existing = byUrl.get(play_url) || prev[idx];
    return {
      id: existing?.id,
      episode_no: idx + 1,
      sort_order: idx + 1,
      title,
      play_url,
      asset_id: existing?.asset_id ?? null,
      is_vip: existing?.is_vip ?? false,
      preview_sec: existing?.preview_sec ?? 0,
      intro_end_sec: existing?.intro_end_sec ?? 0,
    };
  });
}

function switchEpMode(next: 'text' | 'table') {
  if (next === epEditMode.value) return;
  if (next === 'table') {
    editableEpisodes.value = textToEpisodes(bulkEpisodeText.value, editableEpisodes.value);
  } else {
    bulkEpisodeText.value = episodesToText(editableEpisodes.value);
  }
  epEditMode.value = next;
}

function syncCurrentEpisodes(): EpisodeItem[] {
  if (epEditMode.value === 'text') {
    editableEpisodes.value = textToEpisodes(bulkEpisodeText.value, editableEpisodes.value);
  }
  return editableEpisodes.value;
}

function epFixNumbers() {
  const list = syncCurrentEpisodes();
  editableEpisodes.value = list.map((e, i) => ({
    ...e,
    episode_no: i + 1,
    sort_order: i + 1,
    title: `第${String(i + 1).padStart(2, '0')}集`,
  }));
  bulkEpisodeText.value = episodesToText(editableEpisodes.value);
  toastSuccess(`已校正 ${editableEpisodes.value.length} 集的集号与标准标题`);
}

function epReverseOrder() {
  const list = syncCurrentEpisodes().slice().reverse();
  editableEpisodes.value = list.map((e, i) => ({ ...e, episode_no: i + 1, sort_order: i + 1 }));
  bulkEpisodeText.value = episodesToText(editableEpisodes.value);
  toastSuccess('已将当前线路剧集倒序排列');
}

async function epStripPrefix() {
  const prefix = await promptInput({
    title: '批量去除前缀',
    message: '输入要从每集标题或播放地址开头移除的前缀文本（例如资源站广告前缀或旧域名）：',
    placeholder: '如：高清- 或 https://old.com/',
    confirmText: '执行去除',
  });
  if (!prefix) return;
  const list = syncCurrentEpisodes();
  editableEpisodes.value = list.map((e) => ({
    ...e,
    title: e.title.startsWith(prefix) ? e.title.slice(prefix.length) : e.title,
    play_url: e.play_url.startsWith(prefix) ? e.play_url.slice(prefix.length) : e.play_url,
  }));
  bulkEpisodeText.value = episodesToText(editableEpisodes.value);
  toastSuccess('已批量去除指定前缀');
}

async function epClearAll() {
  if (!(await confirmAction({ title: '清空当前线路剧集', message: '确认清空当前播放线路的全部剧集？保存后生效。', danger: true }))) return;
  editableEpisodes.value = [];
  bulkEpisodeText.value = '';
}

async function openEpisodes(v: VideoItem) {
  epModalVideo.value = v;
  try {
    const res = await adminApi.getVideoEpisodes(v.id);
    epPlayLines.value = res.play_lines ?? [];
    const firstSrc = epPlayLines.value[0]?.source.id ?? playSources.value[0]?.id ?? 0;
    selectEpisodeSource(firstSrc);
  } catch (err) {
    toastError(err);
  }
}

function selectEpisodeSource(sourceId: number) {
  selectedSourceId.value = sourceId;
  const line = epPlayLines.value.find((l) => l.source.id === sourceId);
  editableEpisodes.value = (line?.episodes ?? []).map((e) => ({ ...e }));
  bulkEpisodeText.value = episodesToText(editableEpisodes.value);
}

function addEpisodeRow() {
  const nextNo = editableEpisodes.value.length + 1;
  editableEpisodes.value.push({
    episode_no: nextNo,
    title: `第${String(nextNo).padStart(2, '0')}集`,
    play_url: '',
    asset_id: null,
  });
}

async function handleSubtitleUpload(epId: number | undefined, e: Event) {
  if (!epId) return toastError('请先保存剧集后再上传外挂字幕');
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  try {
    const track = await adminApi.uploadSubtitle(epId, file);
    toastSuccess(`字幕上传成功（已转 WebVTT）：${track.label}`);
  } catch (err) {
    toastError(err);
  }
}

async function saveEpisodes() {
  if (!epModalVideo.value || !selectedSourceId.value) return;
  const finalList = syncCurrentEpisodes();
  try {
    await adminApi.saveVideoEpisodes(epModalVideo.value.id, selectedSourceId.value, finalList);
    toastSuccess(`已规范化保存 ${finalList.length} 集剧集`);
    epModalVideo.value = null;
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function openDownloads(v: VideoItem) {
  dlModalVideo.value = v;
  try {
    const res = await adminApi.listVideoDownloads(v.id);
    editableDownloads.value = (res.items ?? []).map((x) => ({ ...x }));
  } catch (err) {
    toastError(err);
  }
}

function addDownloadRow() {
  editableDownloads.value.push({ provider: 'quark', title: '4K 原盘资源', download_url: '', extract_code: '', file_size: '' });
}

async function saveDownloads() {
  if (!dlModalVideo.value) return;
  try {
    await adminApi.saveVideoDownloads(dlModalVideo.value.id, editableDownloads.value);
    toastSuccess('网盘 / 磁力下载资源已保存');
    dlModalVideo.value = null;
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <section>
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>影片与剧集管理 <span class="tag blue num">共 {{ videoTotal }} 部</span></h1>
        <p>支持多维筛选、行内一键状态/推荐切换、双模剧集快编（文本 ↔ 表格）、按条件全库批处理与回收站保护。</p>
      </div>
      <div class="ops">
        <div class="seg-tabs" style="margin:0">
          <button type="button" class="seg-tab" :class="{ active: !videoRecycle }" @click="switchRecycleMode(false)">正常片库</button>
          <button type="button" class="seg-tab" :class="{ active: videoRecycle }" @click="switchRecycleMode(true)">
            回收站 <span v-if="videoRecycleCount" class="tag red" style="margin-left:4px">{{ videoRecycleCount }}</span>
          </button>
        </div>
        <button v-if="!videoRecycle" type="button" class="btn secondary" @click="openFilterBatch">
          <Filter :size="14" /> 按条件批处理
        </button>
        <button v-if="!videoRecycle" type="button" class="btn primary" @click="openCreateVideo">
          <Plus :size="15" /> 新建影片
        </button>
        <button v-else type="button" class="btn danger" :disabled="!videoRecycleCount" @click="purgeSelected([], true)">
          <Trash2 :size="14" /> 清空回收站
        </button>
      </div>
    </div>

    <!-- MacCMS Multi-Dimensional Filter Toolbar -->
    <div class="toolbar">
      <div class="toolbar-group" style="flex-wrap:wrap">
        <select v-model.number="videoFilterCat" style="width:130px" @change="videoPage = 1; refreshAll()">
          <option :value="0">全部分类</option>
          <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.parent_id ? '├ ' : '' }}{{ c.name }}</option>
        </select>
        <select v-if="!videoRecycle" v-model="videoFilterStatus" style="width:110px" @change="videoPage = 1; refreshAll()">
          <option value="">全部状态</option>
          <option value="1">已上线</option>
          <option value="0">草稿箱</option>
          <option value="2">已下架</option>
        </select>
        <select v-model.number="videoFilterSource" style="width:140px" @change="videoPage = 1; refreshAll()">
          <option :value="0">全部播放线路</option>
          <option :value="-1">无播放地址（空片）</option>
          <option v-for="ps in playSources" :key="ps.id" :value="ps.id">含：{{ ps.name }}</option>
        </select>
        <select v-model="videoFilterPic" style="width:115px" @change="videoPage = 1; refreshAll()">
          <option value="">全部封面图</option>
          <option value="empty">无封面图</option>
          <option value="remote">外链海报</option>
          <option value="local">本地存储</option>
        </select>
        <select v-model="videoSort" style="width:115px" @change="videoPage = 1; refreshAll()">
          <option value="updated">最近更新</option>
          <option value="hits">总热度降序</option>
          <option value="hits_day">日热度降序</option>
          <option value="rating">评分最高</option>
          <option value="id_desc">最新入库</option>
        </select>
        <div class="inline-row">
          <input v-model="videoSearch" placeholder="搜索片名 / 副标题..." style="width:185px" @keyup.enter="videoPage = 1; refreshAll()" />
          <button type="button" class="btn secondary" @click="videoPage = 1; refreshAll()">
            <Search :size="14" /> 检索
          </button>
        </div>
      </div>
    </div>

    <!-- Batch Actions Bar -->
    <div v-if="selectedVideoIds.length" class="batch-bar">
      <strong>已勾选 {{ selectedVideoIds.length }} 部：</strong>
      <template v-if="!videoRecycle">
        <button type="button" class="btn secondary sm" @click="runBatch('publish')">批量上线</button>
        <button type="button" class="btn secondary sm" @click="runBatch('unpublish')">批量草稿</button>
        <button type="button" class="btn secondary sm" @click="runBatch('feature')">设为推荐</button>
        <button type="button" class="btn secondary sm" @click="runBatch('set_vip')">全集设 VIP</button>
        <button type="button" class="btn secondary sm" @click="runBatch('unset_vip')">取消 VIP</button>
        <button type="button" class="btn secondary sm" @click="runBatch('random_hits')">随机点击量</button>
        <select v-model.number="batchCategoryId" style="width:125px;height:28px;padding:2px 8px">
          <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
        </select>
        <button type="button" class="btn secondary sm" @click="runBatch('move_category')">转移分类</button>
        <button type="button" class="btn danger sm" @click="runBatch('delete')">移入回收站</button>
      </template>
      <template v-else>
        <button type="button" class="btn primary sm" @click="restoreSelected(selectedVideoIds)"><RotateCcw :size="12" /> 批量恢复上线</button>
        <button type="button" class="btn danger sm" @click="purgeSelected(selectedVideoIds, false)"><Trash2 :size="12" /> 批量彻底删除</button>
      </template>
    </div>

    <!-- High-Density Table -->
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th style="width:36px"><input type="checkbox" :checked="videos.length > 0 && selectedVideoIds.length === videos.length" @change="toggleSelectAll" /></th>
            <th style="width:54px">海报</th>
            <th>ID / 影片标题</th>
            <th>分类</th>
            <th>年份 / 地区</th>
            <th>热度 (日 / 总)</th>
            <th>状态（点按快切）/ 备注</th>
            <th style="width:270px">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="v in videos" :key="v.id">
            <td><input v-model="selectedVideoIds" type="checkbox" :value="v.id" /></td>
            <td>
              <img v-if="v.poster_url" class="thumb-poster" :src="v.poster_url" :alt="v.title" />
              <div v-else class="thumb-poster" style="display:grid;place-items:center;color:var(--text-muted)"><Film :size="14" /></div>
            </td>
            <td>
              <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap">
                <code>#{{ v.id }}</code>
                <strong>{{ v.title }}</strong>
                <button
                  v-if="!videoRecycle"
                  type="button"
                  class="inline-pill-btn"
                  :class="{ on: v.is_featured }"
                  title="点击切换首页推荐"
                  @click="inlineToggleFeatured(v)"
                >
                  <Star :size="11" /> {{ v.is_featured ? '已推荐' : '推荐' }}
                </button>
                <span v-if="v.points_play" class="tag amber">{{ v.points_play }}积分</span>
              </div>
              <div style="font-size:11.5px;color:var(--text-muted);margin-top:2px">{{ v.sub_title || v.slug }}</div>
            </td>
            <td><span class="tag">{{ v.category?.name || ('#' + v.category_id) }}</span></td>
            <td class="num">{{ v.release_year || '-' }} · {{ v.region || '-' }}</td>
            <td class="num">{{ v.hits_day ?? 0 }} / <strong>{{ v.hits_total ?? 0 }}</strong></td>
            <td>
              <button
                v-if="!videoRecycle"
                type="button"
                class="tag click-tag"
                :class="v.status === 1 ? 'green' : 'amber'"
                title="点击一键切换上线/草稿"
                @click="inlineToggleStatus(v)"
              >
                {{ v.status === 1 ? '已上线' : '草稿' }}
              </button>
              <span v-else class="tag red">已删待恢复</span>
              <span style="margin-left:6px;font-size:12px;color:var(--text-secondary)">{{ v.remarks }}</span>
            </td>
            <td>
              <div v-if="!videoRecycle" class="ops nowrap">
                <button type="button" class="btn secondary sm" @click="openEditVideo(v)"><Edit3 :size="12" /> 编辑</button>
                <button type="button" class="btn soft sm" @click="openEpisodes(v)"><Layers :size="12" /> 剧集</button>
                <button type="button" class="btn secondary sm" @click="openDownloads(v)"><Download :size="12" /> 网盘</button>
                <button type="button" class="btn danger sm icon-only" title="移入回收站" @click="removeVideo(v.id)"><Trash2 :size="13" /></button>
              </div>
              <div v-else class="ops nowrap">
                <button type="button" class="btn primary sm" @click="restoreSelected([v.id])"><RotateCcw :size="12" /> 恢复</button>
                <button type="button" class="btn danger sm" @click="purgeSelected([v.id], false)"><Trash2 :size="12" /> 彻底删除</button>
              </div>
            </td>
          </tr>
          <tr v-if="!videos.length">
            <td colspan="8" class="empty-cell">{{ videoRecycle ? '回收站空空如也' : '暂无匹配的影片记录，请调整筛选条件或新建影片' }}</td>
          </tr>
        </tbody>
      </table>
      <div class="pager-bar">
        <span class="num">第 {{ videoPage }} / {{ videoTotalPages }} 页 · 共 {{ videoTotal }} 条</span>
        <div class="ops">
          <button type="button" class="btn secondary sm" :disabled="videoPage <= 1" @click="changePage(videoPage - 1)"><ChevronLeft :size="14" /> 上一页</button>
          <button type="button" class="btn secondary sm" :disabled="videoPage >= videoTotalPages" @click="changePage(videoPage + 1)">下一页 <ChevronRight :size="14" /></button>
        </div>
      </div>
    </div>

    <!-- Drawer 1: Edit / Create Video with Complete Fields & Local Image Upload -->
    <BaseDrawer
      :open="videoDrawerOpen"
      :title="videoForm.id ? `编辑影片 #${videoForm.id}` : '新建影片'"
      :subtitle="videoForm.id ? '手动保存修改的字段将自动加锁，防止后续采集覆盖' : '填写完整演职员、海报与简介，支持一键上传本地封面图'"
      size="lg"
      @close="videoDrawerOpen = false"
    >
      <div class="seg-tabs">
        <button type="button" class="seg-tab" :class="{ active: videoTab === 'basic' }" @click="videoTab = 'basic'">基础信息与演职员</button>
        <button type="button" class="seg-tab" :class="{ active: videoTab === 'commerce' }" @click="videoTab = 'commerce'">排期与付费点播</button>
        <button v-if="videoForm.id" type="button" class="seg-tab" :class="{ active: videoTab === 'tmdb' }" @click="videoTab = 'tmdb'">TMDB 一键刮削</button>
      </div>

      <template v-if="videoTab === 'basic'">
        <div class="form-grid">
          <label class="field">影片标题 <input v-model="videoForm.title" required /></label>
          <label class="field">副标题 / 别名 <input v-model="videoForm.sub_title" placeholder="英文名或别称" /></label>
          <label class="field">所属分类
            <select v-model.number="videoForm.category_id">
              <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.parent_id ? '├ ' : '' }}{{ c.name }}</option>
            </select>
          </label>
          <label class="field">URL Slug（留空自动生成） <input v-model="videoForm.slug" /></label>
          <label class="field">发布状态
            <select v-model.number="videoForm.status">
              <option :value="1">已上线发布</option>
              <option :value="0">草稿箱待审</option>
              <option :value="2">已下架</option>
            </select>
          </label>
          <label class="field">集数/清晰度备注 <input v-model="videoForm.remarks" placeholder="如：更新至12集 / HD" /></label>
          <label class="field">上映年份 <input v-model.number="videoForm.release_year" type="number" /></label>
          <label class="field">制片地区 <input v-model="videoForm.region" /></label>
          <label class="field">对白语言 <input v-model="videoForm.language" placeholder="国语 / 英语 / 日语" /></label>
          <label class="field">综合评分 <input v-model.number="videoForm.rating" type="number" step="0.1" /></label>
          <label class="field">导演（逗号分隔） <input v-model="videoForm.directors_text" placeholder="如：郭帆" /></label>
          <label class="field">主演（逗号分隔） <input v-model="videoForm.actors_text" placeholder="如：吴京, 刘德华" /></label>
          <label class="field">剧情类型标签（逗号分隔） <input v-model="videoForm.genres_text" placeholder="如：科幻, 冒险, 灾难" /></label>
          <label class="field">片名首字母 (A-Z / #) <input v-model="videoForm.letter" maxlength="1" placeholder="留空自动计算" /></label>
        </div>

        <div class="form-grid" style="margin-top:12px">
          <div class="field">
            <span>竖版海报封面 URL</span>
            <div class="inline-row">
              <input v-model="videoForm.poster_url" placeholder="https://... 或点击右侧本地上传" style="flex:1" />
              <label class="btn secondary sm" style="cursor:pointer;white-space:nowrap">
                <ImagePlus :size="13" /> {{ uploadingImg === 'poster' ? '上传中' : '上传' }}
                <input type="file" accept="image/*" style="display:none" @change="handleImageUpload('poster', $event)" />
              </label>
            </div>
            <img v-if="videoForm.poster_url" :src="videoForm.poster_url" class="preview-img" alt="poster" />
          </div>
          <div class="field">
            <span>横版剧照 / 轮播背景图 URL</span>
            <div class="inline-row">
              <input v-model="videoForm.backdrop_url" placeholder="https://... 或点击右侧本地上传" style="flex:1" />
              <label class="btn secondary sm" style="cursor:pointer;white-space:nowrap">
                <ImagePlus :size="13" /> {{ uploadingImg === 'backdrop' ? '上传中' : '上传' }}
                <input type="file" accept="image/*" style="display:none" @change="handleImageUpload('backdrop', $event)" />
              </label>
            </div>
            <img v-if="videoForm.backdrop_url" :src="videoForm.backdrop_url" class="preview-img wide" alt="backdrop" />
          </div>
        </div>

        <label class="field" style="margin-top:12px">剧情简介 <textarea v-model="videoForm.synopsis" rows="4" /></label>
        <div class="switch-grid" style="margin-top:16px">
          <BaseSwitch v-model="videoForm.is_featured" label="首页轮播推荐" />
          <BaseSwitch v-if="videoForm.id" v-model="videoForm.lock_manual_edits" label="锁定本次人工修改字段（防采集覆盖）" />
        </div>
      </template>

      <template v-else-if="videoTab === 'commerce'">
        <div class="form-grid">
          <label class="field">周更追番排期（前台 /schedule）
            <select v-model.number="videoForm.schedule_weekday">
              <option :value="0">未排期</option>
              <option :value="1">周一更新</option>
              <option :value="2">周二更新</option>
              <option :value="3">周三更新</option>
              <option :value="4">周四更新</option>
              <option :value="5">周五更新</option>
              <option :value="6">周六更新</option>
              <option :value="7">周日更新</option>
            </select>
          </label>
          <label class="field">单部付费点播价（分，0 为不单卖）
            <input v-model.number="videoForm.tvod_price_cents" type="number" min="0" />
            <span class="hint">例如 500 表示 ¥5.00 单部点播解锁</span>
          </label>
          <label class="field">积分点播解锁价（积分，0 为不按积分收费）
            <input v-model.number="videoForm.points_play" type="number" min="0" />
            <span class="hint">会员可使用签到/邀请积分永久解锁本片</span>
          </label>
        </div>
      </template>

      <template v-else>
        <div class="card">
          <div class="card-body">
            <p style="margin-top:0;font-size:13px;color:var(--text-secondary)">一键向 TMDB 检索《{{ videoForm.title }}》，自动补全高清海报、背景剧照、导演主演、评分与中文简介，并自动锁定字段防采集覆盖。</p>
            <div class="inline-row">
              <input v-model="tmdbApiKey" placeholder="TMDB API Key（留空自动读取站长全局配置）" />
              <button type="button" class="btn primary" @click="scrapeTMDB">
                <Sparkles :size="14" /> 立即刮削
              </button>
            </div>
          </div>
        </div>
      </template>

      <template #footer>
        <button type="button" class="btn secondary" @click="videoDrawerOpen = false">取消</button>
        <button type="button" class="btn primary" @click="saveVideo">保存影片</button>
      </template>
    </BaseDrawer>

    <!-- Drawer 2: Dual-Mode Normalized Episodes Power Editor (Text Bulk Mode <-> Table Mode) -->
    <BaseDrawer
      :open="!!epModalVideo"
      :title="`剧集线路编辑器 — ${epModalVideo?.title || ''}`"
      subtitle="支持苹果CMS风格批量文本粘贴（第01集$URL）与表格精修模式无损互转，内置一键校正集号与倒序"
      size="xl"
      @close="epModalVideo = null"
    >
      <div class="toolbar" style="margin-bottom:12px">
        <div class="toolbar-group">
          <select :value="selectedSourceId" style="width:220px" @change="selectEpisodeSource(Number(($event.target as HTMLSelectElement).value))">
            <option v-for="ps in playSources" :key="ps.id" :value="ps.id">{{ ps.name }} ({{ ps.source_type }})</option>
          </select>
          <div class="seg-tabs" style="margin:0">
            <button type="button" class="seg-tab" :class="{ active: epEditMode === 'text' }" @click="switchEpMode('text')">批量文本模式 (第01集$URL)</button>
            <button type="button" class="seg-tab" :class="{ active: epEditMode === 'table' }" @click="switchEpMode('table')">表格精修模式 (VIP/字幕)</button>
          </div>
        </div>
        <div class="toolbar-group">
          <button type="button" class="btn secondary sm" @click="epFixNumbers"><ListOrdered :size="12" /> 校正集号</button>
          <button type="button" class="btn secondary sm" @click="epReverseOrder"><ArrowDownUp :size="12" /> 倒序排列</button>
          <button type="button" class="btn secondary sm" @click="epStripPrefix"><Scissors :size="12" /> 去前缀</button>
          <button type="button" class="btn danger sm" @click="epClearAll"><Trash2 :size="12" /> 清空</button>
        </div>
      </div>

      <template v-if="epEditMode === 'text'">
        <p style="margin:0 0 8px;font-size:12.5px;color:var(--text-muted)">
          每行一集，格式：<code>剧集名称$播放地址</code>（支持直接从资源站粘贴，不写名称时自动补全 <code>第01集</code>）。
        </p>
        <textarea
          v-model="bulkEpisodeText"
          rows="16"
          style="width:100%;font-family:var(--font-mono);font-size:12.5px;line-height:1.65"
          placeholder="第01集$https://example.com/01/index.m3u8&#10;第02集$https://example.com/02/index.m3u8"
        />
      </template>

      <template v-else>
        <div style="margin-bottom:10px;display:flex;justify-content:space-between;align-items:center">
          <button type="button" class="btn soft sm" @click="addEpisodeRow"><Plus :size="14" /> 新增一集</button>
          <span class="tag blue num">当前共 {{ editableEpisodes.length }} 集</span>
        </div>
        <div class="ep-editor-list">
          <div v-for="(ep, idx) in editableEpisodes" :key="idx" class="ep-card">
            <input v-model.number="ep.episode_no" type="number" class="cell-input" style="width:62px" placeholder="集号" />
            <input v-model="ep.title" class="cell-input" style="width:115px" placeholder="集标题" />
            <select v-model="ep.asset_id" class="cell-input" style="width:170px">
              <option :value="null">-- 外链模式 --</option>
              <option v-for="a in mediaAssets.filter((m) => m.transcode_status === 3)" :key="a.id" :value="a.id">
                自有 #{{ a.id }} {{ a.title }}
              </option>
            </select>
            <input v-model="ep.play_url" class="cell-input" style="flex:1;min-width:150px" placeholder="外链 URL（绑自有媒资可留空）" />
            <label class="inline-row" style="font-size:12px;white-space:nowrap"><input v-model="ep.is_vip" type="checkbox" /> VIP</label>
            <input v-model.number="ep.preview_sec" type="number" class="cell-input" style="width:68px" placeholder="试看秒" title="试看秒数" />
            <input v-model.number="ep.intro_end_sec" type="number" class="cell-input" style="width:68px" placeholder="片头秒" title="片头结束秒" />
            <label class="btn secondary xs" style="cursor:pointer">
              <Upload :size="12" /> 字幕
              <input type="file" accept=".vtt,.srt" style="display:none" @change="handleSubtitleUpload(ep.id, $event)" />
            </label>
            <button type="button" class="btn danger xs icon-only" @click="editableEpisodes.splice(idx, 1)"><Trash2 :size="12" /></button>
          </div>
          <div v-if="!editableEpisodes.length" class="empty-cell">当前播放线路暂无剧集，点击「新增一集」或切到批量文本模式粘贴</div>
        </div>
      </template>

      <template #footer>
        <button type="button" class="btn secondary" @click="epModalVideo = null">取消</button>
        <button type="button" class="btn primary" @click="saveEpisodes">保存当前线路剧集</button>
      </template>
    </BaseDrawer>

    <!-- Drawer 3: Filter-Based Global Batch Operations -->
    <BaseDrawer
      :open="filterBatchOpen"
      title="按条件全库批处理（无需翻页逐条勾选）"
      subtitle="对齐苹果CMS vod/batch：对满足筛选条件的全部影片一次性执行修改、清线路或移入回收站"
      size="md"
      @close="filterBatchOpen = false"
    >
      <div class="form-section-title">1. 目标影片筛选条件</div>
      <div class="form-grid">
        <label class="field">所属分类
          <select v-model.number="filterBatchForm.category_id">
            <option :value="0">全部分类</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.parent_id ? '├ ' : '' }}{{ c.name }}</option>
          </select>
        </label>
        <label class="field">发布状态
          <select v-model="filterBatchForm.status">
            <option value="">全部状态</option>
            <option value="1">已上线</option>
            <option value="0">草稿箱</option>
            <option value="2">已下架</option>
          </select>
        </label>
        <label class="field">播放线路条件
          <select v-model.number="filterBatchForm.source_id">
            <option :value="0">不限线路</option>
            <option :value="-1">仅限无播放地址（空片）</option>
            <option v-for="ps in playSources" :key="ps.id" :value="ps.id">包含：{{ ps.name }}</option>
          </select>
        </label>
        <label class="field">封面图状态
          <select v-model="filterBatchForm.pic">
            <option value="">不限封面</option>
            <option value="empty">无封面图</option>
            <option value="remote">外链海报</option>
            <option value="local">本地存储</option>
          </select>
        </label>
      </div>
      <label class="field" style="margin-top:10px">标题关键词过滤（可选）
        <input v-model="filterBatchForm.keyword" placeholder="留空匹配上述条件全部影片" />
      </label>

      <div class="form-section-title">2. 要执行的批量动作</div>
      <div class="form-grid">
        <label class="field">操作动作
          <select v-model="filterBatchForm.action">
            <option value="publish">批量上线发布</option>
            <option value="unpublish">批量转为草稿</option>
            <option value="move_category">批量转移至目标分类</option>
            <option value="feature">批量设为推荐</option>
            <option value="unfeature">批量取消推荐</option>
            <option value="random_hits">批量生成随机点击量</option>
            <option value="purge_source_episodes">批量清空指定线路剧集</option>
            <option value="delete">批量移入回收站</option>
          </select>
        </label>
        <label v-if="filterBatchForm.action === 'move_category'" class="field">目标分类
          <select v-model.number="filterBatchForm.target_category_id">
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
        </label>
        <label v-if="filterBatchForm.action === 'purge_source_episodes'" class="field">要清空的播放线路
          <select v-model.number="filterBatchForm.target_source_id">
            <option v-for="ps in playSources" :key="ps.id" :value="ps.id">{{ ps.name }} ({{ ps.code }})</option>
          </select>
        </label>
        <template v-if="filterBatchForm.action === 'random_hits'">
          <label class="field">最小点击量 <input v-model.number="filterBatchForm.hits_min" type="number" /></label>
          <label class="field">最大点击量 <input v-model.number="filterBatchForm.hits_max" type="number" /></label>
        </template>
      </div>

      <div v-if="filterBatchMatched !== null" class="batch-bar" style="margin-top:14px;margin-bottom:0">
        <strong>预览命中结果：</strong>全库共有 <strong class="num">{{ filterBatchMatched }}</strong> 部影片符合当前筛选条件。
      </div>

      <template #footer>
        <button type="button" class="btn secondary" @click="previewFilterBatch">预览命中数量</button>
        <button type="button" class="btn primary" @click="executeFilterBatch">确认执行全库批处理</button>
      </template>
    </BaseDrawer>

    <!-- Drawer 4: Cloud Downloads Manager -->
    <BaseDrawer
      :open="!!dlModalVideo"
      :title="`网盘 / 磁力下载管理 — ${dlModalVideo?.title || ''}`"
      subtitle="配置夸克/百度/阿里云盘或磁力链与提取码，自动渲染至影片详情页下载区"
      size="lg"
      @close="dlModalVideo = null"
    >
      <div style="margin-bottom:12px">
        <button type="button" class="btn soft sm" @click="addDownloadRow"><Plus :size="14" /> 新增下载链接</button>
      </div>
      <div class="ep-editor-list">
        <div v-for="(dl, idx) in editableDownloads" :key="idx" class="ep-card">
          <select v-model="dl.provider" class="cell-input" style="width:110px">
            <option value="quark">夸克网盘</option>
            <option value="baidu">百度网盘</option>
            <option value="aliyun">阿里云盘</option>
            <option value="magnet">磁力链接</option>
            <option value="direct">直链下载</option>
          </select>
          <input v-model="dl.title" class="cell-input" style="width:140px" placeholder="资源名" />
          <input v-model="dl.download_url" class="cell-input" style="flex:1" placeholder="网盘地址或 magnet:?xt=..." />
          <input v-model="dl.extract_code" class="cell-input" style="width:84px" placeholder="提取码" />
          <input v-model="dl.file_size" class="cell-input" style="width:84px" placeholder="8.5GB" />
          <button type="button" class="btn danger xs icon-only" @click="editableDownloads.splice(idx, 1)"><Trash2 :size="12" /></button>
        </div>
        <div v-if="!editableDownloads.length" class="empty-cell">暂无网盘或磁力链接</div>
      </div>

      <template #footer>
        <button type="button" class="btn secondary" @click="dlModalVideo = null">取消</button>
        <button type="button" class="btn primary" @click="saveDownloads">保存下载资源</button>
      </template>
    </BaseDrawer>
  </section>
</template>

<style scoped>
.ep-editor-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ep-card {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
  flex-wrap: wrap;
}
.click-tag {
  cursor: pointer;
  border: none;
  font-family: inherit;
}
.inline-pill-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 1px 7px;
  border-radius: 999px;
  border: 1px solid var(--border-color);
  background: transparent;
  color: var(--text-muted);
  font-size: 11px;
  cursor: pointer;
}
.inline-pill-btn.on {
  border-color: rgba(124, 58, 237, 0.35);
  background: rgba(124, 58, 237, 0.12);
  color: #7c3aed;
  font-weight: 600;
}
.preview-img {
  margin-top: 8px;
  width: 72px;
  height: 102px;
  object-fit: cover;
  border-radius: 6px;
  border: 1px solid var(--border-color);
}
.preview-img.wide {
  width: 150px;
  height: 84px;
}
</style>
