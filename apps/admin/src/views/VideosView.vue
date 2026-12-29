<script setup lang="ts">
import { reactive, ref } from 'vue';
import {
  ChevronLeft,
  ChevronRight,
  Download,
  Edit3,
  Film,
  Layers,
  Plus,
  Search,
  Sparkles,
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
  refreshAll,
  toastError,
  toastSuccess,
  videoFilterCat,
  videoFilterStatus,
  videoPage,
  videos,
  videoSearch,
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
const videoForm = reactive({
  id: 0,
  category_id: 1,
  title: '',
  slug: '',
  poster_url: '',
  release_year: 2026,
  region: '中国大陆',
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

// Episodes Drawer
const epModalVideo = ref<VideoItem | null>(null);
const epPlayLines = ref<PlayLineGroup[]>([]);
const selectedSourceId = ref<number>(0);
const editableEpisodes = ref<EpisodeItem[]>([]);

// Downloads Drawer
const dlModalVideo = ref<VideoItem | null>(null);
const editableDownloads = ref<VideoDownloadItem[]>([]);

function toggleSelectAll(e: Event) {
  const checked = (e.target as HTMLInputElement).checked;
  selectedVideoIds.value = checked ? videos.value.map((v) => v.id) : [];
}

async function changePage(next: number) {
  videoPage.value = Math.max(1, Math.min(videoTotalPages.value, next));
  await refreshAll();
}

async function runBatch(action: string) {
  if (!selectedVideoIds.value.length) return toastError('请先勾选至少一部影片');
  if (action === 'delete' && !(await confirmAction({ title: '批量删除影片', message: `确认批量删除已勾选的 ${selectedVideoIds.value.length} 部影片？此操作不可撤销。`, danger: true }))) return;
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

function openCreateVideo() {
  videoTab.value = 'basic';
  Object.assign(videoForm, {
    id: 0,
    category_id: categories.value[0]?.id ?? 1,
    title: '',
    slug: '',
    poster_url: '',
    release_year: 2026,
    region: '中国大陆',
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
    slug: v.slug,
    poster_url: v.poster_url,
    release_year: v.release_year || 2026,
    region: v.region,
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

async function saveVideo() {
  try {
    if (videoForm.id === 0) {
      await adminApi.createVideo({ ...videoForm });
      toastSuccess('影片创建成功');
    } else {
      await adminApi.updateVideo(videoForm.id, { ...videoForm });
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
      release_year: updated.release_year,
      rating: updated.rating,
      synopsis: updated.synopsis,
    });
    toastSuccess(`TMDB 刮削成功 (${updated.tmdb_id})，高清海报与简介已自动锁定！`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function removeVideo(id: number) {
  if (!(await confirmAction({ title: '删除影片', message: '确认删除该影片及其关联剧集？', danger: true }))) return;
  try {
    await adminApi.deleteVideo(id);
    toastSuccess('影片已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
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
  try {
    await adminApi.saveVideoEpisodes(epModalVideo.value.id, selectedSourceId.value, editableEpisodes.value);
    toastSuccess('剧集线路已规范化保存');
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
        <p>支持按分类/状态组合检索、勾选批量运维、右侧抽屉精修与规范化剧集/网盘绑定。</p>
      </div>
      <button type="button" class="btn primary" @click="openCreateVideo">
        <Plus :size="15" /> 新建影片
      </button>
    </div>

    <!-- Filter Toolbar -->
    <div class="toolbar">
      <div class="toolbar-group">
        <select v-model.number="videoFilterCat" style="width:150px" @change="videoPage = 1; refreshAll()">
          <option :value="0">全部分类</option>
          <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.parent_id ? '├ ' : '' }}{{ c.name }}</option>
        </select>
        <select v-model="videoFilterStatus" style="width:120px" @change="videoPage = 1; refreshAll()">
          <option value="">全部状态</option>
          <option value="1">已上线</option>
          <option value="0">草稿箱</option>
        </select>
        <div class="inline-row">
          <input v-model="videoSearch" placeholder="搜索片名 / 别名..." style="width:220px" @keyup.enter="videoPage = 1; refreshAll()" />
          <button type="button" class="btn secondary" @click="videoPage = 1; refreshAll()">
            <Search :size="14" /> 检索
          </button>
        </div>
      </div>
      <div class="toolbar-group">
        <span style="font-size:12px;color:var(--text-muted)">第 {{ videoPage }} / {{ videoTotalPages }} 页</span>
      </div>
    </div>

    <!-- Batch Actions Bar -->
    <div v-if="selectedVideoIds.length" class="batch-bar">
      <strong>已勾选 {{ selectedVideoIds.length }} 部：</strong>
      <button type="button" class="btn secondary sm" @click="runBatch('publish')">批量上线</button>
      <button type="button" class="btn secondary sm" @click="runBatch('unpublish')">批量下架</button>
      <button type="button" class="btn secondary sm" @click="runBatch('feature')">设为推荐</button>
      <button type="button" class="btn secondary sm" @click="runBatch('set_vip')">全集设 VIP</button>
      <button type="button" class="btn secondary sm" @click="runBatch('unset_vip')">取消 VIP</button>
      <button type="button" class="btn secondary sm" @click="runBatch('random_hits')">随机点击量</button>
      <select v-model.number="batchCategoryId" style="width:130px;height:28px;padding:2px 8px">
        <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
      </select>
      <button type="button" class="btn secondary sm" @click="runBatch('move_category')">转移分类</button>
      <button type="button" class="btn danger sm" @click="runBatch('delete')">批量删除</button>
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
            <th>状态 / 备注</th>
            <th style="width:268px">操作</th>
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
                <span v-if="v.is_featured" class="tag purple">推荐</span>
                <span v-if="v.points_play" class="tag amber">{{ v.points_play }}积分</span>
              </div>
              <div style="font-size:11.5px;color:var(--text-muted);margin-top:2px">{{ v.slug }}</div>
            </td>
            <td><span class="tag">{{ v.category?.name || ('#' + v.category_id) }}</span></td>
            <td class="num">{{ v.release_year || '-' }} · {{ v.region || '-' }}</td>
            <td class="num">{{ v.hits_day ?? 0 }} / <strong>{{ v.hits_total ?? 0 }}</strong></td>
            <td>
              <span class="tag" :class="v.status === 1 ? 'green' : 'amber'">{{ v.status === 1 ? '已上线' : '草稿' }}</span>
              <span style="margin-left:6px;font-size:12px;color:var(--text-secondary)">{{ v.remarks }}</span>
            </td>
            <td>
              <div class="ops nowrap">
                <button type="button" class="btn secondary sm" @click="openEditVideo(v)"><Edit3 :size="12" /> 编辑</button>
                <button type="button" class="btn soft sm" @click="openEpisodes(v)"><Layers :size="12" /> 剧集</button>
                <button type="button" class="btn secondary sm" @click="openDownloads(v)"><Download :size="12" /> 网盘</button>
                <button type="button" class="btn danger sm icon-only" title="删除" @click="removeVideo(v.id)"><Trash2 :size="13" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!videos.length"><td colspan="8" class="empty-cell">暂无匹配的影片记录，请调整筛选条件或新建影片</td></tr>
        </tbody>
      </table>
      <div class="pager-bar">
        <span class="num">第 {{ videoPage }} / {{ videoTotalPages }} 页 · 共 {{ videoTotal }} 条影片</span>
        <div class="ops">
          <button type="button" class="btn secondary sm" :disabled="videoPage <= 1" @click="changePage(videoPage - 1)"><ChevronLeft :size="14" /> 上一页</button>
          <button type="button" class="btn secondary sm" :disabled="videoPage >= videoTotalPages" @click="changePage(videoPage + 1)">下一页 <ChevronRight :size="14" /></button>
        </div>
      </div>
    </div>

    <!-- Drawer 1: Edit / Create Video -->
    <BaseDrawer
      :open="videoDrawerOpen"
      :title="videoForm.id ? `编辑影片 #${videoForm.id}` : '新建影片'"
      :subtitle="videoForm.id ? '手动保存修改的字段将自动加锁，防止后续采集覆盖' : '填写基础片库信息后可继续绑定剧集与网盘资源'"
      size="md"
      @close="videoDrawerOpen = false"
    >
      <div class="seg-tabs">
        <button type="button" class="seg-tab" :class="{ active: videoTab === 'basic' }" @click="videoTab = 'basic'">基础信息与简介</button>
        <button type="button" class="seg-tab" :class="{ active: videoTab === 'commerce' }" @click="videoTab = 'commerce'">排期与付费点播</button>
        <button v-if="videoForm.id" type="button" class="seg-tab" :class="{ active: videoTab === 'tmdb' }" @click="videoTab = 'tmdb'">TMDB 一键刮削</button>
      </div>

      <template v-if="videoTab === 'basic'">
        <div class="form-grid">
          <label class="field">影片标题 <input v-model="videoForm.title" required /></label>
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
            </select>
          </label>
          <label class="field">上映年份 <input v-model.number="videoForm.release_year" type="number" /></label>
          <label class="field">制片地区 <input v-model="videoForm.region" /></label>
          <label class="field">集数/清晰度备注 <input v-model="videoForm.remarks" placeholder="如：更新至12集 / HD" /></label>
          <label class="field">综合评分 <input v-model.number="videoForm.rating" type="number" step="0.1" /></label>
          <label class="field">片名首字母 (A-Z / #) <input v-model="videoForm.letter" maxlength="1" placeholder="留空自动计算" /></label>
          <label class="field">海报封面 URL <input v-model="videoForm.poster_url" /></label>
        </div>
        <label class="field" style="margin-top:14px">剧情简介 <textarea v-model="videoForm.synopsis" rows="4" /></label>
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

    <!-- Drawer 2: Normalized Episodes Manager -->
    <BaseDrawer
      :open="!!epModalVideo"
      :title="`规范化剧集管理 — ${epModalVideo?.title || ''}`"
      subtitle="按播放线路独立管理剧集，支持外链 M3U8、绑定自有转码媒资、VIP 试看、片头跳过与外挂字幕"
      size="xl"
      @close="epModalVideo = null"
    >
      <div class="toolbar" style="margin-bottom:14px">
        <div class="toolbar-group">
          <select :value="selectedSourceId" style="width:240px" @change="selectEpisodeSource(Number(($event.target as HTMLSelectElement).value))">
            <option v-for="ps in playSources" :key="ps.id" :value="ps.id">{{ ps.name }} ({{ ps.source_type }})</option>
          </select>
          <button type="button" class="btn soft" @click="addEpisodeRow"><Plus :size="14" /> 新增一集</button>
        </div>
        <span class="tag blue num">当前线路 {{ editableEpisodes.length }} 集</span>
      </div>

      <div class="ep-editor-list">
        <div v-for="(ep, idx) in editableEpisodes" :key="idx" class="ep-card">
          <input v-model.number="ep.episode_no" type="number" class="cell-input" style="width:62px" placeholder="集号" />
          <input v-model="ep.title" class="cell-input" style="width:115px" placeholder="集标题" />
          <select v-model="ep.asset_id" class="cell-input" style="width:175px">
            <option :value="null">-- 外链模式 --</option>
            <option v-for="a in mediaAssets.filter((m) => m.transcode_status === 3)" :key="a.id" :value="a.id">
              自有 #{{ a.id }} {{ a.title }}
            </option>
          </select>
          <input v-model="ep.play_url" class="cell-input" style="flex:1;min-width:160px" placeholder="外链 URL（绑自有媒资可留空）" />
          <label class="inline-row" style="font-size:12px;white-space:nowrap"><input v-model="ep.is_vip" type="checkbox" /> VIP</label>
          <input v-model.number="ep.preview_sec" type="number" class="cell-input" style="width:70px" placeholder="试看秒" title="试看秒数" />
          <input v-model.number="ep.intro_end_sec" type="number" class="cell-input" style="width:70px" placeholder="片头秒" title="片头结束秒" />
          <label class="btn secondary xs" style="cursor:pointer">
            <Upload :size="12" /> 字幕
            <input type="file" accept=".vtt,.srt" style="display:none" @change="handleSubtitleUpload(ep.id, $event)" />
          </label>
          <button type="button" class="btn danger xs icon-only" @click="editableEpisodes.splice(idx, 1)"><Trash2 :size="12" /></button>
        </div>
        <div v-if="!editableEpisodes.length" class="empty-cell">当前播放线路暂无剧集，点击「新增一集」添加</div>
      </div>

      <template #footer>
        <button type="button" class="btn secondary" @click="epModalVideo = null">取消</button>
        <button type="button" class="btn primary" @click="saveEpisodes">保存当前线路剧集</button>
      </template>
    </BaseDrawer>

    <!-- Drawer 3: Cloud Downloads Manager -->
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
</style>
