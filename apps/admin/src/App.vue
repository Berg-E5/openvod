<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import {
  adminApi,
  getToken,
  setToken,
  type ActorProfileItem,
  type AdSlotItem,
  type AdminUser,
  type ArticleItem,
  type AuditLogItem,
  type CategoryItem,
  type CollectLogItem,
  type CollectMappingItem,
  type CollectRules,
  type CollectSourceItem,
  type CommentItem,
  type DashboardStats,
  type DuplicateGroupItem,
  type EpisodeItem,
  type FriendLinkItem,
  type GuestbookItem,
  type HealthLogItem,
  type HealthReport,
  type MediaAssetItem,
  type MemberGroupItem,
  type MigrationReport,
  type OrderItem,
  type PlayLineGroup,
  type PlaySourceItem,
  type PluginState,
  type PointLogItem,
  type RedeemCardItem,
  type RemoteCategory,
  type RemotePreviewItem,
  type SearchKeywordItem,
  type SEOTemplates,
  type SetupStatus,
  type SitePopupConfig,
  type StoreAppItem,
  type ThemeManifest,
  type TopicItem,
  type TOTPSetupInfo,
  type TranscodeJobItem,
  type VideoDownloadItem,
  type VideoItem,
  type VideoReportItem,
} from './api/client';

type TabKey = 'dashboard' | 'videos' | 'duplicates' | 'media' | 'categories' | 'topics' | 'actors' | 'articles' | 'collector' | 'sources' | 'store' | 'groups' | 'orders' | 'cards' | 'ads' | 'feedback' | 'seo_ops' | 'operations' | 'insights' | 'themes' | 'plugins' | 'comments' | 'security';

const setupStatus = ref<SetupStatus>({ installed: true, site_name: 'OpenVOD', admin_path: '/panel-openvod', db_driver: 'sqlite' });
const currentUser = ref<AdminUser | null>(null);
const activeTab = ref<TabKey>('dashboard');
const notice = ref('');
const errorMsg = ref('');
const loading = ref(false);

const loginForm = reactive({ identifier: 'admin', password: '', totp_code: '' });
const setupForm = reactive({
  site_name: 'OpenVOD 影院',
  admin_username: 'admin',
  admin_email: 'admin@openvod.local',
  admin_password: '',
  admin_path: '',
  db_driver: 'sqlite',
  db_dsn: './data/openvod.db',
});

const stats = ref<DashboardStats>({
  categories_total: 0,
  videos_total: 0,
  episodes_total: 0,
  media_assets: 0,
  collect_sources: 0,
});
const categories = ref<CategoryItem[]>([]);
const videos = ref<VideoItem[]>([]);
const videoSearch = ref('');
const videoPage = ref(1);
const videoTotal = ref(0);
const videoTotalPages = ref(1);
const videoFilterCat = ref(0);
const videoFilterStatus = ref('');
const playSources = ref<PlaySourceItem[]>([]);
const collectSources = ref<CollectSourceItem[]>([]);
const collectLogs = ref<CollectLogItem[]>([]);
const mediaAssets = ref<MediaAssetItem[]>([]);
const transcodeJobs = ref<TranscodeJobItem[]>([]);
const availableThemes = ref<ThemeManifest[]>([]);
const activeTheme = ref<ThemeManifest | null>(null);
const themeForm = reactive<Record<string, unknown>>({});
const pluginStates = ref<PluginState[]>([]);
const comments = ref<CommentItem[]>([]);
const cards = ref<RedeemCardItem[]>([]);
const adSlots = ref<AdSlotItem[]>([]);
const auditLogs = ref<AuditLogItem[]>([]);
const totpInfo = ref<TOTPSetupInfo | null>(null);
const totpVerifyCode = ref('');
const pwdForm = reactive({ old_password: '', new_password: '' });
const cardGenForm = reactive({ card_type: 'vip_days', value: 30, count: 10, prefix: 'OVOD' });
const sseConnected = ref(false);
let sseAbort: AbortController | null = null;

// V1.1 state: Plugin Store, MacCMS Migrator, TMDB Scraper, Topics, Orders, Dead-Link Health & Searches
const storeApps = ref<StoreAppItem[]>([]);
const topics = ref<TopicItem[]>([]);
const orders = ref<OrderItem[]>([]);
const healthLogs = ref<HealthLogItem[]>([]);
const lastHealthReport = ref<HealthReport | null>(null);
const hotSearches = ref<SearchKeywordItem[]>([]);
const missingSearches = ref<SearchKeywordItem[]>([]);
const tmdbApiKey = ref('');
const topicForm = reactive({ title: '', slug: '', sub_title: '', cover_url: '', description: '', video_ids_csv: '' });
const showMigratorModal = ref(false);
const migratorForm = reactive({
  mysql_dsn: '',
  table_prefix: 'mac_',
  snapshot_json: '',
  dry_run: true,
  migrate_users: false,
  limit: 0,
});
const migratorResult = ref<MigrationReport | null>(null);
const originURL = typeof window !== 'undefined' ? window.location.origin : '';

// V1.2 state: Batch Ops, Downloads, Collector Governance Rules, Articles, Reports, Guestbook, Links & Popup
const selectedVideoIds = ref<number[]>([]);
const batchCategoryId = ref<number>(0);
const dlModalVideo = ref<VideoItem | null>(null);
const editableDownloads = ref<VideoDownloadItem[]>([]);
const collectRulesForm = reactive({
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
const articles = ref<ArticleItem[]>([]);
const articleForm = reactive({ title: '', slug: '', category: '影视资讯', cover_url: '', summary: '', content_html: '', author: '编辑部', related_video_id: 0 });
const videoReports = ref<VideoReportItem[]>([]);
const guestbooks = ref<GuestbookItem[]>([]);
const gbReplyMap = reactive<Record<number, string>>({});
const friendLinks = ref<FriendLinkItem[]>([]);
const linkForm = reactive({ name: '', url: '', sort_order: 10 });
const sitePopup = reactive<SitePopupConfig>({ enabled: false, title: '站点防失联公告', content_html: '', version: 'v1', button_text: '我知道了' });
const sysSettingsForm = reactive({ tmdb_api_key: '', epay_api_url: '', epay_pid: '', epay_key: '', stripe_webhook_secret: '' });

// V1.3 Deep Design State: Duplicate Merge, Live Cherry-Pick Browser, Member Groups, Point Logs, Actors & SEO Templates
const duplicateGroups = ref<DuplicateGroupItem[]>([]);
const browseSource = ref<CollectSourceItem | null>(null);
const browseKeyword = ref('');
const browsePage = ref(1);
const browseItems = ref<RemotePreviewItem[]>([]);
const browseSelectedIds = ref<number[]>([]);
const browseTargetCat = ref(0);
const memberGroups = ref<MemberGroupItem[]>([]);
const pointLogs = ref<PointLogItem[]>([]);
const actorProfiles = ref<ActorProfileItem[]>([]);
const actorForm = reactive({ name: '', english_name: '', letter: '', gender: '', region: '中国', profession: '演员', avatar_url: '', birthday: '', biography: '' });
const scrapeActorName = ref('');
const seoTemplates = reactive<SEOTemplates>({
  home_title: '', home_keywords: '', home_description: '',
  category_title: '', category_keywords: '', category_description: '',
  detail_title: '', detail_keywords: '', detail_description: '',
  play_title: '', play_keywords: '', play_description: '',
  news_title: '', actor_title: '',
});

// Upload state (Phase 2)
const uploadOpts = reactive({
  preset: 'auto_remux',
  encrypt_hls: true,
  generate_sprite: true,
  delete_source_after_transcode: false,
});
const uploadProgress = ref(0);
const uploadStage = ref('');

// Video editor modal
const editingVideo = ref<VideoItem | null>(null);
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

// Episode manager modal
const epModalVideo = ref<VideoItem | null>(null);
const epPlayLines = ref<PlayLineGroup[]>([]);
const selectedSourceId = ref<number>(0);
const editableEpisodes = ref<EpisodeItem[]>([]);

// Create forms
const catForm = reactive({ name: '', slug: '', sort_order: 10 });
const psForm = reactive({ code: '', name: '', source_type: 'external_m3u8', primary_parser: '', fallback_parsers_text: '' });
const csForm = reactive({ name: '', api_url: '', rate_limit_qps: 5, cron_expr: '@hourly' });

// Mapping modal
const mappingSource = ref<CollectSourceItem | null>(null);
const remoteCats = ref<RemoteCategory[]>([]);
const mappingSelections = reactive<Record<string, number>>({});

// Plugin config modal
const configPlugin = ref<PluginState | null>(null);
const pluginConfigText = ref('{}');

function flash(msg: string) {
  notice.value = msg;
  errorMsg.value = '';
  setTimeout(() => {
    if (notice.value === msg) notice.value = '';
  }, 4500);
}

function fail(err: unknown) {
  errorMsg.value = err instanceof Error ? err.message : String(err);
}

async function boot() {
  try {
    setupStatus.value = await adminApi.getSetupStatus();
    if (setupStatus.value.installed && getToken()) {
      currentUser.value = await adminApi.me();
      await refreshAll();
      void connectTranscodeSSE();
    }
  } catch {
    currentUser.value = null;
  }
}

async function handleSetupTestDB() {
  try {
    await adminApi.testDB(setupForm.db_driver, setupForm.db_dsn);
    flash('数据库连接测试成功');
  } catch (err) {
    fail(err);
  }
}

async function handleInstall() {
  try {
    const res = await adminApi.install({ ...setupForm });
    setupStatus.value = res;
    flash(`初始化完成！随机后台路径：${res.admin_path}，请登录`);
  } catch (err) {
    fail(err);
  }
}

async function handleLogin() {
  loading.value = true;
  errorMsg.value = '';
  try {
    const res = await adminApi.login(loginForm.identifier, loginForm.password, loginForm.totp_code);
    setToken(res.access_token);
    currentUser.value = res.user;
    await refreshAll();
    connectTranscodeSSE();
  } catch (err) {
    fail(err);
  } finally {
    loading.value = false;
  }
}

function logout() {
  if (sseAbort) sseAbort.abort();
  setToken('');
  currentUser.value = null;
}

async function connectTranscodeSSE() {
  if (sseAbort) sseAbort.abort();
  const token = getToken();
  if (!token) return;
  sseAbort = new AbortController();
  try {
    const res = await fetch('/api/v1/admin/transcode/events', {
      headers: { Authorization: `Bearer ${token}` },
      signal: sseAbort.signal,
    });
    if (!res.ok || !res.body) return;
    sseConnected.value = true;
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buf = '';
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += decoder.decode(value, { stream: true });
      const parts = buf.split('\n\n');
      buf = parts.pop() || '';
      for (const chunk of parts) {
        const dataLine = chunk.split('\n').find((l) => l.startsWith('data: '));
        if (!dataLine) continue;
        try {
          const ev = JSON.parse(dataLine.slice(6));
          if (ev.job_id) {
            const job = transcodeJobs.value.find((j) => j.id === ev.job_id);
            if (job) {
              job.progress_pct = ev.progress_pct;
              job.status = ev.status;
            }
            if (ev.status === 'completed' || ev.status === 'failed') {
              void refreshAll();
            }
          }
        } catch {}
      }
    }
  } catch {
    sseConnected.value = false;
  }
}

async function refreshAll() {
  try {
    const [d, c, v, ps, cs, cl, ma, tj, th, pl, cmt, cd, ads, aud, st, tp, ord, hl, sa, cr, arts, reps, gbs, fls, pop, mgs, pls, acts, seoT] = await Promise.all([
      adminApi.getDashboard(),
      adminApi.listCategories(),
      adminApi.listVideos(videoSearch.value, videoPage.value, videoFilterCat.value, videoFilterStatus.value),
      adminApi.listPlaySources(),
      adminApi.listCollectSources(),
      adminApi.listCollectLogs(),
      adminApi.listMediaAssets(),
      adminApi.listTranscodeJobs(),
      adminApi.getThemes(),
      adminApi.listPlugins(),
      adminApi.listComments(),
      adminApi.listCards(),
      adminApi.listAds(),
      adminApi.listAuditLogs(),
      adminApi.listStorePlugins(),
      adminApi.listTopics(),
      adminApi.listOrders(),
      adminApi.listHealthLogs(),
      adminApi.getSearchAnalytics(),
      adminApi.getCollectRules(),
      adminApi.listArticles(),
      adminApi.listReports(),
      adminApi.listGuestbook(),
      adminApi.listLinks(),
      adminApi.getSitePopup(),
      adminApi.listMemberGroups(),
      adminApi.listPointLogs(),
      adminApi.listActors(),
      adminApi.getSEOTemplates(),
    ]);
    stats.value = d;
    categories.value = c.items ?? [];
    videos.value = v.items ?? [];
    videoTotal.value = v.pagination?.total ?? videos.value.length;
    videoTotalPages.value = Math.max(1, v.pagination?.total_pages ?? 1);
    playSources.value = ps.items ?? [];
    collectSources.value = cs.items ?? [];
    collectLogs.value = cl.items ?? [];
    mediaAssets.value = ma.items ?? [];
    transcodeJobs.value = tj.items ?? [];
    availableThemes.value = th.available ?? [];
    activeTheme.value = th.active ?? null;
    Object.keys(themeForm).forEach((k) => delete themeForm[k]);
    Object.assign(themeForm, th.active_settings ?? {});
    pluginStates.value = pl.items ?? [];
    comments.value = cmt.items ?? [];
    cards.value = cd.items ?? [];
    adSlots.value = ads.items ?? [];
    auditLogs.value = aud.items ?? [];
    storeApps.value = st.items ?? [];
    topics.value = tp.items ?? [];
    orders.value = ord.items ?? [];
    healthLogs.value = hl.items ?? [];
    hotSearches.value = sa.hot ?? [];
    missingSearches.value = sa.missing ?? [];
    collectRulesForm.filter_keywords_text = (cr.filter_keywords ?? []).join(', ');
    collectRulesForm.replace_rules_text = (cr.replace_rules ?? []).join('\n');
    collectRulesForm.update_fields = cr.update_fields ?? ['episodes', 'remarks', 'downloads'];
    collectRulesForm.min_year = cr.min_year ?? 0;
    collectRulesForm.random_hits_min = cr.random_hits_min ?? 0;
    collectRulesForm.random_hits_max = cr.random_hits_max ?? 0;
    collectRulesForm.default_status = cr.default_status ?? 1;
    collectRulesForm.sync_downloads = cr.sync_downloads ?? true;
    collectRulesForm.push_secret = cr.push_secret ?? '';
    articles.value = arts.items ?? [];
    videoReports.value = reps.items ?? [];
    guestbooks.value = gbs.items ?? [];
    friendLinks.value = fls.items ?? [];
    Object.assign(sitePopup, pop);
    memberGroups.value = mgs.items ?? [];
    pointLogs.value = pls.items ?? [];
    actorProfiles.value = acts.items ?? [];
    Object.assign(seoTemplates, seoT);
    if (!batchCategoryId.value && categories.value.length) batchCategoryId.value = categories.value[0].id;
    if (!browseTargetCat.value && categories.value.length) browseTargetCat.value = categories.value[0].id;
  } catch (err) {
    fail(err);
  }
}

// --- V1.3 Deep Design Actions ---
async function changeVideoPage(nextPage: number) {
  videoPage.value = Math.max(1, Math.min(videoTotalPages.value, nextPage));
  await refreshAll();
}

async function scanDuplicates() {
  try {
    const res = await adminApi.findDuplicateVideos();
    duplicateGroups.value = res.items ?? [];
    flash(duplicateGroups.value.length ? `扫描发现 ${duplicateGroups.value.length} 组重名影片` : '太棒了，当前片库未发现重名重复影片');
  } catch (err) {
    fail(err);
  }
}

async function mergeDupGroup(grp: DuplicateGroupItem, keepId: number) {
  const dropIds = grp.items.filter((i) => i.id !== keepId).map((i) => i.id);
  if (!dropIds.length) return;
  try {
    const rep = await adminApi.mergeDuplicateVideos(keepId, dropIds);
    flash(`已无损合并 ${rep.merged_videos} 部重复影片，迁移 ${rep.moved_episodes} 条剧集至 #${rep.keep_id}`);
    await scanDuplicates();
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function openBrowseSource(src: CollectSourceItem) {
  browseSource.value = src;
  browseKeyword.value = '';
  browsePage.value = 1;
  browseSelectedIds.value = [];
  await searchBrowseSource();
}

async function searchBrowseSource() {
  if (!browseSource.value) return;
  try {
    const res = await adminApi.browseRemoteSource(browseSource.value.id, browseKeyword.value, browsePage.value);
    browseItems.value = res.items ?? [];
  } catch (err) {
    fail(err);
  }
}

async function cherryPickSelected() {
  if (!browseSource.value || !browseSelectedIds.value.length) {
    fail('请勾选至少一部影片');
    return;
  }
  try {
    const rep = await adminApi.cherryPickSource(browseSource.value.id, browseSelectedIds.value, browseTargetCat.value);
    flash(`精准补片完成：新增 ${rep.created} 部，更新 ${rep.updated} 部，跳过 ${rep.skipped} 部`);
    browseSelectedIds.value = [];
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function autoMapCurrentSource() {
  if (!mappingSource.value) return;
  try {
    const res = await adminApi.autoMapSource(mappingSource.value.id);
    for (const m of res.mappings ?? []) {
      mappingSelections[m.remote_type_id] = m.local_category_id;
    }
    flash(`智能一键匹配并保存了 ${res.mapped_count} 条分类规则！`);
  } catch (err) {
    fail(err);
  }
}

async function saveMemberGroup(g: MemberGroupItem) {
  try {
    await adminApi.updateMemberGroup(g.id, { ...g });
    flash(`会员组「${g.name}」权限配置已保存`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function saveActorProfile() {
  try {
    await adminApi.upsertActor({ ...actorForm });
    actorForm.name = '';
    actorForm.english_name = '';
    actorForm.avatar_url = '';
    actorForm.biography = '';
    flash('明星档案已保存');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeActorProfile(id: number) {
  try {
    await adminApi.deleteActor(id);
    flash('明星档案已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function scrapeActorFromTMDB() {
  if (!scrapeActorName.value.trim()) {
    fail('请输入要刮削的明星姓名');
    return;
  }
  try {
    const saved = await adminApi.scrapeActorTMDB(scrapeActorName.value.trim(), tmdbApiKey.value);
    scrapeActorName.value = '';
    flash(`TMDB 明星刮削成功：${saved.name}（${saved.region || '已入库'}）`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function saveSEOTemplatesConfig() {
  try {
    await adminApi.saveSEOTemplates({ ...seoTemplates });
    flash('动态 SEO 变量模板已保存，全站前台已实时生效！');
  } catch (err) {
    fail(err);
  }
}

async function runFlushHits() {
  try {
    const r = await adminApi.flushHitsBuffer();
    flash(`点击量缓冲已立即刷盘（同步 ${r.flushed_videos} 部影片，同时完成日/周/月榜周期校验）`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function runReindexSearch() {
  try {
    const r = await adminApi.reindexSearch();
    flash(`全文检索索引重建完成，共索引 ${r.indexed} 部影片`);
  } catch (err) {
    fail(err);
  }
}

// --- V1.2 MacCMS Parity Actions ---
function toggleSelectAllVideos(e: Event) {
  const checked = (e.target as HTMLInputElement).checked;
  selectedVideoIds.value = checked ? videos.value.map((v) => v.id) : [];
}

async function runBatchVideos(action: string) {
  if (!selectedVideoIds.value.length) {
    fail('请先勾选至少一部影片');
    return;
  }
  if (action === 'delete' && !confirm(`确认批量删除已勾选的 ${selectedVideoIds.value.length} 部影片？`)) return;
  try {
    const payload: Record<string, unknown> = { ids: selectedVideoIds.value, action };
    if (action === 'move_category') payload.category_id = batchCategoryId.value;
    if (action === 'set_vip') payload.preview_sec = 300;
    if (action === 'random_hits') { payload.hits_min = 200; payload.hits_max = 3000; }
    const res = await adminApi.batchVideos(payload);
    selectedVideoIds.value = [];
    flash(`批量操作 (${action}) 成功，共影响 ${res.affected} 条记录`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function openDownloads(v: VideoItem) {
  dlModalVideo.value = v;
  try {
    const res = await adminApi.listVideoDownloads(v.id);
    editableDownloads.value = (res.items ?? []).map((x) => ({ ...x }));
  } catch (err) {
    fail(err);
  }
}

function addDownloadRow() {
  editableDownloads.value.push({ provider: 'quark', title: '4K 原盘资源', download_url: '', extract_code: '', file_size: '' });
}

async function saveDownloads() {
  if (!dlModalVideo.value) return;
  try {
    await adminApi.saveVideoDownloads(dlModalVideo.value.id, editableDownloads.value);
    flash('网盘 / 磁力下载资源已保存');
    dlModalVideo.value = null;
  } catch (err) {
    fail(err);
  }
}

async function saveCollectRulesConfig() {
  try {
    const rules: CollectRules = {
      filter_keywords: collectRulesForm.filter_keywords_text.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean),
      replace_rules: collectRulesForm.replace_rules_text.split('\n').map((s) => s.trim()).filter(Boolean),
      update_fields: [...collectRulesForm.update_fields],
      min_year: collectRulesForm.min_year,
      random_hits_min: collectRulesForm.random_hits_min,
      random_hits_max: collectRulesForm.random_hits_max,
      default_status: collectRulesForm.default_status,
      sync_downloads: collectRulesForm.sync_downloads,
      push_secret: collectRulesForm.push_secret.trim(),
    };
    await adminApi.saveCollectRules(rules);
    flash('采集过滤/净化/二次更新规则与火车头推送配置已保存生效！');
  } catch (err) {
    fail(err);
  }
}

async function resumeCollectFromPage(src: CollectSourceItem) {
  const defaultPage = src.last_cursor || '1';
  const input = prompt(`输入「${src.name}」断点续采起始页码（上次中断页：${defaultPage}）：`, defaultPage);
  if (!input) return;
  const page = Math.max(1, Number(input) || 1);
  try {
    await adminApi.runCollect(src.id, 0, page);
    flash(`已从第 ${page} 页启动断点续采任务`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function addArticle() {
  try {
    await adminApi.createArticle({
      title: articleForm.title,
      slug: articleForm.slug,
      category: articleForm.category,
      cover_url: articleForm.cover_url,
      summary: articleForm.summary,
      content_html: articleForm.content_html,
      author: articleForm.author,
      related_video_id: articleForm.related_video_id > 0 ? articleForm.related_video_id : null,
      status: 1,
    });
    articleForm.title = '';
    articleForm.slug = '';
    articleForm.cover_url = '';
    articleForm.summary = '';
    articleForm.content_html = '';
    articleForm.related_video_id = 0;
    flash('影视资讯文章已发布（已自动纳入 Sitemap）');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeArticle(id: number) {
  try {
    await adminApi.deleteArticle(id);
    flash('文章已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function markReport(id: number, status: string) {
  try {
    await adminApi.resolveReport(id, status, status === 'resolved' ? '已核实修复' : '已忽略');
    flash('报错工单状态已更新');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function submitGuestbookReply(g: GuestbookItem, status: string) {
  try {
    const reply = (gbReplyMap[g.id] ?? g.admin_reply) || (status === 'fulfilled' ? '已为您补齐片源，请前往站内搜索观看！' : '感谢反馈！');
    await adminApi.replyGuestbook(g.id, reply, status);
    flash('求片留言已回复');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeGuestbook(id: number) {
  try {
    await adminApi.deleteGuestbook(id);
    flash('留言已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function addFriendLink() {
  try {
    await adminApi.createLink({ ...linkForm, is_enabled: true });
    linkForm.name = '';
    linkForm.url = '';
    flash('友情链接已添加并渲染至全站页脚');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeFriendLink(id: number) {
  try {
    await adminApi.deleteLink(id);
    flash('友链已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function saveSitePopupConfig() {
  try {
    await adminApi.saveSitePopup({ ...sitePopup });
    flash('首页防失联弹窗公告已保存生效');
  } catch (err) {
    fail(err);
  }
}

async function saveGlobalServiceKeys() {
  try {
    const jobs: Promise<unknown>[] = [];
    if (sysSettingsForm.tmdb_api_key.trim()) jobs.push(adminApi.saveSetting('scraper', 'tmdb_api_key', sysSettingsForm.tmdb_api_key.trim(), true));
    if (sysSettingsForm.epay_api_url.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_api_url', sysSettingsForm.epay_api_url.trim(), false));
    if (sysSettingsForm.epay_pid.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_pid', sysSettingsForm.epay_pid.trim(), false));
    if (sysSettingsForm.epay_key.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_key', sysSettingsForm.epay_key.trim(), true));
    if (sysSettingsForm.stripe_webhook_secret.trim()) jobs.push(adminApi.saveSetting('payment', 'stripe_webhook_secret', sysSettingsForm.stripe_webhook_secret.trim(), true));
    await Promise.all(jobs);
    flash('TMDB / 支付网关配置已持久化生效');
  } catch (err) {
    fail(err);
  }
}

// --- V1.1 Actions: Plugin Store, MacCMS Migrator, TMDB Scrape, Topics, Orders, Health Probe ---
async function installFromStore(app: StoreAppItem) {
  try {
    await adminApi.installStorePlugin(app.id);
    flash(`插件「${app.name}」安装并激活成功！`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function uninstallPluginById(id: string) {
  if (!confirm(`确认卸载插件 ${id}？`)) return;
  try {
    await adminApi.uninstallPlugin(id);
    flash(`插件 ${id} 已卸载`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function runMacCMSMigration() {
  try {
    migratorResult.value = null;
    const res = await adminApi.callPluginAdmin<MigrationReport>('maccms-v10-migrator', '/run', { ...migratorForm });
    migratorResult.value = res;
    flash(res.dry_run ? 'MacCMS 演练预览完成（未写入库）' : `迁移完成：新增 ${res.videos_created} 部影片 / ${res.episodes_imported} 条剧集`);
    if (!res.dry_run) await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function scrapeVideoFromTMDB() {
  if (!videoForm.id) {
    fail('请先保存影片后再执行 TMDB 一键刮削');
    return;
  }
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
    flash(`TMDB 刮削成功 (${updated.tmdb_id})，高清海报与简介已自动锁定防覆盖！`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function addTopic() {
  try {
    const created = await adminApi.createTopic({
      title: topicForm.title,
      slug: topicForm.slug,
      sub_title: topicForm.sub_title,
      cover_url: topicForm.cover_url,
      description: topicForm.description,
      is_visible: true,
    });
    const ids = topicForm.video_ids_csv
      .split(',')
      .map((s) => Number(s.trim()))
      .filter((n) => n > 0);
    if (ids.length) {
      await adminApi.setTopicVideos(created.id, ids);
    }
    topicForm.title = '';
    topicForm.slug = '';
    topicForm.sub_title = '';
    topicForm.cover_url = '';
    topicForm.description = '';
    topicForm.video_ids_csv = '';
    flash('专题影单已创建');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeTopic(id: number) {
  try {
    await adminApi.deleteTopic(id);
    flash('专题已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function runHealthCheckNow() {
  try {
    lastHealthReport.value = await adminApi.runHealthProbe(40);
    flash(`死链巡检完成：检测 ${lastHealthReport.value.checked_total} 条，存活 ${lastHealthReport.value.alive_total}，失效 ${lastHealthReport.value.dead_total}`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function confirmOrderPaid(orderNo: string) {
  try {
    await adminApi.markOrderPaid(orderNo);
    flash(`订单 ${orderNo} 已手动确认收款并发放权益`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

function copyText(text: string) {
  navigator.clipboard?.writeText(text);
  flash(`已复制到剪贴板：${text}`);
}

async function generateCards() {
  try {
    const res = await adminApi.generateCards({ ...cardGenForm });
    flash(`已生成 ${res.items.length} 张卡密`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function deleteCard(id: number) {
  try {
    await adminApi.deleteCard(id);
    flash('卡密已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function saveAd(slot: AdSlotItem) {
  try {
    await adminApi.saveAdSlot(slot.slot_key, { name: slot.name, html_code: slot.html_code, is_enabled: slot.is_enabled });
    flash(`广告位 ${slot.name} 已保存`);
  } catch (err) {
    fail(err);
  }
}

async function load2FASetup() {
  try {
    totpInfo.value = await adminApi.setup2FA();
  } catch (err) {
    fail(err);
  }
}

async function enable2FA() {
  try {
    await adminApi.enable2FA(totpVerifyCode.value);
    totpVerifyCode.value = '';
    flash('2FA 双因素认证已开启');
    await load2FASetup();
  } catch (err) {
    fail(err);
  }
}

async function disable2FA() {
  try {
    await adminApi.disable2FA(totpVerifyCode.value);
    totpVerifyCode.value = '';
    flash('2FA 已关闭');
    await load2FASetup();
  } catch (err) {
    fail(err);
  }
}

async function handleChangePassword() {
  try {
    await adminApi.changePassword(pwdForm.old_password, pwdForm.new_password);
    pwdForm.old_password = '';
    pwdForm.new_password = '';
    flash('管理员密码修改成功');
  } catch (err) {
    fail(err);
  }
}

async function handleSubtitleUpload(epId: number | undefined, e: Event) {
  if (!epId) {
    fail('请先保存剧集后再上传外挂字幕');
    return;
  }
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  try {
    const track = await adminApi.uploadSubtitle(epId, file);
    flash(`字幕上传成功（已自动转 WebVTT）：${track.label}`);
  } catch (err) {
    fail(err);
  }
}

// --- Phase 2: Chunked Video Upload with Browser SHA-256 Instant-Upload ---
async function sha256File(file: File): Promise<string> {
  const buf = await file.arrayBuffer();
  const digest = await crypto.subtle.digest('SHA-256', buf);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

async function handleVideoFileUpload(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';

  try {
    uploadStage.value = '正在计算 SHA-256 指纹（秒传校验）...';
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
      flash(`命中 SHA-256 秒传！已复用媒资 #${init.asset.id}`);
      await refreshAll();
      return;
    }

    if (init.mode === 's3_direct' && init.upload_url && init.upload_id) {
      uploadStage.value = '正在直传至对象存储 S3/R2...';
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
      uploadStage.value = '校验完整性并提交 FFmpeg 转码任务...';
      await adminApi.completeUpload(init.upload_id, totalChunks);
    }

    uploadProgress.value = 100;
    uploadStage.value = '';
    flash('上传完成！FFmpeg 转码 Worker 已开始切片处理');
    await refreshAll();
  } catch (err) {
    uploadStage.value = '';
    uploadProgress.value = 0;
    fail(err);
  }
}

async function retranscode(asset: MediaAssetItem) {
  try {
    await adminApi.retranscodeAsset(asset.id, uploadOpts.preset, uploadOpts.encrypt_hls, uploadOpts.generate_sprite);
    flash(`媒资 #${asset.id} 已重新加入转码队列`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function deleteAsset(id: number) {
  if (!confirm('确认删除该自有媒资及其切片文件？')) return;
  try {
    await adminApi.deleteMediaAsset(id);
    flash('媒资已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

function assetStatusLabel(code: number): string {
  return ['上传中', '排队中', '转码中', '就绪可播', '失败'][code] || '未知';
}

// --- Video & Episodes CRUD ---
function openCreateVideo() {
  editingVideo.value = { id: 0 } as VideoItem;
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
}

function openEditVideo(v: VideoItem) {
  editingVideo.value = v;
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
}

async function saveVideo() {
  try {
    if (videoForm.id === 0) {
      await adminApi.createVideo({ ...videoForm });
      flash('已创建影片');
    } else {
      await adminApi.updateVideo(videoForm.id, { ...videoForm });
      flash('已保存影片（手动修改字段已加锁防采集覆盖）');
    }
    editingVideo.value = null;
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeVideo(id: number) {
  if (!confirm('确认删除该影片？')) return;
  try {
    await adminApi.deleteVideo(id);
    flash('影片已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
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
    fail(err);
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

async function saveEpisodes() {
  if (!epModalVideo.value || !selectedSourceId.value) return;
  try {
    await adminApi.saveVideoEpisodes(epModalVideo.value.id, selectedSourceId.value, editableEpisodes.value);
    flash('剧集已规范化保存');
    epModalVideo.value = null;
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

// --- Categories / PlaySources / Collector ---
async function addCategory() {
  try {
    await adminApi.createCategory({ ...catForm, is_visible: true });
    catForm.name = '';
    catForm.slug = '';
    flash('分类已创建');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeCategory(id: number) {
  try {
    await adminApi.deleteCategory(id);
    flash('分类已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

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
    flash('播放线路已新增（支持多解析自动切换）');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removePlaySource(id: number) {
  try {
    await adminApi.deletePlaySource(id);
    flash('播放线路已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function addCollectSource() {
  try {
    await adminApi.createCollectSource({ ...csForm, protocol: 'maccms_json', is_enabled: true });
    csForm.name = '';
    csForm.api_url = '';
    flash('MacCMS 采集源已添加');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeCollectSource(id: number) {
  try {
    await adminApi.deleteCollectSource(id);
    flash('采集源已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function openMappingModal(src: CollectSourceItem) {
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
    fail(err);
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
    flash(`已保存 ${payload.length} 条分类映射规则`);
    mappingSource.value = null;
  } catch (err) {
    fail(err);
  }
}

async function triggerCollect(srcId: number, hours: number) {
  try {
    await adminApi.runCollect(srcId, hours);
    flash(`已启动异步采集任务（窗口：${hours === 0 ? '全量' : hours + '小时'}）`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function cancelCollectJob(logId: number) {
  try {
    await adminApi.cancelCollect(logId);
    flash('已发送取消信号');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

// --- Phase 3: Theme ZIP Upload, Plugin Toggle/Config, Comments ---
async function handleThemeZipUpload(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  try {
    const m = await adminApi.uploadThemeZip(file);
    flash(`主题 ${m.name} (${m.id}) 上传安装成功！`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function activateTheme(id: string) {
  try {
    await adminApi.activateTheme(id);
    flash(`主题 ${id} 已热切换生效`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function saveThemeConfig() {
  if (!activeTheme.value) return;
  try {
    await adminApi.saveThemeSettings(activeTheme.value.id, { ...themeForm });
    flash('主题可视化配置已保存并即时同步至 SSR 前台');
  } catch (err) {
    fail(err);
  }
}

async function handlePluginZipUpload(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  try {
    const m = await adminApi.uploadPluginZip(file);
    flash(`Goja 插件 ${m.name} (${m.id}) 安装并已激活！`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function togglePlugin(p: PluginState) {
  try {
    await adminApi.togglePlugin(p.manifest.id, !p.is_enabled);
    flash(`插件 ${p.manifest.id} 已${!p.is_enabled ? '启用' : '停用'}`);
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

function openPluginConfig(p: PluginState) {
  configPlugin.value = p;
  pluginConfigText.value = JSON.stringify(p.config_values ?? {}, null, 2);
}

async function savePluginConfig() {
  if (!configPlugin.value) return;
  try {
    const parsed = JSON.parse(pluginConfigText.value);
    await adminApi.updatePluginConfig(configPlugin.value.manifest.id, parsed);
    flash('插件配置已保存并热重载');
    configPlugin.value = null;
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

async function removeComment(id: number) {
  try {
    await adminApi.deleteComment(id);
    flash('评论已删除');
    await refreshAll();
  } catch (err) {
    fail(err);
  }
}

onMounted(boot);
</script>

<template>
  <!-- 1. Setup Wizard -->
  <div v-if="!setupStatus.installed" class="auth-screen">
    <div class="auth-card wide">
      <h1>OpenVOD 安装向导</h1>
      <p class="sub">2 分钟完成数据库初始化与随机后台路径生成</p>
      <div v-if="errorMsg" class="alert err">{{ errorMsg }}</div>
      <div v-if="notice" class="alert ok">{{ notice }}</div>
      <div class="form-grid">
        <label>站点名称 <input v-model="setupForm.site_name" /></label>
        <label>自定义后台路径（留空自动生成随机路径） <input v-model="setupForm.admin_path" placeholder="/panel-xxxx" /></label>
        <label>管理员账号 <input v-model="setupForm.admin_username" /></label>
        <label>管理员密码（至少6位） <input v-model="setupForm.admin_password" type="password" /></label>
        <label>数据库类型
          <select v-model="setupForm.db_driver">
            <option value="postgres">PostgreSQL 16 (推荐)</option>
            <option value="mysql">MySQL 8.0</option>
            <option value="sqlite">SQLite 3 (单机极简)</option>
          </select>
        </label>
        <label>DSN 连接串 <input v-model="setupForm.db_dsn" /></label>
      </div>
      <div class="actions">
        <button class="btn ghost" @click="handleSetupTestDB">测试数据库连接</button>
        <button class="btn primary" @click="handleInstall">立即完成安装</button>
      </div>
    </div>
  </div>

  <!-- 2. Login Gate -->
  <div v-else-if="!currentUser" class="auth-screen">
    <form class="auth-card" @submit.prevent="handleLogin">
      <h1>OpenVOD <span>Admin</span></h1>
      <p class="sub">默认开发账号：<code>admin</code> / <code>openvod123</code></p>
      <div v-if="errorMsg" class="alert err">{{ errorMsg }}</div>
      <div v-if="notice" class="alert ok">{{ notice }}</div>
      <label>用户名或邮箱 <input v-model="loginForm.identifier" required /></label>
      <label>密码 <input v-model="loginForm.password" type="password" required placeholder="输入密码" /></label>
      <label>2FA 验证码（开启 2FA 时填写） <input v-model="loginForm.totp_code" placeholder="6 位动态码（未开启留空）" /></label>
      <button class="btn primary full" type="submit" :disabled="loading">{{ loading ? '登录中...' : '登录控制台' }}</button>
    </form>
  </div>

  <!-- 3. Main Admin Console -->
  <div v-else class="layout">
    <aside class="sidebar">
      <div class="logo">OpenVOD <span>CMS v1.3</span></div>
      <nav class="menu">
        <div class="menu-group">仪表盘</div>
        <button :class="{ active: activeTab === 'dashboard' }" @click="activeTab = 'dashboard'">概览看板</button>

        <div class="menu-group">内容片库</div>
        <button :class="{ active: activeTab === 'videos' }" @click="activeTab = 'videos'">影片与剧集</button>
        <button :class="{ active: activeTab === 'categories' }" @click="activeTab = 'categories'">分类管理</button>
        <button :class="{ active: activeTab === 'topics' }" @click="activeTab = 'topics'">专题影单</button>
        <button :class="{ active: activeTab === 'actors' }" @click="activeTab = 'actors'">明星档案库</button>
        <button :class="{ active: activeTab === 'articles' }" @click="activeTab = 'articles'">影视资讯</button>

        <div class="menu-group">片源与媒资</div>
        <button :class="{ active: activeTab === 'collector' }" @click="activeTab = 'collector'">采集与精准补片</button>
        <button :class="{ active: activeTab === 'duplicates' }" @click="activeTab = 'duplicates'; scanDuplicates()">重名查重合并</button>
        <button :class="{ active: activeTab === 'sources' }" @click="activeTab = 'sources'">播放线路与解析</button>
        <button :class="{ active: activeTab === 'media' }" @click="activeTab = 'media'">自有上传与转码</button>
        <button :class="{ active: activeTab === 'insights' }" @click="activeTab = 'insights'">死链巡检与热搜</button>

        <div class="menu-group">商业与会员</div>
        <button :class="{ active: activeTab === 'groups' }" @click="activeTab = 'groups'">会员组与积分</button>
        <button :class="{ active: activeTab === 'orders' }" @click="activeTab = 'orders'">在线订单与财务</button>
        <button :class="{ active: activeTab === 'cards' }" @click="activeTab = 'cards'">VIP 卡密</button>
        <button :class="{ active: activeTab === 'ads' }" @click="activeTab = 'ads'">广告位管理</button>

        <div class="menu-group">互动与 SEO</div>
        <button :class="{ active: activeTab === 'feedback' }" @click="activeTab = 'feedback'">报错工单与求片</button>
        <button :class="{ active: activeTab === 'comments' }" @click="activeTab = 'comments'">影评审核</button>
        <button :class="{ active: activeTab === 'seo_ops' }" @click="activeTab = 'seo_ops'">SEO 模板与维护</button>
        <button :class="{ active: activeTab === 'operations' }" @click="activeTab = 'operations'">友链弹窗与密钥</button>

        <div class="menu-group">生态与安全</div>
        <button :class="{ active: activeTab === 'store' }" @click="activeTab = 'store'">官方应用商店</button>
        <button :class="{ active: activeTab === 'plugins' }" @click="activeTab = 'plugins'">Goja 插件沙箱</button>
        <button :class="{ active: activeTab === 'themes' }" @click="activeTab = 'themes'">主题与热切换</button>
        <button :class="{ active: activeTab === 'security' }" @click="activeTab = 'security'; load2FASetup()">安全 2FA 与审计</button>
      </nav>
      <div class="user-box">
        <div>
          <strong>{{ currentUser.username }}</strong>
          <small>{{ currentUser.role }}</small>
        </div>
        <button class="btn ghost sm" @click="logout">退出</button>
      </div>
    </aside>

    <main class="content">
      <div v-if="errorMsg" class="alert err">{{ errorMsg }}</div>
      <div v-if="notice" class="alert ok">{{ notice }}</div>

      <!-- Dashboard -->
      <section v-if="activeTab === 'dashboard'">
        <div class="head-bar">
          <h1>系统概览</h1>
          <div class="actions">
            <a class="btn ghost" href="/" target="_blank">打开 SSR 前台 ↗</a>
            <button class="btn primary" @click="refreshAll">刷新数据</button>
          </div>
        </div>
        <div class="stat-grid">
          <div class="stat-card"><span>影片总数</span><strong>{{ stats.videos_total }}</strong></div>
          <div class="stat-card"><span>规范化剧集</span><strong>{{ stats.episodes_total }}</strong></div>
          <div class="stat-card"><span>自有媒资</span><strong>{{ stats.media_assets }}</strong></div>
          <div class="stat-card"><span>采集源</span><strong>{{ stats.collect_sources }}</strong></div>
          <div class="stat-card"><span>弹幕 / 影评</span><strong>{{ stats.danmaku_total ?? 0 }} / {{ stats.comments_total ?? 0 }}</strong></div>
        </div>
        <div class="panel">
          <h3>运行环境状态</h3>
          <p>当前 SSR 主题：<strong>{{ activeTheme?.name ?? '未启用' }}</strong>（引擎：<code>{{ activeTheme?.engine }}</code>）</p>
          <p>缓存驱动：<code>{{ stats.cache_mode || 'memory' }}</code> · 检索驱动：<code>{{ stats.search_mode || 'db' }}</code> · 未使用卡密：<strong>{{ stats.unused_cards ?? 0 }}</strong> · SSE 推送：<strong>{{ sseConnected ? '在线' : '重连中' }}</strong></p>
          <p>已启用 Goja 沙箱插件：<strong>{{ pluginStates.filter((p) => p.is_enabled).length }}</strong> / {{ pluginStates.length }}</p>
        </div>
      </section>

      <!-- Videos & Episodes (with Thumbnails, Category/Status Filters, Pagination, Batch Ops & Cloud Downloads) -->
      <section v-else-if="activeTab === 'videos'">
        <div class="head-bar">
          <h1>影片与剧集管理 <small style="font-size:13px;color:#94a3b8">(共 {{ videoTotal }} 部)</small></h1>
          <div class="actions">
            <select v-model.number="videoFilterCat" style="width:130px" @change="videoPage = 1; refreshAll()">
              <option :value="0">全部分类</option>
              <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
            <select v-model="videoFilterStatus" style="width:110px" @change="videoPage = 1; refreshAll()">
              <option value="">全部状态</option>
              <option value="1">已上线</option>
              <option value="0">草稿箱</option>
            </select>
            <input v-model="videoSearch" placeholder="搜索片名..." style="width:180px" @keyup.enter="videoPage = 1; refreshAll()" />
            <button class="btn ghost" @click="videoPage = 1; refreshAll()">筛选</button>
            <button class="btn primary" @click="openCreateVideo">+ 新建影片</button>
          </div>
        </div>
        <div v-if="selectedVideoIds.length" class="panel" style="margin-bottom:14px;display:flex;flex-wrap:wrap;gap:8px;align-items:center">
          <strong>已选 {{ selectedVideoIds.length }} 部：</strong>
          <button class="btn ghost sm" @click="runBatchVideos('publish')">批量上线</button>
          <button class="btn ghost sm" @click="runBatchVideos('unpublish')">批量下架</button>
          <button class="btn ghost sm" @click="runBatchVideos('feature')">设为推荐</button>
          <button class="btn ghost sm" @click="runBatchVideos('set_vip')">全集设VIP</button>
          <button class="btn ghost sm" @click="runBatchVideos('unset_vip')">取消VIP</button>
          <button class="btn ghost sm" @click="runBatchVideos('random_hits')">随机点击量</button>
          <select v-model.number="batchCategoryId" style="width:auto;padding:4px 8px">
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
          <button class="btn ghost sm" @click="runBatchVideos('move_category')">转移分类</button>
          <button class="btn danger sm" @click="runBatchVideos('delete')">批量删除</button>
        </div>
        <table class="table">
          <thead>
            <tr>
              <th style="width:34px"><input type="checkbox" style="width:auto" :checked="videos.length > 0 && selectedVideoIds.length === videos.length" @change="toggleSelectAllVideos" /></th>
              <th style="width:52px">海报</th><th>ID / 片名</th><th>分类</th><th>年份/地区</th><th>热度(日/总)</th><th>状态 / 备注</th><th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="v in videos" :key="v.id">
              <td><input v-model="selectedVideoIds" type="checkbox" :value="v.id" style="width:auto" /></td>
              <td><img v-if="v.poster_url" class="thumb-poster" :src="v.poster_url" :alt="v.title" /></td>
              <td>
                <small class="muted">#{{ v.id }}</small> <strong>{{ v.title }}</strong>
                <span v-if="v.is_featured" class="pill" style="margin-left:4px">推荐</span>
                <span v-if="v.points_play" class="pill running" style="margin-left:4px">{{ v.points_play }}积分</span>
              </td>
              <td>{{ v.category?.name || v.category_id }}</td>
              <td>{{ v.release_year }} · {{ v.region }}</td>
              <td>{{ v.hits_day ?? 0 }} / {{ v.hits_total ?? 0 }}</td>
              <td><span class="pill" :class="v.status === 1 ? 'completed' : 'running'">{{ v.status === 1 ? '已上线' : '草稿' }}</span> {{ v.remarks }}</td>
              <td class="ops">
                <button class="btn ghost sm" @click="openEditVideo(v)">编辑</button>
                <button class="btn primary sm" @click="openEpisodes(v)">剧集</button>
                <button class="btn ghost sm" @click="openDownloads(v)">网盘</button>
                <button class="btn danger sm" @click="removeVideo(v.id)">删除</button>
              </td>
            </tr>
          </tbody>
        </table>
        <div class="pager-bar">
          <span>第 {{ videoPage }} / {{ videoTotalPages }} 页 · 共 {{ videoTotal }} 条影片</span>
          <div class="ops">
            <button class="btn ghost sm" :disabled="videoPage <= 1" @click="changeVideoPage(videoPage - 1)">← 上一页</button>
            <button class="btn ghost sm" :disabled="videoPage >= videoTotalPages" @click="changeVideoPage(videoPage + 1)">下一页 →</button>
          </div>
        </div>
      </section>

      <!-- V1.3: Duplicate Video Detector & Lossless Line Merger -->
      <section v-else-if="activeTab === 'duplicates'">
        <div class="head-bar">
          <h1>重名视频排查与一键无损合并</h1>
          <button class="btn primary" @click="scanDuplicates">重新扫描重名影片</button>
        </div>
        <div v-for="grp in duplicateGroups" :key="grp.normalized_title" class="panel" style="margin-bottom:14px">
          <h3 style="margin-top:0">重名指纹：<code>{{ grp.normalized_title }}</code>（共 {{ grp.count }} 条重复记录）</h3>
          <table class="table">
            <thead><tr><th>ID</th><th>标题</th><th>年份 / 备注</th><th>剧集数</th><th>总热度</th><th>操作</th></tr></thead>
            <tbody>
              <tr v-for="item in grp.items" :key="item.id">
                <td>#{{ item.id }}</td>
                <td><strong>{{ item.title }}</strong></td>
                <td>{{ item.release_year }} · {{ item.remarks }}</td>
                <td>{{ item.episode_count }} 集</td>
                <td>{{ item.hits_total }}</td>
                <td><button class="btn primary sm" @click="mergeDupGroup(grp, item.id)">保留此条并合并其余线路</button></td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="!duplicateGroups.length" class="panel muted">当前片库干净整洁，未发现重名重复影片。</p>
      </section>

      <!-- Phase 2: Self-Hosted Media Upload & FFmpeg Transcoder -->
      <section v-else-if="activeTab === 'media'">
        <div class="head-bar">
          <h1>自有片源直传与 FFmpeg 切片托管</h1>
          <button class="btn ghost" @click="refreshAll">刷新队列</button>
        </div>

        <div class="panel" style="margin-bottom: 20px">
          <h3>上传原片（支持浏览器端 SHA-256 秒传、5MB 分片上传 & S3/R2 预签名直传）</h3>
          <div class="form-grid" style="margin-bottom: 12px">
            <label>转码预设
              <select v-model="uploadOpts.preset">
                <option value="auto_remux">auto_remux（H.264/AAC 免重编码极速秒切）</option>
                <option value="abr_multi">abr_multi（多清晰度自适应 ABR：1080p+720p+480p）</option>
                <option value="abr_1080p">abr_1080p（1080P 多码率切片）</option>
                <option value="abr_720p">abr_720p（720P 省流转码切片）</option>
              </select>
            </label>
            <label>选择视频文件 (.mp4 / .mkv / .mov)
              <input type="file" accept="video/*" @change="handleVideoFileUpload" />
            </label>
          </div>
          <div class="checks">
            <label><input v-model="uploadOpts.encrypt_hls" type="checkbox" /> 开启 HLS AES-128 切片加密（动态 Key 防盗链）</label>
            <label><input v-model="uploadOpts.generate_sprite" type="checkbox" /> 生成进度条预览雪碧图 (Sprite VTT)</label>
            <label><input v-model="uploadOpts.delete_source_after_transcode" type="checkbox" /> 转码成功后删除原片省空间</label>
          </div>
          <div v-if="uploadStage" class="alert ok">{{ uploadStage }} ({{ uploadProgress }}%)</div>
        </div>

        <h3>自有媒资库</h3>
        <table class="table" style="margin-bottom: 22px">
          <thead>
            <tr><th>ID</th><th>名称</th><th>规格 / 编码</th><th>时长</th><th>加密 / 雪碧图</th><th>状态</th><th>操作</th></tr>
          </thead>
          <tbody>
            <tr v-for="a in mediaAssets" :key="a.id">
              <td>#{{ a.id }}</td>
              <td><strong>{{ a.title }}</strong><br /><small class="mono">{{ a.file_hash.slice(0, 12) }}...</small></td>
              <td>{{ a.width }}x{{ a.height }} · {{ a.video_codec || '-' }}/{{ a.audio_codec || '-' }}</td>
              <td>{{ a.duration_sec }}s</td>
              <td>
                <span v-if="a.hls_key_id" class="pill completed">AES-128</span>
                <span v-if="a.sprite_vtt_key" class="pill" style="margin-left:4px">VTT</span>
              </td>
              <td><span class="pill" :class="a.transcode_status === 3 ? 'completed' : a.transcode_status === 4 ? 'failed' : 'running'">{{ assetStatusLabel(a.transcode_status) }}</span></td>
              <td class="ops">
                <button class="btn ghost sm" @click="retranscode(a)">重转码</button>
                <button class="btn danger sm" @click="deleteAsset(a.id)">删除</button>
              </td>
            </tr>
            <tr v-if="!mediaAssets.length"><td colspan="7" class="muted">暂无自有上传片源</td></tr>
          </tbody>
        </table>

        <h3>最近 FFmpeg 转码任务</h3>
        <table class="table">
          <thead><tr><th>任务ID</th><th>媒资ID</th><th>预设</th><th>AES-128</th><th>状态</th><th>错误信息</th></tr></thead>
          <tbody>
            <tr v-for="j in transcodeJobs" :key="j.id">
              <td>#{{ j.id }}</td><td>#{{ j.asset_id }}</td><td><code>{{ j.preset }}</code></td>
              <td>{{ j.encrypt_hls ? '是' : '否' }}</td>
              <td><span class="pill" :class="j.status">{{ j.status }} ({{ j.progress_pct }}%)</span></td>
              <td class="mono">{{ j.error_message || '-' }}</td>
            </tr>
            <tr v-if="!transcodeJobs.length"><td colspan="6" class="muted">暂无转码记录</td></tr>
          </tbody>
        </table>
      </section>

      <!-- Categories -->
      <section v-else-if="activeTab === 'categories'">
        <h1>分类管理</h1>
        <form class="inline-form" @submit.prevent="addCategory">
          <input v-model="catForm.name" placeholder="分类名称（如：纪录片）" required />
          <input v-model="catForm.slug" placeholder="Slug（如：documentary）" required />
          <input v-model.number="catForm.sort_order" type="number" placeholder="排序" style="max-width: 110px" />
          <button class="btn primary" type="submit">+ 添加分类</button>
        </form>
        <table class="table">
          <thead><tr><th>ID</th><th>名称</th><th>Slug</th><th>排序</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="c in categories" :key="c.id">
              <td>{{ c.id }}</td><td>{{ c.name }}</td><td><code>{{ c.slug }}</code></td><td>{{ c.sort_order }}</td>
              <td><button class="btn danger sm" @click="removeCategory(c.id)">删除</button></td>
            </tr>
          </tbody>
        </table>
      </section>

      <!-- MacCMS Collector -->
      <section v-else-if="activeTab === 'collector'">
        <div class="head-bar">
          <h1>MacCMS 智能采集引擎</h1>
          <button class="btn ghost" @click="refreshAll">刷新任务日志</button>
        </div>
        <form class="inline-form" @submit.prevent="addCollectSource">
          <input v-model="csForm.name" placeholder="资源站名称" required />
          <input v-model="csForm.api_url" placeholder="MacCMS JSON API（如 https://example.com/api.php/provide/vod/）" required />
          <input v-model="csForm.cron_expr" placeholder="定时如 @hourly / @every 30m" style="max-width: 180px" />
          <button class="btn primary" type="submit">+ 新增采集源</button>
        </form>
        <table class="table" style="margin-bottom: 24px">
          <thead><tr><th>ID</th><th>名称</th><th>接口地址</th><th>定时策略</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="s in collectSources" :key="s.id">
              <td>{{ s.id }}</td>
              <td><strong>{{ s.name }}</strong></td>
              <td class="mono">{{ s.api_url }}</td>
              <td><code>{{ s.cron_expr || '手动' }}</code></td>
              <td class="ops">
                <button class="btn primary sm" @click="openBrowseSource(s)">浏览精准补片</button>
                <button class="btn ghost sm" @click="openMappingModal(s)">绑定分类</button>
                <button class="btn ghost sm" @click="triggerCollect(s.id, 24)">采今日</button>
                <button class="btn ghost sm" @click="triggerCollect(s.id, 0)">采全量</button>
                <button class="btn ghost sm" @click="resumeCollectFromPage(s)">断点续采</button>
                <button class="btn danger sm" @click="removeCollectSource(s.id)">删除</button>
              </td>
            </tr>
            <tr v-if="!collectSources.length"><td colspan="5" class="muted">尚未添加外部采集源</td></tr>
          </tbody>
        </table>

        <!-- V1.2: MacCMS-Grade Collector Governance Rules & Locoy Push API -->
        <div class="panel" style="margin-bottom:24px">
          <h3>采集过滤、广告净化、二次更新与火车头推送配置</h3>
          <div class="form-grid">
            <label>过滤词黑名单（逗号分隔，命中则跳过不入库）
              <input v-model="collectRulesForm.filter_keywords_text" placeholder="如：预告片, 花絮, 伦理, 抢先版" />
            </label>
            <label>最低年份过滤（0 为不限制）
              <input v-model.number="collectRulesForm.min_year" type="number" min="0" />
            </label>
            <label>入库随机初始点击量（最小值）
              <input v-model.number="collectRulesForm.random_hits_min" type="number" min="0" />
            </label>
            <label>入库随机初始点击量（最大值）
              <input v-model.number="collectRulesForm.random_hits_max" type="number" min="0" />
            </label>
            <label>新采集影片初始状态
              <select v-model.number="collectRulesForm.default_status">
                <option :value="1">直接发布上线</option>
                <option :value="0">进入草稿箱待审核</option>
              </select>
            </label>
            <label>火车头 (Locoy) / Python 爬虫外部推送密钥 (push_secret)
              <input v-model="collectRulesForm.push_secret" placeholder="留空则禁用外部推送接口" />
            </label>
          </div>
          <label style="display:block;margin-top:10px">文本广告清洗与替换规则（每行一条：<code>旧词=新词</code>，留空右值即删除）
            <textarea v-model="collectRulesForm.replace_rules_text" rows="3" placeholder="【某资源站赌博广告】=&#10;旧译名=标准片名" />
          </label>
          <div class="checks" style="margin-top:10px">
            <span>二次采集允许更新：</span>
            <label><input v-model="collectRulesForm.update_fields" type="checkbox" value="episodes" /> 剧集线路</label>
            <label><input v-model="collectRulesForm.update_fields" type="checkbox" value="remarks" /> 集数备注</label>
            <label><input v-model="collectRulesForm.update_fields" type="checkbox" value="downloads" /> 网盘下载</label>
            <label><input v-model="collectRulesForm.update_fields" type="checkbox" value="poster_url" /> 覆盖海报</label>
            <label><input v-model="collectRulesForm.update_fields" type="checkbox" value="synopsis" /> 覆盖简介</label>
            <label><input v-model="collectRulesForm.sync_downloads" type="checkbox" /> 自动解析网盘/磁力下载</label>
          </div>
          <p v-if="collectRulesForm.push_secret" class="meta" style="margin-top:8px">
            火车头推送接口：<code>POST {{ originURL }}/api/v1/public/collect/push?secret={{ collectRulesForm.push_secret }}</code>
          </p>
          <button class="btn primary sm" style="margin-top:10px" @click="saveCollectRulesConfig">保存采集治理规则</button>
        </div>

        <h3>最近采集任务日志</h3>
        <table class="table">
          <thead><tr><th>ID</th><th>源ID</th><th>状态</th><th>页进度</th><th>新增/更新/跳过/失败</th><th>错误信息</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="log in collectLogs" :key="log.id">
              <td>#{{ log.id }}</td>
              <td>{{ log.collect_source_id }}</td>
              <td><span class="pill" :class="log.status">{{ log.status }}</span></td>
              <td>{{ log.current_page }} / {{ log.total_pages }}</td>
              <td>+{{ log.created_count }} / ~{{ log.updated_count }} / ⏭{{ log.skipped_count }} / ✕{{ log.failed_count }}</td>
              <td class="mono">{{ log.error_summary || '-' }}</td>
              <td>
                <button v-if="log.status === 'running'" class="btn danger sm" @click="cancelCollectJob(log.id)">取消</button>
              </td>
            </tr>
            <tr v-if="!collectLogs.length"><td colspan="7" class="muted">暂无采集日志</td></tr>
          </tbody>
        </table>
      </section>

      <!-- Play Sources -->
      <section v-else-if="activeTab === 'sources'">
        <h1>播放线路与解析器</h1>
        <form class="inline-form" @submit.prevent="addPlaySource">
          <input v-model="psForm.code" placeholder="线路标识（如 ffm3u8）" required />
          <input v-model="psForm.name" placeholder="展示名称（如 非凡极速）" required />
          <select v-model="psForm.source_type">
            <option value="external_m3u8">external_m3u8 (直链切片)</option>
            <option value="hosted_hls">hosted_hls (自有切片托管)</option>
            <option value="parser_iframe">parser_iframe (外部解析)</option>
          </select>
          <input v-model="psForm.primary_parser" placeholder="主解析前缀 URL（可选）" />
          <button class="btn primary" type="submit">+ 添加线路</button>
        </form>
        <div v-if="psForm.source_type === 'parser_iframe'" class="panel" style="margin-bottom:16px">
          <label>备用解析接口列表（每行一条，播放页可一键切换降级）
            <textarea v-model="psForm.fallback_parsers_text" rows="2" placeholder="https://parse2.example.com/?url=&#10;https://parse3.example.com/?url=" />
          </label>
        </div>
        <table class="table">
          <thead><tr><th>ID</th><th>Code</th><th>名称</th><th>类型</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="ps in playSources" :key="ps.id">
              <td>{{ ps.id }}</td><td><code>{{ ps.code }}</code></td><td>{{ ps.name }}</td><td>{{ ps.source_type }}</td>
              <td><button class="btn danger sm" @click="removePlaySource(ps.id)">删除</button></td>
            </tr>
          </tbody>
        </table>
      </section>

      <!-- Phase 3: Themes ZIP Upload & Visual Schema Customizer -->
      <section v-else-if="activeTab === 'themes'">
        <div class="head-bar">
          <h1>主题市场热安装与可视化配置</h1>
          <label class="btn primary" style="flex-direction:row;cursor:pointer">
            + 上传主题 .zip 包
            <input type="file" accept=".zip" style="display:none" @change="handleThemeZipUpload" />
          </label>
        </div>
        <div class="stat-grid">
          <div v-for="t in availableThemes" :key="t.id" class="panel">
            <h3>{{ t.name }} <small>v{{ t.version }}</small></h3>
            <p class="muted" style="text-align:left">引擎：{{ t.engine }} · 作者：{{ t.author }}</p>
            <button v-if="activeTheme?.id === t.id" class="btn ghost sm" disabled>当前已启用</button>
            <button v-else class="btn primary sm" @click="activateTheme(t.id)">热切换启用</button>
          </div>
        </div>

        <div v-if="activeTheme?.settings_schema?.length" class="panel" style="margin-top: 20px">
          <h3>当前主题可视化参数（{{ activeTheme.name }}）</h3>
          <div class="form-grid">
            <label v-for="field in activeTheme.settings_schema" :key="field.key">
              {{ field.label }}
              <input v-if="field.type === 'color'" v-model="themeForm[field.key]" type="color" style="height:40px" />
              <input v-else-if="field.type === 'number'" v-model.number="themeForm[field.key]" type="number" />
              <textarea v-else-if="field.type === 'textarea'" v-model="themeForm[field.key] as string" rows="3" />
              <input v-else v-model="themeForm[field.key]" type="text" />
            </label>
          </div>
          <button class="btn primary" style="margin-top: 14px" @click="saveThemeConfig">保存并立即生效</button>
        </div>
      </section>

      <!-- Phase 3: Goja Plugins Lifecycle -->
      <section v-else-if="activeTab === 'plugins'">
        <div class="head-bar">
          <h1>Goja JS 插件沙箱</h1>
          <label class="btn primary" style="flex-direction:row;cursor:pointer">
            + 上传插件 .zip 包
            <input type="file" accept=".zip" style="display:none" @change="handlePluginZipUpload" />
          </label>
        </div>
        <table class="table">
          <thead><tr><th>ID</th><th>名称</th><th>状态</th><th>Hooks</th><th>HTTP 白名单</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="p in pluginStates" :key="p.manifest.id">
              <td><code>{{ p.manifest.id }}</code></td>
              <td>{{ p.manifest.name }} <small>v{{ p.manifest.version }}</small></td>
              <td><span class="pill" :class="p.is_enabled ? 'completed' : 'failed'">{{ p.is_enabled ? '已启用' : '已停用' }}</span></td>
              <td><code>{{ (p.manifest.hooks ?? []).join(', ') }}</code></td>
              <td><code>{{ (p.manifest.permissions?.http_allowlist ?? []).join(', ') || '禁止外网' }}</code></td>
              <td class="ops">
                <button class="btn ghost sm" @click="togglePlugin(p)">{{ p.is_enabled ? '停用' : '启用' }}</button>
                <button class="btn primary sm" @click="openPluginConfig(p)">配置</button>
                <button class="btn danger sm" @click="uninstallPluginById(p.manifest.id)">卸载</button>
              </td>
            </tr>
            <tr v-if="!pluginStates.length"><td colspan="6" class="muted">plugins/ 目录暂无插件</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.0 GA: VIP Redeem Cards -->
      <section v-else-if="activeTab === 'cards'">
        <h1>VIP 会员 / 积分卡密管理</h1>
        <form class="inline-form" @submit.prevent="generateCards">
          <select v-model="cardGenForm.card_type" style="max-width:170px">
            <option value="vip_days">VIP 会员天数</option>
            <option value="points">积分充值</option>
          </select>
          <input v-model.number="cardGenForm.value" type="number" placeholder="面额（天/积分）" style="max-width:140px" />
          <input v-model.number="cardGenForm.count" type="number" placeholder="数量" style="max-width:110px" />
          <input v-model="cardGenForm.prefix" placeholder="前缀如 OVOD" style="max-width:130px" />
          <button class="btn primary" type="submit">批量生成卡密</button>
        </form>
        <table class="table">
          <thead><tr><th>ID</th><th>卡密兑换码</th><th>类型 / 面额</th><th>批次</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="c in cards" :key="c.id">
              <td>#{{ c.id }}</td>
              <td><code>{{ c.code }}</code></td>
              <td>{{ c.card_type === 'vip_days' ? `${c.value} 天 VIP` : `${c.value} 积分` }}</td>
              <td>{{ c.batch_no }}</td>
              <td><span class="pill" :class="c.used_by ? 'failed' : 'completed'">{{ c.used_by ? `已核销 (UID:${c.used_by})` : '可用' }}</span></td>
              <td><button class="btn danger sm" @click="deleteCard(c.id)">删除</button></td>
            </tr>
            <tr v-if="!cards.length"><td colspan="6" class="muted">尚未生成卡密</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.0 GA: Ad Slots -->
      <section v-else-if="activeTab === 'ads'">
        <h1>可视化广告位管理</h1>
        <div v-for="ad in adSlots" :key="ad.slot_key" class="panel" style="margin-bottom:16px">
          <div class="head-bar" style="margin-bottom:10px">
            <strong>{{ ad.name }} (<code>{{ ad.slot_key }}</code>)</strong>
            <label style="flex-direction:row;align-items:center;gap:6px"><input v-model="ad.is_enabled" type="checkbox" style="width:auto" /> 启用广告位</label>
          </div>
          <textarea v-model="ad.html_code" rows="3" placeholder="输入 HTML / 横幅 / JS 联盟代码..." />
          <button class="btn primary sm" style="margin-top:10px" @click="saveAd(ad)">保存广告位</button>
        </div>
      </section>

      <!-- V1.0 GA: Security 2FA & Audit Logs -->
      <section v-else-if="activeTab === 'security'">
        <h1>安全加固（密码 / 2FA）与审计日志</h1>
        <div class="panel" style="margin-bottom:20px">
          <h3>修改管理员登录密码</h3>
          <form class="inline-form" @submit.prevent="handleChangePassword">
            <input v-model="pwdForm.old_password" type="password" placeholder="当前原密码" required />
            <input v-model="pwdForm.new_password" type="password" placeholder="新密码（至少 8 位）" required minlength="8" />
            <button class="btn primary" type="submit">更新密码</button>
          </form>
        </div>
        <div class="panel" style="margin-bottom:20px">
          <h3>管理员 TOTP 双因素认证 (RFC 6238)</h3>
          <div v-if="totpInfo">
            <p>当前状态：<span class="pill" :class="totpInfo.enabled ? 'completed' : 'running'">{{ totpInfo.enabled ? '已开启 2FA' : '未开启' }}</span></p>
            <p>密钥 Secret：<code>{{ totpInfo.secret }}</code></p>
            <p class="mono" style="max-width:100%">OTPAuth URI（导入 Google Authenticator / 1Password）：<code>{{ totpInfo.otpauth_uri }}</code></p>
            <div class="inline-form" style="margin-top:12px">
              <input v-model="totpVerifyCode" placeholder="输入验证器显示的 6 位动态码" style="max-width:260px" />
              <button v-if="!totpInfo.enabled" class="btn primary" @click="enable2FA">验证并开启 2FA</button>
              <button v-else class="btn danger" @click="disable2FA">验证并关闭 2FA</button>
            </div>
          </div>
        </div>

        <h3>管理员关键操作审计日志</h3>
        <table class="table">
          <thead><tr><th>ID</th><th>管理员</th><th>动作</th><th>目标</th><th>详情</th><th>IP</th><th>时间</th></tr></thead>
          <tbody>
            <tr v-for="a in auditLogs" :key="a.id">
              <td>#{{ a.id }}</td>
              <td>{{ a.username }}</td>
              <td><code>{{ a.action }}</code></td>
              <td>{{ a.target }}</td>
              <td class="mono">{{ a.detail || '-' }}</td>
              <td>{{ a.ip }}</td>
              <td>{{ new Date(a.created_at).toLocaleString() }}</td>
            </tr>
            <tr v-if="!auditLogs.length"><td colspan="7" class="muted">暂无审计记录</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.1: Official Plugin App Store -->
      <section v-else-if="activeTab === 'store'">
        <div class="head-bar">
          <h1>官方插件应用商店 (Plugin Marketplace)</h1>
          <button class="btn ghost" @click="refreshAll">刷新商店目录</button>
        </div>
        <div class="stat-grid" style="grid-template-columns: repeat(auto-fill, minmax(340px, 1fr))">
          <div v-for="app in storeApps" :key="app.id" class="panel" style="display:flex;flex-direction:column;justify-content:space-between;gap:12px">
            <div>
              <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:6px">
                <strong style="font-size:16px">{{ app.name }}</strong>
                <span class="pill" :class="app.installed ? 'completed' : 'running'">{{ app.installed ? '已安装' : '官方插件' }} v{{ app.version }}</span>
              </div>
              <p class="muted" style="text-align:left;line-height:1.5;margin:6px 0">{{ app.description }}</p>
              <div style="display:flex;flex-wrap:wrap;gap:6px;margin-top:8px">
                <code v-for="tag in app.tags" :key="tag">{{ tag }}</code>
              </div>
              <div v-if="app.installed && app.id === 'tvbox-source'" style="margin-top:10px;padding:8px 10px;background:#0d0e22;border-radius:8px;font-size:12px">
                TVBox / 影视仓订阅地址：<br />
                <code>{{ originURL }}/ext/tvbox-source/vod</code>
                <button class="btn ghost sm" style="margin-left:8px" @click="copyText(originURL + '/ext/tvbox-source/vod')">复制</button>
              </div>
            </div>
            <div class="ops">
              <button v-if="!app.installed" class="btn primary sm" @click="installFromStore(app)">一键安装并启用</button>
              <template v-else>
                <button v-if="app.id === 'maccms-v10-migrator'" class="btn primary sm" @click="showMigratorModal = true">打开迁移向导</button>
                <button class="btn ghost sm" @click="activeTab = 'plugins'">前往配置</button>
                <button class="btn danger sm" @click="uninstallPluginById(app.id)">卸载插件</button>
              </template>
            </div>
          </div>
        </div>
      </section>

      <!-- V1.1: Editorial Topics / Collections -->
      <section v-else-if="activeTab === 'topics'">
        <h1>专题影单管理（前台 /topics）</h1>
        <form class="panel" style="margin-bottom:20px" @submit.prevent="addTopic">
          <div class="form-grid">
            <label>专题标题 <input v-model="topicForm.title" required placeholder="如：豆瓣高分硬核科幻 Top10" /></label>
            <label>Slug <input v-model="topicForm.slug" placeholder="如：scifi-top10" /></label>
            <label>副标题 <input v-model="topicForm.sub_title" placeholder="一句话推荐语" /></label>
            <label>封面图 URL <input v-model="topicForm.cover_url" placeholder="https://..." /></label>
            <label>关联影片 ID（逗号分隔） <input v-model="topicForm.video_ids_csv" placeholder="如：1,2,3" /></label>
            <label>简介 <input v-model="topicForm.description" placeholder="专题详情介绍" /></label>
          </div>
          <button class="btn primary" style="margin-top:12px" type="submit">+ 创建专题影单</button>
        </form>
        <table class="table">
          <thead><tr><th>ID</th><th>标题</th><th>Slug</th><th>关联影片数</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="t in topics" :key="t.id">
              <td>#{{ t.id }}</td>
              <td><strong>{{ t.title }}</strong><br /><small class="muted">{{ t.sub_title }}</small></td>
              <td><a :href="`/topic/${t.slug}`" target="_blank"><code>/topic/{{ t.slug }}</code></a></td>
              <td>{{ t.video_count }} 部</td>
              <td><button class="btn danger sm" @click="removeTopic(t.id)">删除</button></td>
            </tr>
            <tr v-if="!topics.length"><td colspan="5" class="muted">尚未创建专题影单</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.1: Online Orders & TVOD Finance -->
      <section v-else-if="activeTab === 'orders'">
        <div class="head-bar">
          <h1>在线支付订单与单部点播 (TVOD) 财务</h1>
          <button class="btn ghost" @click="refreshAll">刷新订单</button>
        </div>
        <table class="table">
          <thead><tr><th>单号</th><th>用户ID</th><th>商品</th><th>金额</th><th>渠道</th><th>状态</th><th>时间</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="o in orders" :key="o.id">
              <td><code>{{ o.order_no }}</code></td>
              <td>#{{ o.user_id }}</td>
              <td>{{ o.product_name }}</td>
              <td><strong>¥{{ (o.amount_cents / 100).toFixed(2) }}</strong></td>
              <td><code>{{ o.gateway }}</code></td>
              <td><span class="pill" :class="o.status === 'paid' ? 'completed' : 'running'">{{ o.status === 'paid' ? '已支付' : '待支付' }}</span></td>
              <td>{{ new Date(o.created_at).toLocaleString() }}</td>
              <td>
                <button v-if="o.status === 'pending'" class="btn primary sm" @click="confirmOrderPaid(o.order_no)">手动确认到账</button>
              </td>
            </tr>
            <tr v-if="!orders.length"><td colspan="8" class="muted">暂无在线订单</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.1: Dead-Link Health Probe & Hot/Missing Searches -->
      <section v-else-if="activeTab === 'insights'">
        <div class="head-bar">
          <h1>片源死链巡检与搜索缺片洞察</h1>
          <button class="btn primary" @click="runHealthCheckNow">立即并发检测外部片源</button>
        </div>

        <div v-if="lastHealthReport" class="stat-grid" style="margin-bottom:18px">
          <div class="stat-card"><span>本次检测数</span><strong>{{ lastHealthReport.checked_total }}</strong></div>
          <div class="stat-card"><span>存活可用</span><strong>{{ lastHealthReport.alive_total }}</strong></div>
          <div class="stat-card"><span>失效死链</span><strong style="color:#fb7185">{{ lastHealthReport.dead_total }}</strong></div>
        </div>

        <div class="form-grid" style="margin-bottom:24px">
          <div class="panel">
            <h3>全站热搜榜</h3>
            <table class="table">
              <thead><tr><th>关键词</th><th>次数</th><th>命中影片</th></tr></thead>
              <tbody>
                <tr v-for="s in hotSearches" :key="s.id">
                  <td><strong>{{ s.keyword }}</strong></td><td>{{ s.hit_count }}</td><td>{{ s.last_results }}</td>
                </tr>
                <tr v-if="!hotSearches.length"><td colspan="3" class="muted">暂无搜索统计</td></tr>
              </tbody>
            </table>
          </div>
          <div class="panel">
            <h3>求片 / 缺片告警榜（0 结果搜索）</h3>
            <table class="table">
              <thead><tr><th>用户急需片名</th><th>搜索次数</th><th>最后搜索</th></tr></thead>
              <tbody>
                <tr v-for="m in missingSearches" :key="m.id">
                  <td><strong style="color:#fbbf24">{{ m.keyword }}</strong></td><td>{{ m.hit_count }}</td><td>{{ new Date(m.last_searched_at).toLocaleString() }}</td>
                </tr>
                <tr v-if="!missingSearches.length"><td colspan="3" class="muted">当前无 0 结果缺片记录</td></tr>
              </tbody>
            </table>
          </div>
        </div>

        <h3>最近片源巡检记录</h3>
        <table class="table">
          <thead><tr><th>剧集ID</th><th>线路</th><th>状态</th><th>HTTP / 耗时</th><th>播放地址</th><th>错误信息</th></tr></thead>
          <tbody>
            <tr v-for="h in healthLogs" :key="h.id">
              <td>#{{ h.episode_id }}</td>
              <td><code>{{ h.source_code }}</code></td>
              <td><span class="pill" :class="h.is_alive ? 'completed' : 'failed'">{{ h.is_alive ? '存活' : '失效' }}</span></td>
              <td>{{ h.http_status }} · {{ h.latency_ms }}ms</td>
              <td class="mono">{{ h.play_url }}</td>
              <td class="mono">{{ h.error_msg || '-' }}</td>
            </tr>
            <tr v-if="!healthLogs.length"><td colspan="6" class="muted">点击右上角按钮开始首次并发巡检</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.3: Multi-Tier Member Groups Permission Matrix & Point Ledger -->
      <section v-else-if="activeTab === 'groups'">
        <h1>会员组权限矩阵与全站积分账本</h1>
        <div v-for="g in memberGroups" :key="g.id" class="panel" style="margin-bottom:14px">
          <div class="head-bar" style="margin-bottom:10px">
            <strong>{{ g.name }} (<code>{{ g.code }}</code> · Lv.{{ g.level }})</strong>
            <button class="btn primary sm" @click="saveMemberGroup(g)">保存权限配置</button>
          </div>
          <div class="form-grid" style="grid-template-columns:repeat(4, 1fr)">
            <label>显示名称 <input v-model="g.name" /></label>
            <label>积分自助升级价 <input v-model.number="g.upgrade_points" type="number" min="0" /></label>
            <label>有效期（天） <input v-model.number="g.valid_days" type="number" min="0" /></label>
            <label>全局试看秒数 <input v-model.number="g.trysee_sec" type="number" min="0" /></label>
            <label>TVOD 点播折扣 (%) <input v-model.number="g.discount_pct" type="number" min="10" max="100" /></label>
          </div>
          <div class="checks" style="margin-bottom:0">
            <label><input v-model="g.can_watch_vip" type="checkbox" /> 畅看 VIP 剧集</label>
            <label><input v-model="g.can_download" type="checkbox" /> 允许网盘下载</label>
            <label><input v-model="g.ad_free" type="checkbox" /> 全站免广告</label>
            <label><input v-model="g.is_enabled" type="checkbox" /> 启用此会员组</label>
          </div>
        </div>

        <h3 style="margin-top:22px">全站积分收支审计明细</h3>
        <table class="table">
          <thead><tr><th>ID</th><th>用户ID</th><th>变动积分</th><th>余额</th><th>类型</th><th>备注</th><th>时间</th></tr></thead>
          <tbody>
            <tr v-for="pl in pointLogs" :key="pl.id">
              <td>#{{ pl.id }}</td>
              <td>UID {{ pl.user_id }}</td>
              <td><strong :style="{ color: pl.change_amount >= 0 ? '#34d399' : '#fb7185' }">{{ pl.change_amount >= 0 ? '+' : '' }}{{ pl.change_amount }}</strong></td>
              <td>{{ pl.balance_after }}</td>
              <td><code>{{ pl.action }}</code></td>
              <td>{{ pl.remark }}</td>
              <td>{{ new Date(pl.created_at).toLocaleString() }}</td>
            </tr>
            <tr v-if="!pointLogs.length"><td colspan="7" class="muted">暂无积分账本记录</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.3: Curated Actor Profiles & TMDB Person Scraper -->
      <section v-else-if="activeTab === 'actors'">
        <h1>明星档案库与 TMDB 人物一键刮削（前台 /actors）</h1>
        <div class="panel" style="margin-bottom:16px">
          <h3>TMDB 人物档案一键刮削（自动入库真实头像、地区、生日与中文生平）</h3>
          <div class="inline-form" style="margin-bottom:0">
            <input v-model="scrapeActorName" placeholder="输入明星或导演姓名（如：克里斯托弗·诺兰、梁朝伟）" />
            <input v-model="tmdbApiKey" placeholder="TMDB API Key（留空读取系统配置）" style="max-width:260px" />
            <button class="btn primary" @click="scrapeActorFromTMDB">TMDB 一键刮削</button>
          </div>
        </div>
        <form class="panel" style="margin-bottom:20px" @submit.prevent="saveActorProfile">
          <h3>手动录入 / 更新明星档案</h3>
          <div class="form-grid">
            <label>姓名 <input v-model="actorForm.name" required /></label>
            <label>外文名 <input v-model="actorForm.english_name" /></label>
            <label>职业 <input v-model="actorForm.profession" placeholder="演员 / 导演" /></label>
            <label>地区 <input v-model="actorForm.region" placeholder="中国 / 美国 / 日本" /></label>
            <label>首字母 A-Z <input v-model="actorForm.letter" maxlength="1" placeholder="如 N" /></label>
            <label>头像 URL <input v-model="actorForm.avatar_url" /></label>
          </div>
          <label style="display:block;margin-top:10px">个人简介 <textarea v-model="actorForm.biography" rows="2" /></label>
          <button class="btn primary sm" style="margin-top:10px" type="submit">保存明星档案</button>
        </form>
        <table class="table">
          <thead><tr><th>头像</th><th>姓名</th><th>职业 / 地区</th><th>首字母</th><th>人气 / 收藏</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="a in actorProfiles" :key="a.id">
              <td><img v-if="a.avatar_url" class="thumb-poster" :src="a.avatar_url" :alt="a.name" /></td>
              <td><a :href="`/actor/${encodeURIComponent(a.name)}`" target="_blank"><strong>{{ a.name }}</strong></a><br /><small class="muted">{{ a.english_name }}</small></td>
              <td>{{ a.profession }} · {{ a.region || '-' }}</td>
              <td><code>{{ a.letter || '-' }}</code></td>
              <td>{{ a.hits }} / {{ a.favorites_count }}</td>
              <td><button class="btn danger sm" @click="removeActorProfile(a.id)">删除</button></td>
            </tr>
            <tr v-if="!actorProfiles.length"><td colspan="6" class="muted">暂无独立明星档案（前台仍会自动聚合影片演员表）</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.3: Dynamic SEO Variable Templates & Ops Maintenance Toolbox -->
      <section v-else-if="activeTab === 'seo_ops'">
        <h1>动态 SEO 变量模板引擎与系统维护工具箱</h1>
        <div class="panel" style="margin-bottom:20px">
          <h3>运维快捷工具箱</h3>
          <div class="ops">
            <button class="btn primary" @click="runFlushHits">立即刷盘点击量缓冲 & 校验日/周/月榜</button>
            <button class="btn ghost" @click="runReindexSearch">重建全站全文检索索引</button>
            <a class="btn ghost" href="/sitemap.xml" target="_blank">查看分片 Sitemap ↗</a>
            <a class="btn ghost" href="/robots.txt" target="_blank">查看 robots.txt ↗</a>
          </div>
        </div>
        <div class="panel">
          <h3>全站页面 SEO 变量模板（支持变量：<code>{site_name}</code> <code>{title}</code> <code>{remarks}</code> <code>{year}</code> <code>{region}</code> <code>{category}</code> <code>{actors}</code> <code>{directors}</code> <code>{episode}</code>）</h3>
          <div class="form-grid">
            <label>首页 Title <input v-model="seoTemplates.home_title" /></label>
            <label>首页 Keywords <input v-model="seoTemplates.home_keywords" /></label>
            <label>首页 Description <input v-model="seoTemplates.home_description" /></label>
            <label>分类片库 Title <input v-model="seoTemplates.category_title" /></label>
            <label>详情页 Title <input v-model="seoTemplates.detail_title" /></label>
            <label>详情页 Keywords <input v-model="seoTemplates.detail_keywords" /></label>
            <label>详情页 Description <input v-model="seoTemplates.detail_description" /></label>
            <label>播放页 Title <input v-model="seoTemplates.play_title" /></label>
            <label>资讯页 Title <input v-model="seoTemplates.news_title" /></label>
            <label>明星页 Title <input v-model="seoTemplates.actor_title" /></label>
          </div>
          <button class="btn primary" style="margin-top:14px" @click="saveSEOTemplatesConfig">保存 SEO 模板并热生效</button>
        </div>
      </section>

      <!-- V1.2: Movie News / SEO Articles -->
      <section v-else-if="activeTab === 'articles'">
        <h1>影视资讯与影评解说（SEO 长尾流量模块 · /news）</h1>
        <form class="panel" style="margin-bottom:20px" @submit.prevent="addArticle">
          <div class="form-grid">
            <label>文章标题 <input v-model="articleForm.title" required placeholder="如：《沙丘3》深度解析与隐藏彩蛋" /></label>
            <label>URL Slug（留空自动生成） <input v-model="articleForm.slug" placeholder="dune-3-review" /></label>
            <label>分类 <input v-model="articleForm.category" placeholder="影视资讯 / 深度影评 / 幕后花絮" /></label>
            <label>作者 <input v-model="articleForm.author" placeholder="编辑部" /></label>
            <label>封面图 URL <input v-model="articleForm.cover_url" placeholder="https://..." /></label>
            <label>关联影片 ID（选填） <input v-model.number="articleForm.related_video_id" type="number" min="0" /></label>
          </div>
          <label style="display:block;margin-top:10px">摘要 <input v-model="articleForm.summary" placeholder="一句话导语" /></label>
          <label style="display:block;margin-top:10px">正文 HTML <textarea v-model="articleForm.content_html" rows="5" placeholder="<p>正文内容...</p>" /></label>
          <button class="btn primary" style="margin-top:12px" type="submit">+ 发布资讯文章</button>
        </form>
        <table class="table">
          <thead><tr><th>ID</th><th>标题</th><th>分类</th><th>阅读</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="a in articles" :key="a.id">
              <td>#{{ a.id }}</td>
              <td><a :href="`/news/${a.slug}`" target="_blank"><strong>{{ a.title }}</strong></a></td>
              <td><code>{{ a.category }}</code></td>
              <td>{{ a.hits }}</td>
              <td><button class="btn danger sm" @click="removeArticle(a.id)">删除</button></td>
            </tr>
            <tr v-if="!articles.length"><td colspan="5" class="muted">暂无影视资讯</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.2: Playback Error Reports & Guestbook / Movie Requests -->
      <section v-else-if="activeTab === 'feedback'">
        <h1>播放报错工单与求片留言板</h1>
        <h3 style="margin-bottom:10px">播放报错反馈工单</h3>
        <table class="table" style="margin-bottom:24px">
          <thead><tr><th>ID</th><th>影片 / 剧集</th><th>线路</th><th>问题原因</th><th>详情</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="r in videoReports" :key="r.id">
              <td>#{{ r.id }}</td>
              <td><strong>{{ r.video_title || ('影片 #' + r.video_id) }}</strong> <small>(EP #{{ r.episode_id }})</small></td>
              <td><code>{{ r.source_code || '-' }}</code></td>
              <td><code>{{ r.reason }}</code></td>
              <td>{{ r.detail || '-' }}</td>
              <td><span class="pill" :class="r.status === 'resolved' ? 'completed' : 'running'">{{ r.status }}</span></td>
              <td class="ops">
                <button v-if="r.status === 'open'" class="btn primary sm" @click="markReport(r.id, 'resolved')">标记已修复</button>
                <button v-if="r.status === 'open'" class="btn ghost sm" @click="markReport(r.id, 'ignored')">忽略</button>
              </td>
            </tr>
            <tr v-if="!videoReports.length"><td colspan="7" class="muted">暂无播放报错工单</td></tr>
          </tbody>
        </table>

        <h3 style="margin-bottom:10px">求片留言板（前台 /gbook）</h3>
        <table class="table">
          <thead><tr><th>ID</th><th>昵称 / 类型</th><th>留言内容</th><th>站长回复</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="g in guestbooks" :key="g.id">
              <td>#{{ g.id }}</td>
              <td><strong>{{ g.author_name }}</strong><br /><code>{{ g.category === 'request' ? '求片' : '建议' }}</code></td>
              <td>{{ g.content }}</td>
              <td><input v-model="gbReplyMap[g.id]" :placeholder="g.admin_reply || '输入回复内容...'" /></td>
              <td><span class="pill" :class="g.status === 'fulfilled' ? 'completed' : 'running'">{{ g.status }}</span></td>
              <td class="ops">
                <button class="btn primary sm" @click="submitGuestbookReply(g, 'fulfilled')">已补片回复</button>
                <button class="btn danger sm" @click="removeGuestbook(g.id)">删除</button>
              </td>
            </tr>
            <tr v-if="!guestbooks.length"><td colspan="6" class="muted">暂无求片留言</td></tr>
          </tbody>
        </table>
      </section>

      <!-- V1.2: Friend Links, Anti-Loss Site Popup & Global Service Keys -->
      <section v-else-if="activeTab === 'operations'">
        <h1>站长运营中心：防失联弹窗、友情链接与全局密钥</h1>

        <div class="panel" style="margin-bottom:20px">
          <h3>首页防失联弹窗公告</h3>
          <div class="form-grid">
            <label>弹窗标题 <input v-model="sitePopup.title" /></label>
            <label>按钮文案 <input v-model="sitePopup.button_text" /></label>
            <label>版本号（修改版本号可让所有访客再次弹出） <input v-model="sitePopup.version" /></label>
            <label style="flex-direction:row;align-items:center;gap:8px;margin-top:22px"><input v-model="sitePopup.enabled" type="checkbox" style="width:auto" /> 启用全站防失联弹窗</label>
          </div>
          <label style="display:block;margin-top:10px">公告内容（支持 HTML，可放永久回家页 / Telegram 群 / 通知）
            <textarea v-model="sitePopup.content_html" rows="3" />
          </label>
          <button class="btn primary sm" style="margin-top:10px" @click="saveSitePopupConfig">保存弹窗公告</button>
        </div>

        <div class="panel" style="margin-bottom:20px">
          <h3>SEO 友情链接管理（自动渲染于全站 Footer）</h3>
          <form class="inline-form" @submit.prevent="addFriendLink">
            <input v-model="linkForm.name" placeholder="站点名称" required />
            <input v-model="linkForm.url" placeholder="https://example.com" required />
            <input v-model.number="linkForm.sort_order" type="number" placeholder="排序" style="max-width:100px" />
            <button class="btn primary" type="submit">+ 添加友链</button>
          </form>
          <table class="table">
            <thead><tr><th>ID</th><th>名称</th><th>链接地址</th><th>排序</th><th>操作</th></tr></thead>
            <tbody>
              <tr v-for="fl in friendLinks" :key="fl.id">
                <td>#{{ fl.id }}</td><td><strong>{{ fl.name }}</strong></td><td class="mono">{{ fl.url }}</td><td>{{ fl.sort_order }}</td>
                <td><button class="btn danger sm" @click="removeFriendLink(fl.id)">删除</button></td>
              </tr>
              <tr v-if="!friendLinks.length"><td colspan="5" class="muted">暂无友情链接</td></tr>
            </tbody>
          </table>
        </div>

        <div class="panel">
          <h3>全局外部服务密钥（TMDB 刮削 / 易支付 / Stripe Webhook）</h3>
          <div class="form-grid">
            <label>TMDB API Key <input v-model="sysSettingsForm.tmdb_api_key" type="password" placeholder="填入后刮削可留空自动读取" /></label>
            <label>易支付网关地址 <input v-model="sysSettingsForm.epay_api_url" placeholder="https://pay.example.com" /></label>
            <label>易支付商户 PID <input v-model="sysSettingsForm.epay_pid" /></label>
            <label>易支付商户密钥 Key <input v-model="sysSettingsForm.epay_key" type="password" /></label>
            <label>Stripe Webhook Secret <input v-model="sysSettingsForm.stripe_webhook_secret" type="password" placeholder="whsec_..." /></label>
          </div>
          <button class="btn primary sm" style="margin-top:12px" @click="saveGlobalServiceKeys">保存密钥配置</button>
        </div>
      </section>

      <!-- Phase 3: Comments Moderation -->
      <section v-else-if="activeTab === 'comments'">
        <h1>影评与留言审核</h1>
        <table class="table">
          <thead><tr><th>ID</th><th>影片ID</th><th>昵称</th><th>评分</th><th>内容</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="c in comments" :key="c.id">
              <td>#{{ c.id }}</td>
              <td>{{ c.video_id ?? '求片留言' }}</td>
              <td>{{ c.author_name }}</td>
              <td>{{ c.rating || '-' }}</td>
              <td>{{ c.content }}</td>
              <td><button class="btn danger sm" @click="removeComment(c.id)">删除</button></td>
            </tr>
            <tr v-if="!comments.length"><td colspan="6" class="muted">暂无评论记录</td></tr>
          </tbody>
        </table>
      </section>
    </main>
  </div>

  <!-- Modal: Edit / Create Video -->
  <div v-if="editingVideo" class="modal-mask" @click.self="editingVideo = null">
    <div class="modal">
      <h2>{{ videoForm.id ? '编辑影片' : '新建影片' }}</h2>
      <div class="form-grid">
        <label>片名 <input v-model="videoForm.title" /></label>
        <label>分类
          <select v-model="videoForm.category_id">
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
        </label>
        <label>URL Slug（留空自动生成） <input v-model="videoForm.slug" /></label>
        <label>年份 <input v-model.number="videoForm.release_year" type="number" /></label>
        <label>地区 <input v-model="videoForm.region" /></label>
        <label>备注 <input v-model="videoForm.remarks" /></label>
        <label>评分 <input v-model.number="videoForm.rating" type="number" step="0.1" /></label>
        <label>海报 URL <input v-model="videoForm.poster_url" /></label>
        <label>周更排期（追番表）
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
        <label>单部点播价（分，0 为不单独售卖） <input v-model.number="videoForm.tvod_price_cents" type="number" min="0" /></label>
        <label>积分点播解锁价（积分，0 为不按积分收费） <input v-model.number="videoForm.points_play" type="number" min="0" /></label>
        <label>片名首字母索引 (A-Z / #) <input v-model="videoForm.letter" maxlength="1" placeholder="留空自动计算" /></label>
      </div>
      <div v-if="videoForm.id" class="inline-form" style="margin-top:12px">
        <input v-model="tmdbApiKey" placeholder="TMDB API Key（可选，留空读取系统配置）" />
        <button type="button" class="btn ghost" @click="scrapeVideoFromTMDB">TMDB 一键刮削海报与简介</button>
      </div>
      <label style="margin-top:10px;display:block">简介 <textarea v-model="videoForm.synopsis" rows="3" /></label>
      <div class="checks">
        <label><input v-model="videoForm.is_featured" type="checkbox" /> 首页轮播推荐</label>
        <label v-if="videoForm.id"><input v-model="videoForm.lock_manual_edits" type="checkbox" /> 锁定本次手动修改字段（防采集覆盖）</label>
      </div>
      <div class="actions">
        <button class="btn ghost" @click="editingVideo = null">取消</button>
        <button class="btn primary" @click="saveVideo">保存影片</button>
      </div>
    </div>
  </div>

  <!-- Modal: Normalized Episode Editor (supports external URL AND self-hosted MediaAsset binding) -->
  <div v-if="epModalVideo" class="modal-mask" @click.self="epModalVideo = null">
    <div class="modal wide">
      <h2>规范化剧集管理 — {{ epModalVideo.title }}</h2>
      <div class="inline-form">
        <select :value="selectedSourceId" @change="selectEpisodeSource(Number(($event.target as HTMLSelectElement).value))">
          <option v-for="ps in playSources" :key="ps.id" :value="ps.id">{{ ps.name }} ({{ ps.source_type }})</option>
        </select>
        <button class="btn ghost" @click="addEpisodeRow">+ 新增一集</button>
      </div>
      <div class="ep-rows">
        <div v-for="(ep, idx) in editableEpisodes" :key="idx" class="ep-row">
          <input v-model.number="ep.episode_no" type="number" style="width:65px" placeholder="集号" />
          <input v-model="ep.title" style="width:120px" placeholder="标题" />
          <select v-model="ep.asset_id" style="width:190px">
            <option :value="null">-- 外链模式 --</option>
            <option v-for="a in mediaAssets.filter((m) => m.transcode_status === 3)" :key="a.id" :value="a.id">
              自有媒资 #{{ a.id }} {{ a.title }}
            </option>
          </select>
          <input v-model="ep.play_url" style="flex:1" placeholder="外链 m3u8（绑定自有媒资时可留空）" />
          <label style="flex-direction:row;align-items:center;gap:4px;white-space:nowrap"><input v-model="ep.is_vip" type="checkbox" style="width:auto" />VIP</label>
          <input v-model.number="ep.preview_sec" type="number" style="width:78px" placeholder="试看秒" title="VIP 试看秒数" />
          <input v-model.number="ep.intro_end_sec" type="number" style="width:78px" placeholder="片头秒" title="片头结束秒数" />
          <label class="btn ghost sm" style="flex-direction:row;cursor:pointer">字幕<input type="file" accept=".vtt,.srt" style="display:none" @change="handleSubtitleUpload(ep.id, $event)" /></label>
          <button class="btn danger sm" @click="editableEpisodes.splice(idx, 1)">移除</button>
        </div>
        <p v-if="!editableEpisodes.length" class="muted">当前线路暂无剧集，点击“新增一集”添加</p>
      </div>
      <div class="actions">
        <button class="btn ghost" @click="epModalVideo = null">关闭</button>
        <button class="btn primary" @click="saveEpisodes">保存当前线路剧集</button>
      </div>
    </div>
  </div>

  <!-- Modal: MacCMS Category Mapping (with Smart Auto-Map) -->
  <div v-if="mappingSource" class="modal-mask" @click.self="mappingSource = null">
    <div class="modal wide">
      <div class="head-bar" style="margin-bottom:10px">
        <h2>绑定远端分类 — {{ mappingSource.name }}</h2>
        <button class="btn primary sm" @click="autoMapCurrentSource">智能一键匹配分类</button>
      </div>
      <div class="ep-rows">
        <div v-for="rc in remoteCats" :key="rc.type_id" class="ep-row">
          <span style="min-width:160px"><code>#{{ rc.type_id }}</code> {{ rc.type_name }}</span>
          <select v-model.number="mappingSelections[rc.type_id]" style="flex:1">
            <option :value="0">-- 跳过不采集 --</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">绑定至本地：{{ c.name }}</option>
          </select>
        </div>
        <p v-if="!remoteCats.length" class="muted">正在拉取远端分类或未返回分类列表...</p>
      </div>
      <div class="actions">
        <button class="btn ghost" @click="mappingSource = null">取消</button>
        <button class="btn primary" @click="saveMappings">保存映射规则</button>
      </div>
    </div>
  </div>

  <!-- Modal: Plugin JSON Config Editor -->
  <div v-if="configPlugin" class="modal-mask" @click.self="configPlugin = null">
    <div class="modal">
      <h2>插件配置 — {{ configPlugin.manifest.name }}</h2>
      <textarea v-model="pluginConfigText" rows="10" style="font-family:monospace" />
      <div class="actions" style="margin-top:14px">
        <button class="btn ghost" @click="configPlugin = null">取消</button>
        <button class="btn primary" @click="savePluginConfig">保存并热重载</button>
      </div>
    </div>
  </div>

  <!-- Modal: Live Resource Station Browser & Cherry-Pick Collector -->
  <div v-if="browseSource" class="modal-mask" @click.self="browseSource = null">
    <div class="modal wide">
      <h2>资源站实时预览与精准补片 — {{ browseSource.name }}</h2>
      <div class="inline-form">
        <input v-model="browseKeyword" placeholder="输入片名精准搜索资源站（如：沙丘）..." @keyup.enter="browsePage = 1; searchBrowseSource()" />
        <button class="btn ghost" @click="browsePage = 1; searchBrowseSource()">检索</button>
        <select v-model.number="browseTargetCat" style="max-width:160px">
          <option v-for="c in categories" :key="c.id" :value="c.id">入库至：{{ c.name }}</option>
        </select>
        <button class="btn primary" :disabled="!browseSelectedIds.length" @click="cherryPickSelected">精准采入 ({{ browseSelectedIds.length }})</button>
      </div>
      <div class="ep-rows">
        <div v-for="it in browseItems" :key="it.vod_id" class="ep-row">
          <input v-model="browseSelectedIds" type="checkbox" :value="it.vod_id" style="width:auto" />
          <span style="min-width:75px"><code>#{{ it.vod_id }}</code></span>
          <strong style="flex:1">{{ it.vod_name }}</strong>
          <span class="pill">{{ it.type_name }}</span>
          <span class="muted">{{ it.vod_year }} · {{ it.vod_remarks }}</span>
        </div>
        <p v-if="!browseItems.length" class="muted">暂无检索结果，输入关键词后点击检索</p>
      </div>
      <div class="actions" style="margin-top:12px">
        <button class="btn ghost" @click="browseSource = null">关闭</button>
      </div>
    </div>
  </div>

  <!-- Modal: Cloud-Disk & Magnet Downloads Editor -->
  <div v-if="dlModalVideo" class="modal-mask" @click.self="dlModalVideo = null">
    <div class="modal wide">
      <h2>网盘 / 磁力资源下载管理 — {{ dlModalVideo.title }}</h2>
      <div style="margin-bottom:10px">
        <button class="btn ghost sm" @click="addDownloadRow">+ 新增下载链接</button>
      </div>
      <div class="ep-rows">
        <div v-for="(dl, idx) in editableDownloads" :key="idx" class="ep-row">
          <select v-model="dl.provider" style="width:110px">
            <option value="quark">夸克网盘</option>
            <option value="baidu">百度网盘</option>
            <option value="aliyun">阿里云盘</option>
            <option value="magnet">磁力链接</option>
            <option value="direct">直链下载</option>
          </select>
          <input v-model="dl.title" style="width:150px" placeholder="资源名称（如 4K原盘）" />
          <input v-model="dl.download_url" style="flex:1" placeholder="网盘链接或 magnet:?xt=..." />
          <input v-model="dl.extract_code" style="width:90px" placeholder="提取码" />
          <input v-model="dl.file_size" style="width:90px" placeholder="体积如 8.5GB" />
          <button class="btn danger sm" @click="editableDownloads.splice(idx, 1)">移除</button>
        </div>
        <p v-if="!editableDownloads.length" class="muted">暂无网盘或磁力链接，点击上方按钮新增</p>
      </div>
      <div class="actions" style="margin-top:14px">
        <button class="btn ghost" @click="dlModalVideo = null">关闭</button>
        <button class="btn primary" @click="saveDownloads">保存下载资源</button>
      </div>
    </div>
  </div>

  <!-- Modal: MacCMS v10 Official Store Plugin Migrator Wizard -->
  <div v-if="showMigratorModal" class="modal-mask" @click.self="showMigratorModal = false">
    <div class="modal wide">
      <h2>苹果CMS v10 一键无损迁移向导（官方商店插件）</h2>
      <p class="muted" style="text-align:left;margin-bottom:12px">支持直连旧站 MySQL 或粘贴 JSON 导出包，自动拆分 <code>$$$/#/$</code> 为规范化剧集表。</p>
      <div class="form-grid">
        <label>苹果CMS MySQL DSN（如 user:pass@tcp(127.0.0.1:3306)/maccms?charset=utf8mb4）
          <input v-model="migratorForm.mysql_dsn" placeholder="直连 MySQL 时填写（留空则使用下方 JSON 快照）" />
        </label>
        <label>数据表前缀 <input v-model="migratorForm.table_prefix" placeholder="mac_" /></label>
      </div>
      <label style="display:block;margin-top:10px">或粘贴离线 JSON 导出包 (snapshot_json)
        <textarea v-model="migratorForm.snapshot_json" rows="5" style="font-family:monospace" placeholder='{"categories":[{"type_id":1,"type_name":"电影","type_en":"movies"}],"videos":[...]}' />
      </label>
      <div class="checks" style="margin-top:10px">
        <label><input v-model="migratorForm.dry_run" type="checkbox" /> 演练模式 Dry-Run（仅预览统计，不写入数据库）</label>
        <label><input v-model="migratorForm.migrate_users" type="checkbox" /> 同时迁移旧站会员账号与积分</label>
      </div>
      <div v-if="migratorResult" class="alert ok" style="margin-top:12px">
        模式：{{ migratorResult.mode }} ({{ migratorResult.dry_run ? '演练' : '正式写入' }}) ·
        分类 +{{ migratorResult.categories_imported }} ·
        新增影片 {{ migratorResult.videos_created }} ·
        更新影片 {{ migratorResult.videos_updated }} ·
        规范化剧集 {{ migratorResult.episodes_imported }} ·
        迁移会员 {{ migratorResult.users_imported }}
      </div>
      <div class="actions" style="margin-top:14px">
        <button class="btn ghost" @click="showMigratorModal = false">关闭</button>
        <button class="btn primary" @click="runMacCMSMigration">{{ migratorForm.dry_run ? '执行演练预览' : '开始正式迁移' }}</button>
      </div>
    </div>
  </div>
</template>
