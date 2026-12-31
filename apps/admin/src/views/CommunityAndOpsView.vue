<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import {
  ArrowRightLeft,
  CheckCircle2,
  Database,
  Download,
  ExternalLink,
  Globe,
  ImagePlus,
  Mail,
  Plus,
  RefreshCw,
  Save,
  Send,
  Smartphone,
  Trash2,
  Upload,
  Zap,
} from 'lucide-vue-next';
import { adminApi, type DataReplaceResult, type GovernanceConfig, type GuestbookItem } from '../api/client';
import {
  activeTab,
  appConfig,
  comments,
  confirmAction,
  friendLinks,
  governance,
  guestbooks,
  isSuperAdmin,
  refreshAll,
  seoTemplates,
  setupStatus,
  siteConfig,
  sitePopup,
  smtpConfig,
  smtpHasPassword,
  toastError,
  toastSuccess,
  videoReports,
} from '../stores/adminStore';
import BaseSwitch from '../components/ui/BaseSwitch.vue';

// --- Feedback ---
const gbReplyMap = reactive<Record<number, string>>({});
async function markReport(id: number, status: string) {
  try {
    await adminApi.resolveReport(id, status, status === 'resolved' ? '已核实修复' : '已忽略');
    toastSuccess('报错工单已更新');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function replyGB(g: GuestbookItem, status: string) {
  try {
    const reply = (gbReplyMap[g.id] ?? g.admin_reply) || '已为您补齐片源，请前往站内搜索观看！';
    await adminApi.replyGuestbook(g.id, reply, status);
    toastSuccess('求片留言已回复');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function removeGB(id: number) {
  try {
    await adminApi.deleteGuestbook(id);
    toastSuccess('留言已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Comments ---
async function approveComment(id: number) {
  try {
    await adminApi.approveComment(id);
    toastSuccess('影评已审核通过并公开展示');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function removeComment(id: number) {
  try {
    await adminApi.deleteComment(id);
    toastSuccess('影评已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- SEO, Backup & V2.0 Data Replace Rescue Tool ---
const seoOpsTab = ref<'seo' | 'replace'>('seo');
const DR_SCHEMA: Record<string, { label: string; fields: { value: string; label: string }[] }> = {
  videos: {
    label: '影片主表 (videos)',
    fields: [
      { value: 'poster_url', label: '竖版海报地址 (poster_url)' },
      { value: 'backdrop_url', label: '横版背景剧照 (backdrop_url)' },
      { value: 'synopsis', label: '剧情简介 (synopsis)' },
      { value: 'title', label: '影片标题 (title)' },
      { value: 'sub_title', label: '副标题/别名 (sub_title)' },
      { value: 'remarks', label: '清晰度/集数备注 (remarks)' },
    ],
  },
  video_episodes: {
    label: '规范化剧集表 (video_episodes)',
    fields: [
      { value: 'play_url', label: '播放地址 URL (play_url)' },
      { value: 'title', label: '剧集标题 (title)' },
    ],
  },
  video_downloads: {
    label: '网盘下载表 (video_downloads)',
    fields: [
      { value: 'download_url', label: '网盘/磁力地址 (download_url)' },
      { value: 'title', label: '资源名称 (title)' },
      { value: 'extract_code', label: '提取码 (extract_code)' },
    ],
  },
  articles: {
    label: '影视资讯表 (articles)',
    fields: [
      { value: 'cover_url', label: '封面图地址 (cover_url)' },
      { value: 'content_html', label: '文章正文 HTML (content_html)' },
      { value: 'summary', label: '文章摘要 (summary)' },
      { value: 'title', label: '文章标题 (title)' },
    ],
  },
};

const DR_PRESETS = [
  { label: '替换海报图床域名', table: 'videos', field: 'poster_url', search: 'https://old-img.example.com', replace: 'https://new-img.example.com' },
  { label: '替换播放地址域名', table: 'video_episodes', field: 'play_url', search: 'https://old-cdn.example.com', replace: 'https://new-cdn.example.com' },
  { label: '替换网盘下载域名', table: 'video_downloads', field: 'download_url', search: 'https://pan.old.com', replace: 'https://pan.quark.cn' },
  { label: '清理简介广告文本', table: 'videos', field: 'synopsis', search: '【某资源站广告】', replace: '' },
  { label: '替换资讯正文内容', table: 'articles', field: 'content_html', search: 'http://old-site.com', replace: 'https://new-site.com' },
];

const drForm = reactive({ table: 'videos', field: 'poster_url', search: '', replace: '' });
const drFields = computed(() => DR_SCHEMA[drForm.table]?.fields ?? []);
const drResult = ref<DataReplaceResult | null>(null);
const drBusy = ref(false);

function onDrTableChange() {
  drForm.field = drFields.value[0]?.value ?? '';
  drResult.value = null;
}

function applyDrPreset(p: (typeof DR_PRESETS)[number]) {
  drForm.table = p.table;
  drForm.field = p.field;
  drForm.search = p.search;
  drForm.replace = p.replace;
  drResult.value = null;
}

async function runDataReplace(dryRun: boolean) {
  if (!drForm.search) return toastError('请输入要查找替换的原文本或旧域名');
  if (!dryRun) {
    const ok = await confirmAction({
      title: '确认执行全库批量替换？',
      message: `即将把 ${drForm.table}.${drForm.field} 中包含「${drForm.search}」的记录替换为「${drForm.replace || '(空字符串/删除)'}」${drResult.value ? `（预览命中 ${drResult.value.matched} 条）` : ''}。建议先导出 JSON 备份，确认执行？`,
      danger: true,
      confirmText: '确认批量替换',
    });
    if (!ok) return;
  }
  drBusy.value = true;
  try {
    const res = await adminApi.dataReplace({ ...drForm, dry_run: dryRun });
    drResult.value = res;
    if (dryRun) {
      toastSuccess(`预览完成：共命中 ${res.matched} 条记录（未修改数据库）`);
    } else {
      toastSuccess(`批量替换完成：共更新 ${res.updated} 条记录，全站热点缓存已自动刷新！`);
    }
  } catch (err) {
    toastError(err);
  } finally {
    drBusy.value = false;
  }
}

async function saveSEO() {
  try {
    await adminApi.saveSEOTemplates({ ...seoTemplates });
    toastSuccess('动态 SEO 变量模板已热生效！');
  } catch (err) {
    toastError(err);
  }
}
async function flushHits() {
  try {
    const r = await adminApi.flushHitsBuffer();
    toastSuccess(`点击量缓冲已刷盘（同步 ${r.flushed_videos} 部影片并校验日/周/月榜）`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function reindexSearch() {
  try {
    const r = await adminApi.reindexSearch();
    toastSuccess(`全文索引重建完成，共索引 ${r.indexed} 部影片`);
  } catch (err) {
    toastError(err);
  }
}
async function purgeHotCache() {
  try {
    const r = await adminApi.purgeCache();
    toastSuccess(`全站热点页面与 ViewModel 缓存已即时失效 (Epoch: ${r.epoch})`);
  } catch (err) {
    toastError(err);
  }
}
async function exportBackup(format: 'json' | 'sqlite') {
  try {
    const name = await adminApi.downloadBackup(format);
    toastSuccess(`备份文件已开始下载：${name}`);
  } catch (err) {
    toastError(err);
  }
}

const restoreInput = ref<HTMLInputElement | null>(null);
const restoring = ref(false);
function triggerRestorePicker() {
  restoreInput.value?.click();
}
async function handleRestoreFile(ev: Event) {
  const input = ev.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  const ok = await confirmAction({
    title: '确认导入 JSON 备份恢复？',
    message: `即将导入备份包「${file.name}」，将按主键增量覆盖/合并分类、影片、剧集、专题、资讯与站点配置（不会覆盖密文密钥），确认继续吗？`,
    confirmText: '开始导入恢复',
  });
  if (!ok) return;
  restoring.value = true;
  try {
    const res = await adminApi.restoreBackup(file);
    const total = Object.values(res.restored || {}).reduce((a, b) => a + b, 0);
    toastSuccess(`JSON 备份导入成功（源版本 ${res.source_version || '-'}，共恢复/合并 ${total} 条记录）`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  } finally {
    restoring.value = false;
  }
}

// --- Operations: Global Site Settings, Mobile App Release, UGC Governance, Site Popup, Links, SMTP & Global Keys ---
const opsTab = ref<'site' | 'app' | 'gov' | 'popup' | 'links' | 'smtp' | 'keys'>('site');
const uploadingSiteImg = ref<'' | 'logo' | 'favicon'>('');
const backupDomainsText = ref('');
watch(
  () => appConfig.backup_domains,
  (list) => {
    backupDomainsText.value = (list ?? []).join('\n');
  },
  { immediate: true, deep: true },
);

async function saveAppCfg() {
  try {
    const domains = backupDomainsText.value
      .split(/[\r\n,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const saved = await adminApi.saveAppConfig({ ...appConfig, backup_domains: domains });
    Object.assign(appConfig, saved);
    toastSuccess('移动端 App 发行配置已保存，下载页 /app 与客户端更新接口即时生效！');
  } catch (err) {
    toastError(err);
  }
}
const testEmailTo = ref('');
const sendingTestMail = ref(false);

async function saveSiteCfg() {
  try {
    const saved = await adminApi.saveSiteConfig({ ...siteConfig });
    Object.assign(siteConfig, saved);
    toastSuccess('全站基础设置已保存，所有 5 套官方主题即时生效！');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function handleSiteImageUpload(kind: 'logo' | 'favicon', e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  uploadingSiteImg.value = kind;
  try {
    const res = await adminApi.uploadImage(file);
    if (kind === 'logo') siteConfig.logo_url = res.url;
    else siteConfig.favicon_url = res.url;
    toastSuccess('图片已上传并自动填入地址');
  } catch (err) {
    toastError(err);
  } finally {
    uploadingSiteImg.value = '';
  }
}

async function saveSMTP() {
  try {
    await adminApi.saveSMTP({ ...smtpConfig });
    smtpConfig.password = '';
    toastSuccess('SMTP 邮件服务器配置已保存生效！');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function sendTestMail() {
  if (!testEmailTo.value.trim()) {
    toastError('请先填写测试收件人邮箱');
    return;
  }
  sendingTestMail.value = true;
  try {
    await adminApi.testSMTP(testEmailTo.value.trim());
    toastSuccess(`测试邮件已成功发送至 ${testEmailTo.value.trim()}`);
  } catch (err) {
    toastError(err);
  } finally {
    sendingTestMail.value = false;
  }
}
const sensitiveWordsText = ref('');
watch(
  () => governance.sensitive_words,
  (list) => {
    sensitiveWordsText.value = (list ?? []).join(', ');
  },
  { immediate: true, deep: true },
);

async function saveGov() {
  try {
    const payload: GovernanceConfig = {
      ...governance,
      sensitive_words: sensitiveWordsText.value.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean),
    };
    await adminApi.saveGovernance(payload);
    toastSuccess('UGC 审核、敏感词库与站点安全治理配置已保存生效！');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function savePopup() {
  try {
    await adminApi.saveSitePopup({ ...sitePopup });
    toastSuccess('首页防失联弹窗公告已保存生效');
  } catch (err) {
    toastError(err);
  }
}

const linkForm = reactive({ name: '', url: '', sort_order: 10 });
async function addLink() {
  try {
    await adminApi.createLink({ ...linkForm, is_enabled: true });
    linkForm.name = '';
    linkForm.url = '';
    toastSuccess('友情链接已添加至全站页脚');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function removeLink(id: number) {
  try {
    await adminApi.deleteLink(id);
    toastSuccess('友链已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

const sysKeys = reactive({ tmdb_api_key: '', epay_api_url: '', epay_pid: '', epay_key: '', stripe_webhook_secret: '' });
async function saveKeys() {
  try {
    const jobs: Promise<unknown>[] = [];
    if (sysKeys.tmdb_api_key.trim()) jobs.push(adminApi.saveSetting('scraper', 'tmdb_api_key', sysKeys.tmdb_api_key.trim(), true));
    if (sysKeys.epay_api_url.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_api_url', sysKeys.epay_api_url.trim(), false));
    if (sysKeys.epay_pid.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_pid', sysKeys.epay_pid.trim(), false));
    if (sysKeys.epay_key.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_key', sysKeys.epay_key.trim(), true));
    if (sysKeys.stripe_webhook_secret.trim()) jobs.push(adminApi.saveSetting('payment', 'stripe_webhook_secret', sysKeys.stripe_webhook_secret.trim(), true));
    await Promise.all(jobs);
    toastSuccess('全局外部服务密钥已持久化生效');
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <!-- 1. Feedback & Guestbook -->
  <section v-if="activeTab === 'feedback'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>播放报错工单与求片留言板</h1>
        <p>及时响应前台访客播放异常反馈，处理求片留言并一键回复“已补片”。</p>
      </div>
    </div>

    <div class="card" style="margin-bottom:18px">
      <div class="card-header"><h3 class="card-title">播放异常报错工单</h3></div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>ID</th><th>影片 / 剧集</th><th>线路</th><th>原因</th><th>补充详情</th><th>状态</th><th style="width:175px">操作</th></tr></thead>
          <tbody>
            <tr v-for="r in videoReports" :key="r.id">
              <td><code>#{{ r.id }}</code></td>
              <td><strong>{{ r.video_title || ('影片 #' + r.video_id) }}</strong> <small>(EP #{{ r.episode_id }})</small></td>
              <td><code>{{ r.source_code || '-' }}</code></td>
              <td><span class="tag amber">{{ r.reason }}</span></td>
              <td>{{ r.detail || '-' }}</td>
              <td><span class="tag" :class="r.status === 'resolved' ? 'green' : 'amber'">{{ r.status }}</span></td>
              <td>
                <div v-if="r.status === 'open'" class="ops">
                  <button type="button" class="btn primary sm" @click="markReport(r.id, 'resolved')">标记修复</button>
                  <button type="button" class="btn secondary sm" @click="markReport(r.id, 'ignored')">忽略</button>
                </div>
              </td>
            </tr>
            <tr v-if="!videoReports.length"><td colspan="7" class="empty-cell">暂无播放报错工单</td></tr>
          </tbody>
        </table>
      </div>
    </div>

    <div class="card">
      <div class="card-header"><h3 class="card-title">求片与建议留言板 (/gbook)</h3></div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>ID</th><th>昵称 / 分类</th><th>留言内容</th><th>站长回复</th><th>状态</th><th style="width:170px">操作</th></tr></thead>
          <tbody>
            <tr v-for="g in guestbooks" :key="g.id">
              <td><code>#{{ g.id }}</code></td>
              <td><strong>{{ g.author_name }}</strong><div><span class="tag blue">{{ g.category === 'request' ? '求片' : '建议' }}</span></div></td>
              <td>{{ g.content }}</td>
              <td><input v-model="gbReplyMap[g.id]" class="cell-input" :placeholder="g.admin_reply || '输入站长回复...'" /></td>
              <td><span class="tag" :class="g.status === 'fulfilled' ? 'green' : 'amber'">{{ g.status }}</span></td>
              <td>
                <div class="ops">
                  <button type="button" class="btn primary sm" @click="replyGB(g, 'fulfilled')">已补片</button>
                  <button type="button" class="btn danger sm icon-only" @click="removeGB(g.id)"><Trash2 :size="12" /></button>
                </div>
              </td>
            </tr>
            <tr v-if="!guestbooks.length"><td colspan="6" class="empty-cell">暂无求片留言</td></tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>

  <!-- 2. Comments Moderation -->
  <section v-else-if="activeTab === 'comments'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>影评与讨论审核</h1>
        <p>开启“先审后发”后，新发表的影评将进入待审核队列，审核通过后前台立即展示。</p>
      </div>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th>ID</th><th>关联影片</th><th>昵称</th><th>评分</th><th>审核状态</th><th>影评内容</th><th style="width:170px">操作</th></tr></thead>
        <tbody>
          <tr v-for="c in comments" :key="c.id">
            <td><code>#{{ c.id }}</code></td>
            <td>{{ c.video_id ? '影片 #' + c.video_id : '站点留言' }}</td>
            <td><strong>{{ c.author_name }}</strong></td>
            <td class="num">{{ c.rating ? c.rating + ' 分' : '-' }}</td>
            <td><span class="tag" :class="c.status === 1 ? 'green' : 'amber'">{{ c.status === 1 ? '已发布' : '待审核' }}</span></td>
            <td>{{ c.content }}</td>
            <td>
              <div class="ops">
                <button v-if="c.status === 0" type="button" class="btn primary sm" @click="approveComment(c.id)">
                  <CheckCircle2 :size="12" /> 审核通过
                </button>
                <button type="button" class="btn danger sm icon-only" @click="removeComment(c.id)"><Trash2 :size="12" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!comments.length"><td colspan="7" class="empty-cell">暂无影评记录</td></tr>
        </tbody>
      </table>
    </div>
  </section>

  <!-- 3. SEO Templates, Backup & V2.0 Data Replace Rescue Tool -->
  <section v-else-if="activeTab === 'seo_ops'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>SEO 变量模板与数据替换急救箱</h1>
        <p>定制全站动态 SEO 元信息、一键刷盘/清缓存/备份恢复，以及图床/播放域名全库批量替换。</p>
      </div>
      <div class="ops">
        <div class="seg-tabs" style="margin:0">
          <button type="button" class="seg-tab" :class="{ active: seoOpsTab === 'seo' }" @click="seoOpsTab = 'seo'">SEO 模板与备份运维</button>
          <button v-if="isSuperAdmin" type="button" class="seg-tab" :class="{ active: seoOpsTab === 'replace' }" @click="seoOpsTab = 'replace'">
            <ArrowRightLeft :size="13" style="margin-right:4px" /> 批量数据替换急救箱
          </button>
        </div>
        <button v-if="seoOpsTab === 'seo'" type="button" class="btn primary" @click="saveSEO"><Save :size="14" /> 保存 SEO 模板</button>
      </div>
    </div>

    <template v-if="seoOpsTab === 'seo'">
      <div class="toolbar">
        <div class="toolbar-group">
          <button type="button" class="btn soft" @click="flushHits"><Zap :size="14" /> 立即刷盘点击量</button>
          <button type="button" class="btn secondary" @click="purgeHotCache"><RefreshCw :size="14" /> 清理全站热点缓存</button>
          <button type="button" class="btn secondary" @click="reindexSearch"><RefreshCw :size="14" /> 重建检索索引</button>
          <button v-if="isSuperAdmin" type="button" class="btn secondary" @click="exportBackup('json')"><Download :size="14" /> 导出 JSON 备份</button>
          <button v-if="isSuperAdmin" type="button" class="btn secondary" :disabled="restoring" @click="triggerRestorePicker"><Upload :size="14" /> {{ restoring ? '恢复中...' : '导入 JSON 恢复' }}</button>
          <input ref="restoreInput" type="file" accept=".json,application/json" style="display:none" @change="handleRestoreFile" />
          <button v-if="isSuperAdmin && setupStatus.db_driver === 'sqlite'" type="button" class="btn secondary" @click="exportBackup('sqlite')"><Database :size="14" /> 导出 SQLite 快照</button>
        </div>
        <div class="toolbar-group">
          <a href="/metrics" target="_blank" class="btn secondary sm">Prometheus /metrics <ExternalLink :size="12" /></a>
          <a href="/manifest.json" target="_blank" class="btn secondary sm">PWA Manifest <ExternalLink :size="12" /></a>
          <a href="/sitemap.xml" target="_blank" class="btn secondary sm">Sitemap <ExternalLink :size="12" /></a>
          <a href="/robots.txt" target="_blank" class="btn secondary sm">robots.txt <ExternalLink :size="12" /></a>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title">页面 SEO 变量模板</h3>
          <span style="font-size:12px;color:var(--text-muted)">支持 <code>{site_name}</code> <code>{title}</code> <code>{remarks}</code> <code>{year}</code> <code>{region}</code> <code>{category}</code> <code>{actors}</code> <code>{episode}</code></span>
        </div>
        <div class="card-body">
          <div class="form-grid">
            <label class="field">首页 Title <input v-model="seoTemplates.home_title" /></label>
            <label class="field">首页 Keywords <input v-model="seoTemplates.home_keywords" /></label>
            <label class="field">首页 Description <input v-model="seoTemplates.home_description" /></label>
            <label class="field">分类片库 Title <input v-model="seoTemplates.category_title" /></label>
            <label class="field">影片详情 Title <input v-model="seoTemplates.detail_title" /></label>
            <label class="field">影片详情 Keywords <input v-model="seoTemplates.detail_keywords" /></label>
            <label class="field">影片详情 Description <input v-model="seoTemplates.detail_description" /></label>
            <label class="field">播放页 Title <input v-model="seoTemplates.play_title" /></label>
            <label class="field">资讯页 Title <input v-model="seoTemplates.news_title" /></label>
            <label class="field">明星页 Title <input v-model="seoTemplates.actor_title" /></label>
          </div>
        </div>
      </div>
    </template>

    <!-- MacCMS-Grade Data Replace Rescue Tool -->
    <div v-else class="card">
      <div class="card-header">
        <h3 class="card-title"><ArrowRightLeft :size="15" /> 全库数据批量替换（图床换域名 / 播放源换域名 / 批量去广告）</h3>
        <span class="tag amber">仅限超级管理员 · 支持预览命中数后再执行</span>
      </div>
      <div class="card-body">
        <div style="margin-bottom:14px">
          <div style="font-size:12px;color:var(--text-muted);margin-bottom:6px">站长高频急救场景（一键填充表与字段）：</div>
          <div class="ops" style="flex-wrap:wrap">
            <button v-for="p in DR_PRESETS" :key="p.label" type="button" class="btn soft sm" @click="applyDrPreset(p)">
              {{ p.label }}
            </button>
          </div>
        </div>

        <div class="form-grid" style="margin-bottom:14px">
          <label class="field">目标数据表
            <select v-model="drForm.table" @change="onDrTableChange">
              <option v-for="(meta, tbl) in DR_SCHEMA" :key="tbl" :value="tbl">{{ meta.label }}</option>
            </select>
          </label>
          <label class="field">目标字段（白名单安全保护）
            <select v-model="drForm.field" @change="drResult = null">
              <option v-for="f in drFields" :key="f.value" :value="f.value">{{ f.label }}</option>
            </select>
          </label>
          <label class="field">查找内容（旧域名或需清理文本）
            <input v-model="drForm.search" placeholder="如：https://old-pic.example.com" @input="drResult = null" />
          </label>
          <label class="field">替换为（留空表示删除该段文本）
            <input v-model="drForm.replace" placeholder="如：https://new-pic.example.com" />
          </label>
        </div>

        <div class="ops">
          <button type="button" class="btn secondary" :disabled="drBusy" @click="runDataReplace(true)">
            1. 预览命中条数（安全不写库）
          </button>
          <button type="button" class="btn danger" :disabled="drBusy" @click="runDataReplace(false)">
            2. 确认执行批量替换
          </button>
        </div>

        <div v-if="drResult" class="batch-bar" style="margin-top:16px;margin-bottom:0">
          <span>
            表 <code>{{ drResult.table }}.{{ drResult.field }}</code>：
            <template v-if="drResult.dry_run">
              预览共命中 <strong class="num">{{ drResult.matched }}</strong> 条记录（尚未修改数据库）。
            </template>
            <template v-else>
              已成功替换更新 <strong class="num">{{ drResult.updated }}</strong> 条记录！
            </template>
          </span>
        </div>
      </div>
    </div>
  </section>

  <!-- 4. Operations: Global Site Settings, UGC Governance, Popup, Links, SMTP & Keys -->
  <section v-else-if="activeTab === 'operations'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>站点基础设置与运营治理中心</h1>
        <p>独立跨主题全站品牌/Logo/备案号/统计代码设置，以及 UGC 审核、弹窗、友链、SMTP 与密钥管理。</p>
      </div>
      <div class="seg-tabs" style="margin:0;flex-wrap:wrap">
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'site' }" @click="opsTab = 'site'">站点基础设置</button>
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'app' }" @click="opsTab = 'app'">移动端 App 发布</button>
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'gov' }" @click="opsTab = 'gov'">UGC 与安全治理</button>
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'popup' }" @click="opsTab = 'popup'">防失联弹窗</button>
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'links' }" @click="opsTab = 'links'">友情链接</button>
        <button v-if="isSuperAdmin" type="button" class="seg-tab" :class="{ active: opsTab === 'smtp' }" @click="opsTab = 'smtp'">SMTP 邮件</button>
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'keys' }" @click="opsTab = 'keys'">全局服务密钥</button>
      </div>
    </div>

    <!-- V2.0 Standalone Cross-Theme Site Settings -->
    <div v-if="opsTab === 'site'" class="card">
      <div class="card-header">
        <h3 class="card-title"><Globe :size="15" /> 站点基础设置（跨主题持久化生效）</h3>
        <button v-if="isSuperAdmin" type="button" class="btn primary sm" @click="saveSiteCfg"><Save :size="13" /> 保存全站设置</button>
      </div>
      <div class="card-body">
        <div class="batch-bar" style="margin-bottom:16px">
          <span>这里的站点名称、Logo、Favicon、ICP 备案号与统计代码将自动注入全部 5 套官方主题，切换主题不会丢失任何站点品牌与统计代码。</span>
        </div>
        <div class="form-grid">
          <label class="field">网站名称 (Site Name)
            <input v-model="siteConfig.site_name" placeholder="如：LumaVOD 影院" />
          </label>
          <label class="field">网站主域名 (Site URL)
            <input v-model="siteConfig.site_url" placeholder="https://lumavod.com" />
          </label>
          <div class="field">
            <span>网站 Logo 图片 URL（留空使用内置矢量图标）</span>
            <div class="inline-row">
              <input v-model="siteConfig.logo_url" placeholder="https://... 或点击上传" style="flex:1" />
              <label class="btn secondary sm" style="cursor:pointer;white-space:nowrap">
                <ImagePlus :size="13" /> {{ uploadingSiteImg === 'logo' ? '上传中' : '上传 Logo' }}
                <input type="file" accept="image/*" style="display:none" @change="handleSiteImageUpload('logo', $event)" />
              </label>
            </div>
            <img v-if="siteConfig.logo_url" :src="siteConfig.logo_url" style="margin-top:8px;height:32px;width:auto;object-fit:contain;border-radius:4px" alt="logo" />
          </div>
          <div class="field">
            <span>浏览器标签图标 Favicon URL</span>
            <div class="inline-row">
              <input v-model="siteConfig.favicon_url" placeholder="/pwa-icon.svg 或上传 .ico/.png" style="flex:1" />
              <label class="btn secondary sm" style="cursor:pointer;white-space:nowrap">
                <ImagePlus :size="13" /> {{ uploadingSiteImg === 'favicon' ? '上传中' : '上传图标' }}
                <input type="file" accept="image/*,.ico" style="display:none" @change="handleSiteImageUpload('favicon', $event)" />
              </label>
            </div>
          </div>
          <label class="field">ICP 备案号（展示在全站页脚）
            <input v-model="siteConfig.icp_no" placeholder="如：京ICP备2026000001号" />
          </label>
          <label class="field">站长联系邮箱 / 商务合作
            <input v-model="siteConfig.contact_email" placeholder="admin@lumavod.com" />
          </label>
        </div>

        <label class="field" style="margin-top:14px">页脚版权声明文案
          <input v-model="siteConfig.footer_copyright" placeholder="© 2026 LumaVOD 影院 · 本站资源均来自互联网" />
        </label>

        <div class="form-grid" style="margin-top:14px">
          <label class="field">自定义 &lt;head&gt; 注入代码（搜索引擎验证 meta / 自定义样式）
            <textarea v-model="siteConfig.head_code" rows="4" style="font-family:var(--font-mono)" placeholder='<meta name="google-site-verification" content="..." />' />
          </label>
          <label class="field">页脚统计代码（51.la / Google Analytics / Umami / 客服 JS）
            <textarea v-model="siteConfig.footer_code" rows="4" style="font-family:var(--font-mono)" placeholder='<script defer src="https://umami.example.com/script.js"></script>' />
          </label>
        </div>
      </div>
    </div>

    <!-- V2.2 Native Mobile App Release & Anti-Blocking Config -->
    <div v-else-if="opsTab === 'app'" class="card">
      <div class="card-header">
        <h3 class="card-title"><Smartphone :size="15" /> 原生 Flutter App 版本发行与防失联配置</h3>
        <div class="ops">
          <a href="/app" target="_blank" class="btn secondary sm">打开 /app 下载页 <ExternalLink :size="12" /></a>
          <button v-if="isSuperAdmin" type="button" class="btn primary sm" @click="saveAppCfg"><Save :size="13" /> 保存 App 配置</button>
        </div>
      </div>
      <div class="card-body">
        <div class="batch-bar" style="margin-bottom:16px">
          <span>支持 Android 原生 Flutter APK 自动检查更新、防失联多域名探测，以及 iOS 免签极速版（<code>/app/ios.mobileconfig</code>）一键安装。</span>
        </div>
        <div class="form-grid">
          <label class="field">App 显示名称
            <input v-model="appConfig.app_name" placeholder="如：光影点播 / LumaVOD" />
          </label>
          <label class="field">当前最新版本号 (latest_version)
            <input v-model="appConfig.latest_version" placeholder="如：2.2.0" />
          </label>
          <label class="field">最低兼容版本（低于此版本强制升级）
            <input v-model="appConfig.min_version" placeholder="如：1.0.0" />
          </label>
          <label class="field">Android APK 直链下载地址
            <input v-model="appConfig.android_download_url" placeholder="https://lumavod.com/media/app/lumavod-v2.2.0.apk" />
          </label>
          <label class="field">iOS 下载地址（留空自动启用内置免签描述文件）
            <input v-model="appConfig.ios_download_url" placeholder="留空默认 /app/ios.mobileconfig" />
          </label>
          <label class="field">App 顶部公告横幅（选填）
            <input v-model="appConfig.announcement" placeholder="如：欢迎使用原生版，画质更清晰！" />
          </label>
        </div>
        <div class="switch-grid" style="margin-top:14px">
          <BaseSwitch v-model="appConfig.force_update" label="开启强制更新（旧版本启动时必须升级）" />
        </div>
        <div class="form-grid" style="margin-top:14px">
          <label class="field">版本更新说明 (Release Notes)
            <textarea v-model="appConfig.release_notes" rows="4" placeholder="1. 原生 ExoPlayer/AVPlayer 硬解播放&#10;2. 支持手势调进度与实时弹幕" />
          </label>
          <label class="field">防失联备用 API 域名列表（每行一个）
            <textarea v-model="backupDomainsText" rows="4" style="font-family:var(--font-mono)" placeholder="https://lumavod.com&#10;https://backup.lumavod.com" />
          </label>
        </div>
      </div>
    </div>

    <div v-else-if="opsTab === 'gov'" class="card">
      <div class="card-header">
        <h3 class="card-title">UGC 审核开关、敏感词库与站点维护模式</h3>
        <button type="button" class="btn primary sm" @click="saveGov"><Save :size="13" /> 保存治理配置</button>
      </div>
      <div class="card-body">
        <div class="switch-grid" style="margin-bottom:18px">
          <BaseSwitch v-model="governance.comment_enabled" label="开启全站影评与弹幕" />
          <BaseSwitch v-model="governance.comment_audit" label="影评先审后发（新评论待审）" />
          <BaseSwitch v-model="governance.comment_require_login" label="评论/弹幕需登录会员" />
          <BaseSwitch v-model="governance.gbook_enabled" label="开启求片留言板" />
          <BaseSwitch v-model="governance.gbook_require_login" label="求片留言需登录" />
          <BaseSwitch v-model="governance.allow_register" label="开放新会员注册" />
          <BaseSwitch v-model="governance.maintenance_mode" label="全站维护模式（前台返回 503）" />
        </div>
        <div class="form-grid">
          <label class="field">全局敏感词库（逗号分隔，自动替换为 ***）
            <input v-model="sensitiveWordsText" placeholder="如：赌博, 违禁词, 推广域名" />
          </label>
          <label class="field">全站维护模式公告文案
            <input v-model="governance.maintenance_notice" />
          </label>
        </div>
      </div>
    </div>

    <div v-else-if="opsTab === 'popup'" class="card">
      <div class="card-header">
        <h3 class="card-title">首页防失联弹窗公告</h3>
        <div class="ops">
          <BaseSwitch v-model="sitePopup.enabled" label="启用弹窗" size="sm" />
          <button type="button" class="btn primary sm" @click="savePopup"><Save :size="13" /> 保存公告</button>
        </div>
      </div>
      <div class="card-body">
        <div class="form-grid cols-3" style="margin-bottom:12px">
          <label class="field">弹窗标题 <input v-model="sitePopup.title" /></label>
          <label class="field">按钮文案 <input v-model="sitePopup.button_text" /></label>
          <label class="field">版本号（变更版本号向所有访客重新弹出） <input v-model="sitePopup.version" /></label>
        </div>
        <label class="field">公告内容（支持 HTML，可放永久回家页 / Telegram 群通知）
          <textarea v-model="sitePopup.content_html" rows="5" />
        </label>
      </div>
    </div>

    <div v-else-if="opsTab === 'links'">
      <form class="toolbar" @submit.prevent="addLink">
        <div class="toolbar-group" style="flex:1">
          <input v-model="linkForm.name" placeholder="友链站点名称" required style="width:180px" />
          <input v-model="linkForm.url" placeholder="https://example.com" required style="flex:1" />
          <input v-model.number="linkForm.sort_order" type="number" placeholder="排序" style="width:90px" />
        </div>
        <button type="submit" class="btn primary"><Plus :size="15" /> 添加友链</button>
      </form>
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>ID</th><th>名称</th><th>链接地址</th><th>排序</th><th style="width:80px">操作</th></tr></thead>
          <tbody>
            <tr v-for="fl in friendLinks" :key="fl.id">
              <td><code>#{{ fl.id }}</code></td>
              <td><strong>{{ fl.name }}</strong></td>
              <td class="mono-truncate">{{ fl.url }}</td>
              <td class="num">{{ fl.sort_order }}</td>
              <td><button type="button" class="btn danger sm icon-only" @click="removeLink(fl.id)"><Trash2 :size="12" /></button></td>
            </tr>
            <tr v-if="!friendLinks.length"><td colspan="5" class="empty-cell">暂无友情链接</td></tr>
          </tbody>
        </table>
      </div>
    </div>

    <div v-else-if="opsTab === 'smtp'" class="card">
      <div class="card-header">
        <h3 class="card-title"><Mail :size="15" /> SMTP 邮件发信服务（注册验证与邮箱找回密码）</h3>
        <button type="button" class="btn primary sm" @click="saveSMTP"><Save :size="13" /> 保存 SMTP 配置</button>
      </div>
      <div class="card-body">
        <div class="switch-grid" style="margin-bottom:16px">
          <BaseSwitch v-model="smtpConfig.enabled" label="启用 SMTP 邮件服务" />
          <BaseSwitch v-model="smtpConfig.use_tls" label="使用 SSL/TLS 加密连接（465 端口推荐）" />
          <BaseSwitch v-model="smtpConfig.require_verify_on_register" label="新会员注册强制邮箱验证码校验" />
        </div>
        <div class="form-grid" style="margin-bottom:18px">
          <label class="field">SMTP 服务器地址 <input v-model="smtpConfig.host" placeholder="如 smtp.qq.com / smtp.gmail.com / smtp.resend.com" /></label>
          <label class="field">SMTP 端口 <input v-model.number="smtpConfig.port" type="number" placeholder="465 或 587" /></label>
          <label class="field">发信账号 (Username) <input v-model="smtpConfig.username" placeholder="noreply@example.com" /></label>
          <label class="field">
            授权码 / 密码 {{ smtpHasPassword ? '（已配置，留空保持不变）' : '' }}
            <input v-model="smtpConfig.password" type="password" :placeholder="smtpHasPassword ? '••••••••（留空不修改）' : '输入 SMTP 密码或授权码'" />
          </label>
          <label class="field">发件人显示名 <input v-model="smtpConfig.from_name" placeholder="OpenVOD 影院" /></label>
          <label class="field">发件邮箱地址 <input v-model="smtpConfig.from_email" placeholder="留空默认使用发信账号" /></label>
        </div>
        <div class="toolbar" style="margin:0">
          <div class="toolbar-group" style="flex:1">
            <input v-model="testEmailTo" type="email" placeholder="输入测试收件邮箱（保存配置后点击发信测试连通性）" style="flex:1" />
          </div>
          <button type="button" class="btn soft" :disabled="sendingTestMail" @click="sendTestMail">
            <Send :size="14" /> {{ sendingTestMail ? '发信中...' : '发送测试邮件' }}
          </button>
        </div>
      </div>
    </div>

    <div v-else class="card">
      <div class="card-header">
        <h3 class="card-title">全局外部服务密钥（TMDB / 易支付 / Stripe Webhook）</h3>
        <button type="button" class="btn primary sm" @click="saveKeys"><Save :size="13" /> 保存密钥</button>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <label class="field">TMDB API Key <input v-model="sysKeys.tmdb_api_key" type="password" placeholder="填入后刮削可留空自动读取" /></label>
          <label class="field">易支付网关地址 <input v-model="sysKeys.epay_api_url" placeholder="https://pay.example.com" /></label>
          <label class="field">易支付商户 PID <input v-model="sysKeys.epay_pid" /></label>
          <label class="field">易支付商户密钥 Key <input v-model="sysKeys.epay_key" type="password" /></label>
          <label class="field">Stripe Webhook Secret <input v-model="sysKeys.stripe_webhook_secret" type="password" placeholder="whsec_..." /></label>
        </div>
      </div>
    </div>
  </section>
</template>
