import { computed, reactive, ref } from 'vue';
import {
  adminApi,
  getToken,
  setToken,
  type ActorProfileItem,
  type AdSlotItem,
  type AdminMemberItem,
  type AdminUser,
  type AppClientConfig,
  type ArticleItem,
  type AuditLogItem,
  type CategoryItem,
  type CategoryTreeNode,
  type CollectLogItem,
  type CollectRules,
  type CollectSourceItem,
  type CommentItem,
  type DashboardDiagnostics,
  type DashboardStats,
  type DuplicateGroupItem,
  type FriendLinkItem,
  type GovernanceConfig,
  type GuestbookItem,
  type HealthLogItem,
  type HealthReport,
  type MediaAssetItem,
  type MemberGroupItem,
  type MetricsSummary,
  type OrderItem,
  type PlaySourceItem,
  type PluginState,
  type PointLogItem,
  type RedeemCardItem,
  type SearchKeywordItem,
  type SEOTemplates,
  type SetupStatus,
  type SiteConfig,
  type SitePopupConfig,
  type SMTPConfig,
  type StoreAppItem,
  type ThemeManifest,
  type TopicItem,
  type TOTPSetupInfo,
  type TranscodeJobItem,
  type VideoItem,
  type VideoReportItem,
} from '../api/client';
import { getNavItem, NAV_ITEMS, type DomainKey, type TabKey, type WorkspaceMode } from '../config/navigation';

export interface ToastItem {
  id: number;
  type: 'success' | 'error' | 'info';
  message: string;
}

const THEME_STORAGE_KEY = 'openvod_admin_theme';
const WORKSPACE_MODE_KEY = 'openvod_admin_mode';

// --- Global Confirm / Prompt Dialog State ---
export const confirmState = reactive({
  open: false,
  title: '',
  message: '',
  danger: false,
  confirmText: '确认',
  showInput: false,
  inputValue: '',
  inputPlaceholder: '',
});
let confirmResolver: ((res: { ok: boolean; value: string }) => void) | null = null;

export function confirmAction(opts: {
  title: string;
  message: string;
  danger?: boolean;
  confirmText?: string;
}): Promise<boolean> {
  return new Promise((resolve) => {
    confirmState.title = opts.title;
    confirmState.message = opts.message;
    confirmState.danger = Boolean(opts.danger);
    confirmState.confirmText = opts.confirmText || (opts.danger ? '确认删除' : '确认');
    confirmState.showInput = false;
    confirmState.inputValue = '';
    confirmState.open = true;
    confirmResolver = (r) => resolve(r.ok);
  });
}

export function promptInput(opts: {
  title: string;
  message: string;
  defaultValue?: string;
  placeholder?: string;
  confirmText?: string;
}): Promise<string | null> {
  return new Promise((resolve) => {
    confirmState.title = opts.title;
    confirmState.message = opts.message;
    confirmState.danger = false;
    confirmState.confirmText = opts.confirmText || '确定';
    confirmState.showInput = true;
    confirmState.inputValue = opts.defaultValue ?? '';
    confirmState.inputPlaceholder = opts.placeholder ?? '';
    confirmState.open = true;
    confirmResolver = (r) => resolve(r.ok ? r.value : null);
  });
}

export function resolveConfirm(ok: boolean) {
  const val = confirmState.inputValue;
  confirmState.open = false;
  if (confirmResolver) {
    const fn = confirmResolver;
    confirmResolver = null;
    fn({ ok, value: val });
  }
}

// --- Reactive UI & Hash Router State ---
function parseTabFromHash(): TabKey {
  if (typeof window === 'undefined') return 'dashboard';
  const raw = window.location.hash.replace(/^#\/?/, '').trim();
  if (!raw) return 'dashboard';
  const parts = raw.split('/');
  const candidate = (parts[parts.length - 1] || '') as TabKey;
  return NAV_ITEMS.some((n) => n.id === candidate) ? candidate : 'dashboard';
}

export const uiTheme = ref<'light' | 'dark'>(
  typeof localStorage !== 'undefined' && localStorage.getItem(THEME_STORAGE_KEY) === 'dark' ? 'dark' : 'light',
);
export const workspaceMode = ref<WorkspaceMode>(
  typeof localStorage !== 'undefined' && localStorage.getItem(WORKSPACE_MODE_KEY) === 'pro' ? 'pro' : 'clean',
);

export function setWorkspaceMode(mode: WorkspaceMode) {
  workspaceMode.value = mode;
  if (typeof localStorage !== 'undefined') {
    localStorage.setItem(WORKSPACE_MODE_KEY, mode);
  }
}

export function toggleWorkspaceMode() {
  setWorkspaceMode(workspaceMode.value === 'clean' ? 'pro' : 'clean');
}
export const sidebarCollapsed = ref(false);
export const mobileMenuOpen = ref(false);
export const commandPaletteOpen = ref(false);
export const activeTab = ref<TabKey>(parseTabFromHash());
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

// --- Core Auth & Scoped Lazy Data ---
export const setupStatus = ref<SetupStatus>({
  installed: true,
  site_name: 'OpenVOD',
  admin_path: '/panel-openvod',
  db_driver: 'sqlite',
});
export const currentUser = ref<AdminUser | null>(null);
export const isSuperAdmin = computed(() => currentUser.value?.role === 'super_admin');

export const stats = ref<DashboardStats>({
  categories_total: 0,
  videos_total: 0,
  episodes_total: 0,
  media_assets: 0,
  collect_sources: 0,
});
export const dashboardDiag = ref<DashboardDiagnostics | null>(null);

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
export const videoFilterSource = ref(0);
export const videoFilterPic = ref('');
export const videoSort = ref('updated');
export const videoRecycle = ref(false);
export const videoRecycleCount = ref(0);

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
export const adminAccounts = ref<AdminUser[]>([]);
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
export const siteConfig = reactive<SiteConfig>({
  site_name: 'OpenVOD',
  site_url: '',
  logo_url: '',
  favicon_url: '',
  icp_no: '',
  contact_email: '',
  head_code: '',
  footer_code: '',
  footer_copyright: '',
});
export const appConfig = reactive<AppClientConfig>({
  app_name: 'OpenVOD',
  latest_version: '2.2.0',
  min_version: '1.0.0',
  force_update: false,
  android_download_url: '',
  ios_download_url: '',
  release_notes: '',
  backup_domains: [],
  announcement: '',
  splash_image_url: '',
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

export const smtpConfig = reactive<SMTPConfig>({
  enabled: false,
  host: '',
  port: 465,
  username: '',
  password: '',
  from_name: 'OpenVOD 影院',
  from_email: '',
  use_tls: true,
  require_verify_on_register: false,
});
export const smtpHasPassword = ref(false);
export const metricsSummary = ref<MetricsSummary | null>(null);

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

// Track lazily loaded tabs so switching tabs only fetches what is needed
const loadedTabs = new Set<TabKey>();

export async function loadCore() {
  const [d, c, gov, reps, gbs, cmts] = await Promise.all([
    adminApi.getDashboard(),
    adminApi.listCategories(),
    adminApi.getGovernance(),
    adminApi.listReports(),
    adminApi.listGuestbook(),
    adminApi.listComments(),
  ]);
  stats.value = d;
  categories.value = c.items ?? [];
  Object.assign(governance, gov);
  videoReports.value = reps.items ?? [];
  guestbooks.value = gbs.items ?? [];
  comments.value = cmts.items ?? [];
}

export async function loadTabData(tab: TabKey, force = false) {
  if (!force && loadedTabs.has(tab)) return;
  try {
    switch (tab) {
      case 'dashboard': {
        const [d, diag, cTree, cl, sa, th, pl, ord, usrs, met] = await Promise.all([
          adminApi.getDashboard(),
          adminApi.getDashboardDiagnostics().catch(() => null),
          adminApi.listCategoryTree(''),
          adminApi.listCollectLogs(),
          adminApi.getSearchAnalytics(),
          adminApi.getThemes(),
          adminApi.listPlugins(),
          adminApi.listOrders(),
          adminApi.listUsers('', 0, '', 1),
          adminApi.getMetricsSummary(),
        ]);
        stats.value = d;
        dashboardDiag.value = diag;
        categoryTree.value = cTree.items ?? [];
        collectLogs.value = cl.items ?? [];
        hotSearches.value = sa.hot ?? [];
        missingSearches.value = sa.missing ?? [];
        availableThemes.value = th.available ?? [];
        activeTheme.value = th.active ?? null;
        pluginStates.value = pl.items ?? [];
        orders.value = ord.items ?? [];
        userTotal.value = usrs.total ?? 0;
        metricsSummary.value = met;
        break;
      }
      case 'insights': {
        const [hl, sa] = await Promise.all([adminApi.listHealthLogs(), adminApi.getSearchAnalytics()]);
        healthLogs.value = hl.items ?? [];
        hotSearches.value = sa.hot ?? [];
        missingSearches.value = sa.missing ?? [];
        break;
      }
      case 'videos': {
        const [v, ps, ma] = await Promise.all([
          adminApi.listVideos(videoSearch.value, videoPage.value, videoFilterCat.value, videoFilterStatus.value, {
            sourceId: videoFilterSource.value,
            pic: videoFilterPic.value,
            sort: videoSort.value,
            recycle: videoRecycle.value,
          }),
          adminApi.listPlaySources(),
          adminApi.listMediaAssets(),
        ]);
        videos.value = v.items ?? [];
        videoTotal.value = v.pagination?.total ?? videos.value.length;
        videoTotalPages.value = Math.max(1, v.pagination?.total_pages ?? 1);
        videoRecycleCount.value = v.recycle_count ?? 0;
        playSources.value = ps.items ?? [];
        mediaAssets.value = ma.items ?? [];
        break;
      }
      case 'categories': {
        const [c, cTree] = await Promise.all([
          adminApi.listCategories(),
          adminApi.listCategoryTree(catModelFilter.value),
        ]);
        categories.value = c.items ?? [];
        categoryTree.value = cTree.items ?? [];
        break;
      }
      case 'topics': {
        const tp = await adminApi.listTopics();
        topics.value = tp.items ?? [];
        break;
      }
      case 'actors': {
        const acts = await adminApi.listActors();
        actorProfiles.value = acts.items ?? [];
        break;
      }
      case 'articles': {
        const arts = await adminApi.listArticles();
        articles.value = arts.items ?? [];
        break;
      }
      case 'collector': {
        const [cs, cl, cr] = await Promise.all([
          adminApi.listCollectSources(),
          adminApi.listCollectLogs(),
          adminApi.getCollectRules(),
        ]);
        collectSources.value = cs.items ?? [];
        collectLogs.value = cl.items ?? [];
        collectRules.value = cr;
        break;
      }
      case 'duplicates': {
        await scanDuplicates();
        break;
      }
      case 'sources': {
        const ps = await adminApi.listPlaySources();
        playSources.value = ps.items ?? [];
        break;
      }
      case 'media': {
        const [ma, tj] = await Promise.all([adminApi.listMediaAssets(), adminApi.listTranscodeJobs()]);
        mediaAssets.value = ma.items ?? [];
        transcodeJobs.value = tj.items ?? [];
        break;
      }
      case 'users': {
        const [usrs, mgs] = await Promise.all([
          adminApi.listUsers(userSearch.value, userFilterGroup.value, userFilterStatus.value, userPage.value),
          adminApi.listMemberGroups(),
        ]);
        adminUsers.value = usrs.items ?? [];
        userTotal.value = usrs.total ?? adminUsers.value.length;
        userTotalPages.value = Math.max(1, usrs.total_pages ?? 1);
        memberGroups.value = mgs.items ?? [];
        break;
      }
      case 'groups': {
        const [mgs, pls, cTree] = await Promise.all([
          adminApi.listMemberGroups(),
          adminApi.listPointLogs(),
          adminApi.listCategoryTree(''),
        ]);
        memberGroups.value = mgs.items ?? [];
        pointLogs.value = pls.items ?? [];
        categoryTree.value = cTree.items ?? [];
        break;
      }
      case 'orders': {
        const ord = await adminApi.listOrders();
        orders.value = ord.items ?? [];
        break;
      }
      case 'cards': {
        const cd = await adminApi.listCards();
        cards.value = cd.items ?? [];
        break;
      }
      case 'ads': {
        const ads = await adminApi.listAds();
        adSlots.value = ads.items ?? [];
        break;
      }
      case 'feedback': {
        const [reps, gbs] = await Promise.all([adminApi.listReports(), adminApi.listGuestbook()]);
        videoReports.value = reps.items ?? [];
        guestbooks.value = gbs.items ?? [];
        break;
      }
      case 'comments': {
        const cmt = await adminApi.listComments();
        comments.value = cmt.items ?? [];
        break;
      }
      case 'seo_ops': {
        const seoT = await adminApi.getSEOTemplates();
        Object.assign(seoTemplates, seoT);
        break;
      }
      case 'operations': {
        const [sc, ac, gov, pop, fls] = await Promise.all([
          adminApi.getSiteConfig(),
          adminApi.getAppConfig(),
          adminApi.getGovernance(),
          adminApi.getSitePopup(),
          adminApi.listLinks(),
        ]);
        Object.assign(siteConfig, sc);
        Object.assign(appConfig, ac);
        Object.assign(governance, gov);
        Object.assign(sitePopup, pop);
        friendLinks.value = fls.items ?? [];
        if (isSuperAdmin.value) {
          const s = await adminApi.getSMTP();
          Object.assign(smtpConfig, s.config);
          smtpHasPassword.value = Boolean(s.has_password);
        }
        break;
      }
      case 'store': {
        const [st, pl] = await Promise.all([adminApi.listStorePlugins(), adminApi.listPlugins()]);
        storeApps.value = st.items ?? [];
        pluginStates.value = pl.items ?? [];
        break;
      }
      case 'plugins': {
        const pl = await adminApi.listPlugins();
        pluginStates.value = pl.items ?? [];
        break;
      }
      case 'themes': {
        const th = await adminApi.getThemes();
        availableThemes.value = th.available ?? [];
        activeTheme.value = th.active ?? null;
        Object.keys(themeForm).forEach((k) => delete themeForm[k]);
        Object.assign(themeForm, th.active_settings ?? {});
        break;
      }
      case 'security': {
        if (isSuperAdmin.value) {
          const [aud, adms, t2fa] = await Promise.all([
            adminApi.listAuditLogs(),
            adminApi.listAdmins(),
            adminApi.setup2FA(),
          ]);
          auditLogs.value = aud.items ?? [];
          adminAccounts.value = adms.items ?? [];
          totpInfo.value = t2fa;
        }
        break;
      }
    }
    loadedTabs.add(tab);
  } catch (err) {
    toastError(err);
  }
}

export function navigate(tab: TabKey, syncHash = true) {
  const nav = getNavItem(tab);
  if (workspaceMode.value === 'clean' && !nav.core) {
    setWorkspaceMode('pro');
    pushToast('info', `已自动切换为「完整模式」以打开 ${nav.label}`);
  }
  activeTab.value = tab;
  mobileMenuOpen.value = false;
  if (syncHash && typeof window !== 'undefined') {
    const targetHash = `#/${nav.domain}/${nav.id}`;
    if (window.location.hash !== targetHash) {
      window.location.hash = targetHash;
    }
  }
  if (currentUser.value) {
    void loadTabData(tab, tab === 'duplicates');
  }
}

// Targeted refresh for ONLY the currently active tab + lightweight dashboard badges
export async function refreshAll() {
  refreshing.value = true;
  try {
    await Promise.all([loadTabData(activeTab.value, true), loadCore()]);
  } catch (err) {
    toastError(err);
  } finally {
    refreshing.value = false;
  }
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
              void loadTabData('media', true);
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

let hashBound = false;
export async function bootAdmin() {
  applyUITheme(uiTheme.value);
  if (!hashBound && typeof window !== 'undefined') {
    hashBound = true;
    window.addEventListener('hashchange', () => {
      const next = parseTabFromHash();
      if (next !== activeTab.value) {
        navigate(next, false);
      }
    });
  }
  booting.value = true;
  try {
    setupStatus.value = await adminApi.getSetupStatus();
    if (setupStatus.value.installed && getToken()) {
      currentUser.value = await adminApi.me();
      activeTab.value = parseTabFromHash();
      await Promise.all([loadCore(), loadTabData(activeTab.value, true)]);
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
  loadedTabs.clear();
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
  if (!isSuperAdmin.value) return;
  try {
    totpInfo.value = await adminApi.setup2FA();
  } catch (err) {
    toastError(err);
  }
}

export const originURL = typeof window !== 'undefined' ? window.location.origin : '';
