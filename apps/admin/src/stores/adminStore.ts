import { computed, reactive, ref } from 'vue';
import {
  adminApi,
  getToken,
  setToken,
  type ActorProfileItem,
  type AdSlotItem,
  type AdminMemberItem,
  type AdminUser,
  type ArticleItem,
  type AuditLogItem,
  type CategoryItem,
  type CategoryTreeNode,
  type CollectLogItem,
  type CollectRules,
  type CollectSourceItem,
  type CommentItem,
  type DashboardStats,
  type DuplicateGroupItem,
  type FriendLinkItem,
  type GovernanceConfig,
  type GuestbookItem,
  type HealthLogItem,
  type HealthReport,
  type MediaAssetItem,
  type MemberGroupItem,
  type OrderItem,
  type PlaySourceItem,
  type PluginState,
  type PointLogItem,
  type RedeemCardItem,
  type SearchKeywordItem,
  type SEOTemplates,
  type SetupStatus,
  type SitePopupConfig,
  type StoreAppItem,
  type ThemeManifest,
  type TopicItem,
  type TOTPSetupInfo,
  type TranscodeJobItem,
  type VideoItem,
  type VideoReportItem,
} from '../api/client';
import { getNavItem, type DomainKey, type TabKey } from '../config/navigation';

export interface ToastItem {
  id: number;
  type: 'success' | 'error' | 'info';
  message: string;
}

const THEME_STORAGE_KEY = 'openvod_admin_theme';

// --- Reactive Global Store ---
export const uiTheme = ref<'light' | 'dark'>(
  (typeof localStorage !== 'undefined' && localStorage.getItem(THEME_STORAGE_KEY) === 'dark') ? 'dark' : 'light',
);
export const sidebarCollapsed = ref(false);
export const mobileMenuOpen = ref(false);
export const commandPaletteOpen = ref(false);
export const activeTab = ref<TabKey>('dashboard');
export const activeDomain = computed<DomainKey>(() => getNavItem(activeTab.value).domain);
export const refreshing = ref(false);
export const booting = ref(true);

// Toast Stack
export const toasts = ref<ToastItem[]>([]);
let toastSeq = 0;

export function pushToast(type: ToastItem['type'], message: string) {
  const id = ++toastSeq;
  toasts.value.push({ id, type, message });
  setTimeout(() => {
    toasts.value = toasts.value.filter((t) => t.id !== id);
  }, type === 'error' ? 5500 : 3800);
}

export function dismissToast(id: number) {
  toasts.value = toasts.value.filter((t) => t.id !== id);
}

export function toastSuccess(msg: string) {
  pushToast('success', msg);
}

export function toastError(err: unknown) {
  const msg = err instanceof Error ? err.message : String(err);
  pushToast('error', msg);
}

export function applyUITheme(mode: 'light' | 'dark') {
  uiTheme.value = mode;
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('data-theme', mode);
  }
  if (typeof localStorage !== 'undefined') {
    localStorage.setItem(THEME_STORAGE_KEY, mode);
  }
}

export function toggleUITheme() {
  applyUITheme(uiTheme.value === 'light' ? 'dark' : 'light');
}

export function navigate(tab: TabKey) {
  activeTab.value = tab;
  mobileMenuOpen.value = false;
  if (tab === 'duplicates') void scanDuplicates();
  if (tab === 'security') void load2FASetup();
}

// --- Core Auth & App Data ---
export const setupStatus = ref<SetupStatus>({
  installed: true,
  site_name: 'OpenVOD',
  admin_path: '/panel-openvod',
  db_driver: 'sqlite',
});
export const currentUser = ref<AdminUser | null>(null);
export const stats = ref<DashboardStats>({
  categories_total: 0,
  videos_total: 0,
  episodes_total: 0,
  media_assets: 0,
  collect_sources: 0,
});

export const categories = ref<CategoryItem[]>([]);
export const categoryTree = ref<CategoryTreeNode[]>([]);
export const catModelFilter = ref('');

export const videos = ref<VideoItem[]>([]);
export const videoSearch = ref('');
export const videoPage = ref(1);
export const videoTotal = ref(0);
export const videoTotalPages = ref(1);
export const videoFilterCat = ref(0);
export const videoFilterStatus = ref('');

export const playSources = ref<PlaySourceItem[]>([]);
export const collectSources = ref<CollectSourceItem[]>([]);
export const collectLogs = ref<CollectLogItem[]>([]);
export const collectRules = ref<CollectRules>({
  filter_keywords: [],
  replace_rules: [],
  update_fields: ['episodes', 'remarks', 'downloads'],
  min_year: 0,
  random_hits_min: 0,
  random_hits_max: 0,
  default_status: 1,
  sync_downloads: true,
  push_secret: '',
});

export const mediaAssets = ref<MediaAssetItem[]>([]);
export const transcodeJobs = ref<TranscodeJobItem[]>([]);
export const sseConnected = ref(false);
let sseAbort: AbortController | null = null;

export const availableThemes = ref<ThemeManifest[]>([]);
export const activeTheme = ref<ThemeManifest | null>(null);
export const themeForm = reactive<Record<string, unknown>>({});

export const pluginStates = ref<PluginState[]>([]);
export const storeApps = ref<StoreAppItem[]>([]);

export const comments = ref<CommentItem[]>([]);
export const cards = ref<RedeemCardItem[]>([]);
export const adSlots = ref<AdSlotItem[]>([]);
export const auditLogs = ref<AuditLogItem[]>([]);
export const totpInfo = ref<TOTPSetupInfo | null>(null);

export const topics = ref<TopicItem[]>([]);
export const orders = ref<OrderItem[]>([]);
export const healthLogs = ref<HealthLogItem[]>([]);
export const lastHealthReport = ref<HealthReport | null>(null);
export const hotSearches = ref<SearchKeywordItem[]>([]);
export const missingSearches = ref<SearchKeywordItem[]>([]);
export const duplicateGroups = ref<DuplicateGroupItem[]>([]);

export const articles = ref<ArticleItem[]>([]);
export const videoReports = ref<VideoReportItem[]>([]);
export const guestbooks = ref<GuestbookItem[]>([]);
export const friendLinks = ref<FriendLinkItem[]>([]);
export const sitePopup = reactive<SitePopupConfig>({
  enabled: false,
  title: '站点防失联公告',
  content_html: '',
  version: 'v1',
  button_text: '我知道了',
});

export const memberGroups = ref<MemberGroupItem[]>([]);
export const pointLogs = ref<PointLogItem[]>([]);
export const actorProfiles = ref<ActorProfileItem[]>([]);
export const seoTemplates = reactive<SEOTemplates>({
  home_title: '', home_keywords: '', home_description: '',
  category_title: '', category_keywords: '', category_description: '',
  detail_title: '', detail_keywords: '', detail_description: '',
  play_title: '', play_keywords: '', play_description: '',
  news_title: '', actor_title: '',
});

export const adminUsers = ref<AdminMemberItem[]>([]);
export const userSearch = ref('');
export const userFilterGroup = ref(0);
export const userFilterStatus = ref('');
export const userPage = ref(1);
export const userTotal = ref(0);
export const userTotalPages = ref(1);

export const governance = reactive<GovernanceConfig>({
  comment_enabled: true,
  comment_audit: false,
  comment_require_login: false,
  gbook_enabled: true,
  gbook_audit: false,
  gbook_require_login: false,
  allow_register: true,
  maintenance_mode: false,
  maintenance_notice: '系统正在例行维护升级，请稍后访问。',
  sensitive_words: [],
});

export const openReportsCount = computed(() => videoReports.value.filter((r) => r.status === 'open').length);
export const openGuestbookCount = computed(() => guestbooks.value.filter((g) => g.status === 'open').length);
export const pendingCommentsCount = computed(() => comments.value.filter((c) => c.status === 0).length);
export const runningJobsCount = computed(
  () =>
    collectLogs.value.filter((l) => l.status === 'running').length +
    transcodeJobs.value.filter((j) => j.status === 'running' || j.status === 'queued').length,
);

export function getTabBadge(tab: TabKey): number {
  if (tab === 'feedback') return openReportsCount.value + openGuestbookCount.value;
  if (tab === 'comments') return pendingCommentsCount.value;
  if (tab === 'media') return transcodeJobs.value.filter((j) => j.status === 'running').length;
  if (tab === 'collector') return collectLogs.value.filter((l) => l.status === 'running').length;
  return 0;
}

export function getDomainBadge(domain: DomainKey): number {
  if (domain === 'community') return openReportsCount.value + openGuestbookCount.value + pendingCommentsCount.value;
  if (domain === 'media_hub') return runningJobsCount.value;
  return 0;
}

export async function connectTranscodeSSE() {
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
    if (!sseAbort?.signal.aborted && getToken()) {
      setTimeout(() => void connectTranscodeSSE(), 5000);
    }
  }
}

export async function refreshAll() {
  refreshing.value = true;
  try {
    const [d, c, cTree, v, ps, cs, cl, ma, tj, th, pl, cmt, cd, ads, aud, st, tp, ord, hl, sa, cr, arts, reps, gbs, fls, pop, mgs, pls, acts, seoT, usrs, gov] =
      await Promise.all([
        adminApi.getDashboard(),
        adminApi.listCategories(),
        adminApi.listCategoryTree(catModelFilter.value),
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
        adminApi.listUsers(userSearch.value, userFilterGroup.value, userFilterStatus.value, userPage.value),
        adminApi.getGovernance(),
      ]);
    stats.value = d;
    categories.value = c.items ?? [];
    categoryTree.value = cTree.items ?? [];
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
    collectRules.value = cr;
    articles.value = arts.items ?? [];
    videoReports.value = reps.items ?? [];
    guestbooks.value = gbs.items ?? [];
    friendLinks.value = fls.items ?? [];
    Object.assign(sitePopup, pop);
    memberGroups.value = mgs.items ?? [];
    pointLogs.value = pls.items ?? [];
    actorProfiles.value = acts.items ?? [];
    Object.assign(seoTemplates, seoT);
    adminUsers.value = usrs.items ?? [];
    userTotal.value = usrs.total ?? adminUsers.value.length;
    userTotalPages.value = Math.max(1, usrs.total_pages ?? 1);
    Object.assign(governance, gov);
  } catch (err) {
    toastError(err);
  } finally {
    refreshing.value = false;
  }
}

export async function bootAdmin() {
  applyUITheme(uiTheme.value);
  booting.value = true;
  try {
    setupStatus.value = await adminApi.getSetupStatus();
    if (setupStatus.value.installed && getToken()) {
      currentUser.value = await adminApi.me();
      await refreshAll();
      void connectTranscodeSSE();
    }
  } catch {
    currentUser.value = null;
  } finally {
    booting.value = false;
  }
}

export function logoutAdmin() {
  if (sseAbort) sseAbort.abort();
  setToken('');
  currentUser.value = null;
}

export async function scanDuplicates() {
  try {
    const res = await adminApi.findDuplicateVideos();
    duplicateGroups.value = res.items ?? [];
  } catch (err) {
    toastError(err);
  }
}

export async function load2FASetup() {
  try {
    totpInfo.value = await adminApi.setup2FA();
  } catch (err) {
    toastError(err);
  }
}

export const originURL = typeof window !== 'undefined' ? window.location.origin : '';
