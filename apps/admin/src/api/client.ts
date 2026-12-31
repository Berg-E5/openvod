export interface Envelope<T> {
  code: number;
  message: string;
  data: T;
}

export interface SetupStatus {
  installed: boolean;
  site_name: string;
  admin_path: string;
  db_driver: string;
}

export interface AdminUser {
  id: number;
  username: string;
  email: string;
  nickname: string;
  role: string;
}

export interface LoginResponse {
  access_token: string;
  expires_at: number;
  user: AdminUser;
}

export interface ThemeSettingField {
  key: string;
  label: string;
  type: 'string' | 'color' | 'number' | 'textarea' | 'boolean';
  default: unknown;
}

export interface ThemeManifest {
  id: string;
  name: string;
  version: string;
  engine: string;
  author: string;
  settings_schema: ThemeSettingField[];
}

export interface PluginManifest {
  id: string;
  name: string;
  version: string;
  runtime: string;
  entry: string;
  hooks?: string[];
  permissions?: {
    http_allowlist?: string[];
    kv_storage?: boolean;
    max_exec_ms?: number;
  };
}

export interface PluginState {
  manifest: PluginManifest;
  is_enabled: boolean;
  config_values: Record<string, unknown>;
}

export interface DashboardStats {
  categories_total: number;
  videos_total: number;
  episodes_total: number;
  media_assets: number;
  collect_sources: number;
  comments_total?: number;
  danmaku_total?: number;
  unused_cards?: number;
  cache_mode?: string;
  search_mode?: string;
  active_theme?: ThemeManifest;
  loaded_plugins?: PluginManifest[];
}

export interface DashboardOnboarding {
  has_site_brand: boolean;
  has_collect_sources: boolean;
  has_videos: boolean;
  has_optimized_sources: boolean;
  active_theme_id: string;
  site_name: string;
}

export interface DashboardDiagSummary {
  raw_play_sources: number;
  dead_play_sources: number;
  unprobed_play_sources: number;
  unmapped_collect_sources: number;
  no_episodes_videos: number;
  empty_poster_videos: number;
  open_reports: number;
  open_requests: number;
}

export interface DashboardAlert {
  id: string;
  severity: 'warning' | 'info';
  title: string;
  detail: string;
  action_label: string;
  action_type: 'smart_optimize' | 'navigate';
  target_tab: string;
}

export interface DashboardDiagnostics {
  onboarding: DashboardOnboarding;
  summary: DashboardDiagSummary;
  alerts: DashboardAlert[];
}

export interface SmartOptimizeItemResult {
  id: number;
  code: string;
  old_name: string;
  new_name: string;
  renamed: boolean;
  old_source_type: string;
  source_type: string;
  type_fixed: boolean;
  episode_count: number;
  sample_url?: string;
  health_status: 'healthy' | 'degraded' | 'dead' | 'empty' | 'untested';
  latency_ms: number;
  http_status: number;
  error_msg?: string;
  sort_order: number;
  is_enabled: boolean;
}

export interface SmartOptimizeReport {
  total: number;
  renamed: number;
  type_fixed: number;
  healthy: number;
  degraded: number;
  dead: number;
  empty: number;
  disabled: number;
  items: SmartOptimizeItemResult[];
}

export interface CategoryItem {
  id: number;
  parent_id: number;
  model_type?: string;
  name: string;
  slug: string;
  cover_url?: string;
  jump_url?: string;
  tpl_list?: string;
  tpl_detail?: string;
  tpl_play?: string;
  sort_order: number;
  is_visible: boolean;
  seo_title?: string;
  seo_keywords?: string;
  seo_description?: string;
  filter_schema?: Record<string, unknown>;
}

export interface CategoryTreeNode extends CategoryItem {
  item_count: number;
  children: CategoryTreeNode[];
}

export interface CategoryInlinePatch {
  id: number;
  sort_order: number;
  name: string;
  slug: string;
  is_visible: boolean;
  tpl_list: string;
  tpl_detail: string;
  tpl_play: string;
}

export interface AdminMemberItem {
  id: number;
  username: string;
  email: string;
  nickname: string;
  role: string;
  group_id: number;
  group_name: string;
  vip_level: number;
  vip_expire_at?: string | null;
  points: number;
  invite_code: string;
  referral_count: number;
  status: number;
  last_login_ip?: string;
  last_login_at?: string | null;
  created_at: string;
}

export interface GovernanceConfig {
  comment_enabled: boolean;
  comment_audit: boolean;
  comment_require_login: boolean;
  gbook_enabled: boolean;
  gbook_audit: boolean;
  gbook_require_login: boolean;
  allow_register: boolean;
  maintenance_mode: boolean;
  maintenance_notice: string;
  sensitive_words: string[];
}

export interface TestCollectResult {
  ok: boolean;
  protocol: string;
  latency_ms: number;
  category_count: number;
  message: string;
}

export interface VideoItem {
  id: number;
  category_id: number;
  category?: CategoryItem;
  slug: string;
  title: string;
  sub_title: string;
  poster_url: string;
  backdrop_url: string;
  synopsis: string;
  release_year: number;
  region: string;
  language: string;
  directors?: string[];
  actors?: string[];
  genres?: string[];
  remarks: string;
  rating: number;
  hits_total?: number;
  hits_day?: number;
  letter?: string;
  tmdb_id?: string;
  schedule_weekday?: number;
  tvod_price_cents?: number;
  points_play?: number;
  status: number;
  is_featured: boolean;
  locked_fields?: string[];
}

export interface SiteConfig {
  site_name: string;
  site_url: string;
  logo_url: string;
  favicon_url: string;
  icp_no: string;
  contact_email: string;
  head_code: string;
  footer_code: string;
  footer_copyright: string;
}

export interface DataReplaceResult {
  table: string;
  field: string;
  matched: number;
  updated: number;
  dry_run: boolean;
}

export interface ThemeFileEntry {
  path: string;
  size: number;
  mod_time: string;
}

export interface StoreAppItem {
  id: string;
  name: string;
  version: string;
  category: string;
  author: string;
  description: string;
  tags: string[];
  official: boolean;
  endpoint?: string;
  installed: boolean;
  is_enabled: boolean;
}

export interface TopicItem {
  id: number;
  slug: string;
  title: string;
  sub_title: string;
  cover_url: string;
  description: string;
  sort_order: number;
  is_visible: boolean;
  video_count: number;
  video_ids?: number[];
}

export interface OrderItem {
  id: number;
  order_no: string;
  user_id: number;
  product_type: string;
  product_id: number;
  product_name: string;
  value: number;
  amount_cents: number;
  gateway: string;
  trade_no: string;
  status: string;
  created_at: string;
  paid_at?: string;
}

export interface HealthLogItem {
  id: number;
  source_id: number;
  source_code: string;
  episode_id: number;
  play_url: string;
  http_status: number;
  latency_ms: number;
  is_alive: boolean;
  error_msg: string;
  checked_at: string;
}

export interface HealthReport {
  checked_total: number;
  alive_total: number;
  dead_total: number;
  sources: { source_id: number; source_code: string; checked: number; alive: number; dead: number; health_rate: number; avg_latency_ms: number }[];
  dead_links: HealthLogItem[];
}

export interface SearchKeywordItem {
  id: number;
  keyword: string;
  hit_count: number;
  last_results: number;
  last_searched_at: string;
}

export interface MigrationReport {
  mode: string;
  dry_run: boolean;
  categories_imported: number;
  videos_created: number;
  videos_updated: number;
  episodes_imported: number;
  users_imported: number;
  warnings?: string[];
}

export interface PlaySourceItem {
  id: number;
  code: string;
  name: string;
  source_type: string;
  parser_config?: Record<string, unknown>;
  sort_order: number;
  is_enabled: boolean;
  remarks: string;
}

export interface EpisodeItem {
  id?: number;
  episode_no: number;
  title: string;
  play_url: string;
  asset_id?: number | null;
  duration_sec?: number;
  intro_end_sec?: number;
  outro_start_sec?: number;
  is_vip?: boolean;
  preview_sec?: number;
  sort_order?: number;
}

export interface PlayLineGroup {
  source: PlaySourceItem;
  episodes: EpisodeItem[];
}

export interface CollectSourceItem {
  id: number;
  name: string;
  api_url: string;
  protocol: string;
  rate_limit_qps: number;
  cron_expr: string;
  is_enabled: boolean;
  sync_policy?: Record<string, unknown>;
  last_synced_at?: string;
  last_cursor?: string;
}

export interface VideoDownloadItem {
  id?: number;
  video_id?: number;
  provider: string;
  title: string;
  download_url: string;
  extract_code: string;
  file_size: string;
  sort_order?: number;
}

export interface CollectRules {
  filter_keywords: string[];
  replace_rules: string[];
  update_fields: string[];
  min_year: number;
  random_hits_min: number;
  random_hits_max: number;
  default_status: number;
  sync_downloads: boolean;
  push_secret: string;
}

export interface ArticleItem {
  id: number;
  slug: string;
  title: string;
  category: string;
  cover_url: string;
  summary: string;
  content_html: string;
  author: string;
  related_video_id?: number | null;
  hits: number;
  status: number;
  published_at: string;
}

export interface VideoReportItem {
  id: number;
  video_id: number;
  episode_id: number;
  video_title: string;
  source_code: string;
  reason: string;
  detail: string;
  status: string;
  admin_note: string;
  created_at: string;
}

export interface GuestbookItem {
  id: number;
  author_name: string;
  category: string;
  content: string;
  admin_reply: string;
  status: string;
  created_at: string;
}

export interface FriendLinkItem {
  id: number;
  name: string;
  url: string;
  logo_url: string;
  sort_order: number;
  is_enabled: boolean;
}

export interface SitePopupConfig {
  enabled: boolean;
  title: string;
  content_html: string;
  version: string;
  button_text: string;
}

export interface AppClientConfig {
  app_name: string;
  latest_version: string;
  min_version: string;
  force_update: boolean;
  android_download_url: string;
  ios_download_url: string;
  release_notes: string;
  backup_domains: string[];
  announcement: string;
  splash_image_url: string;
}

export interface DuplicateGroupItem {
  normalized_title: string;
  count: number;
  items: { id: number; title: string; slug: string; release_year: number; remarks: string; poster_url: string; hits_total: number; episode_count: number }[];
}

export interface RemotePreviewItem {
  vod_id: number;
  type_id: number;
  type_name: string;
  vod_name: string;
  vod_remarks: string;
  vod_year: string;
  vod_pic: string;
}

export interface MemberGroupItem {
  id: number;
  code: string;
  name: string;
  level: number;
  upgrade_points: number;
  points_day: number;
  points_week: number;
  points_month: number;
  points_year: number;
  valid_days: number;
  can_watch_vip: boolean;
  can_download: boolean;
  ad_free: boolean;
  trysee_sec: number;
  discount_pct: number;
  category_popedom?: Record<string, unknown>;
  is_enabled: boolean;
}

export interface PointLogItem {
  id: number;
  user_id: number;
  change_amount: number;
  balance_after: number;
  action: string;
  ref_id: string;
  remark: string;
  created_at: string;
}

export interface ActorProfileItem {
  id: number;
  name: string;
  english_name: string;
  letter: string;
  gender: string;
  region: string;
  profession: string;
  avatar_url: string;
  birthday: string;
  biography: string;
  tmdb_person_id: number;
  hits: number;
  favorites_count: number;
}

export interface SEOTemplates {
  home_title: string;
  home_keywords: string;
  home_description: string;
  category_title: string;
  category_keywords: string;
  category_description: string;
  detail_title: string;
  detail_keywords: string;
  detail_description: string;
  play_title: string;
  play_keywords: string;
  play_description: string;
  news_title: string;
  actor_title: string;
}

export interface RemoteCategory {
  type_id: string;
  type_name: string;
}

export interface CollectMappingItem {
  remote_type_id: string;
  remote_type_name: string;
  local_category_id: number;
}

export interface CollectLogItem {
  id: number;
  collect_source_id: number;
  trigger_type: string;
  hours_window: number;
  status: string;
  current_page: number;
  total_pages: number;
  created_count: number;
  updated_count: number;
  skipped_count: number;
  failed_count: number;
  error_summary: string;
  started_at: string;
  finished_at?: string;
}

export interface MediaAssetItem {
  id: number;
  title: string;
  file_hash: string;
  storage_driver: string;
  master_m3u8_key: string;
  poster_key: string;
  sprite_vtt_key: string;
  hls_key_id: string;
  video_codec: string;
  audio_codec: string;
  width: number;
  height: number;
  duration_sec: number;
  file_size: number;
  transcode_status: number; // 0:uploading 1:queued 2:processing 3:ready 4:failed
  created_at: string;
}

export interface TranscodeJobItem {
  id: number;
  asset_id: number;
  preset: string;
  encrypt_hls: boolean;
  generate_sprite: boolean;
  status: string;
  progress_pct: number;
  error_message: string;
  created_at: string;
}

export interface InitUploadResponse {
  instant: boolean;
  mode: 'instant' | 'local_chunk' | 's3_direct';
  upload_id?: string;
  upload_url?: string;
  chunk_size?: number;
  asset: MediaAssetItem;
}

export interface CommentItem {
  id: number;
  video_id?: number | null;
  author_name: string;
  content: string;
  rating: number;
  status: number;
  created_at: string;
}

export interface RedeemCardItem {
  id: number;
  code: string;
  card_type: string;
  value: number;
  batch_no: string;
  used_by?: number | null;
  used_at?: string | null;
  created_at: string;
}

export interface AdSlotItem {
  slot_key: string;
  name: string;
  html_code: string;
  is_enabled: boolean;
  updated_at: string;
}

export interface AuditLogItem {
  id: number;
  user_id: number;
  username: string;
  action: string;
  target: string;
  ip: string;
  detail: string;
  created_at: string;
}

export interface TOTPSetupInfo {
  secret: string;
  otpauth_uri: string;
  enabled: boolean;
}

export interface SMTPConfig {
  enabled: boolean;
  host: string;
  port: number;
  username: string;
  password: string;
  from_name: string;
  from_email: string;
  use_tls: boolean;
  require_verify_on_register: boolean;
}

export interface MetricsSummary {
  requests_total: number;
  avg_latency_ms: number;
  cache_hits: number;
  cache_misses: number;
  cache_hit_rate_pct: number;
  goroutines: number;
  mem_alloc_mb: number;
  uptime_sec: number;
  dead_links_total: number;
  transcode_pending: number;
}

const TOKEN_KEY = 'openvod_admin_token';

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || '';
}

export function setToken(token: string) {
  if (token) localStorage.setItem(TOKEN_KEY, token);
  else localStorage.removeItem(TOKEN_KEY);
}

async function apiFetch<T>(path: string, init?: RequestInit, auth = true): Promise<T> {
  const headers: Record<string, string> = {
    ...((init?.headers as Record<string, string>) || {}),
  };
  if (!(init?.body instanceof FormData) && !(init?.body instanceof Blob) && !(init?.body instanceof ArrayBuffer)) {
    headers['Content-Type'] = headers['Content-Type'] || 'application/json';
  }
  if (auth) {
    const token = getToken();
    if (token) headers['Authorization'] = `Bearer ${token}`;
  }
  const res = await fetch(`/api/v1${path}`, { ...init, headers });
  const body = (await res.json().catch(() => null)) as Envelope<T> | null;

  if (res.status === 401 && auth) {
    setToken('');
    throw new Error(body?.message || '登录已失效，请重新登录');
  }
  if (!res.ok || !body || body.code !== 0) {
    throw new Error(body?.message || `HTTP ${res.status}`);
  }
  return body.data;
}

export const adminApi = {
  // Setup & Auth
  getSetupStatus: () => apiFetch<SetupStatus>('/setup/status', undefined, false),
  testDB: (driver: string, dsn: string) =>
    apiFetch<{ connected: boolean }>('/setup/test-db', { method: 'POST', body: JSON.stringify({ driver, dsn }) }, false),
  install: (payload: Record<string, string>) =>
    apiFetch<SetupStatus>('/setup/install', { method: 'POST', body: JSON.stringify(payload) }, false),
  login: (identifier: string, password: string, totp_code = '') =>
    apiFetch<LoginResponse>('/auth/login', { method: 'POST', body: JSON.stringify({ identifier, password, totp_code }) }, false),
  me: () => apiFetch<AdminUser>('/auth/me'),

  // Dashboard & V2.1 Smart Diagnostics
  getDashboard: () => apiFetch<DashboardStats>('/admin/dashboard'),
  getDashboardDiagnostics: () => apiFetch<DashboardDiagnostics>('/admin/dashboard/diagnostics'),

  // Categories (V1.4 MacCMS-Grade Tree, Edit, Inline Batch Save, Transfer Data, Status Toggle)
  listCategories: () => apiFetch<{ items: CategoryItem[] }>('/admin/categories'),
  listCategoryTree: (modelType = '') =>
    apiFetch<{ items: CategoryTreeNode[] }>(`/admin/categories/tree${modelType ? '?model_type=' + encodeURIComponent(modelType) : ''}`),
  createCategory: (payload: Partial<CategoryItem>) =>
    apiFetch<CategoryItem>('/admin/categories', { method: 'POST', body: JSON.stringify(payload) }),
  updateCategory: (id: number, payload: Partial<CategoryItem>) =>
    apiFetch<CategoryItem>(`/admin/categories/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  batchUpdateCategories: (items: CategoryInlinePatch[]) =>
    apiFetch<{ updated: number }>('/admin/categories/batch', { method: 'PUT', body: JSON.stringify({ items }) }),
  transferCategoryData: (from_ids: number[], target_id: number) =>
    apiFetch<{ moved_videos: number }>('/admin/categories/transfer', { method: 'POST', body: JSON.stringify({ from_ids, target_id }) }),
  setCategoriesStatus: (ids: number[], is_visible: boolean) =>
    apiFetch<{ affected: number }>('/admin/categories/status', { method: 'PUT', body: JSON.stringify({ ids, is_visible }) }),
  deleteCategory: (id: number) => apiFetch<{ deleted: number }>(`/admin/categories/${id}`, { method: 'DELETE' }),

  // Videos, Episodes & V2.0 Recycle Bin / Rich Filters
  listVideos: (
    q = '',
    page = 1,
    categoryId = 0,
    status = '',
    opts?: { sourceId?: number; pic?: string; sort?: string; recycle?: boolean },
  ) => {
    const params = new URLSearchParams({ q, page: String(page), page_size: '20' });
    if (categoryId > 0) params.set('category_id', String(categoryId));
    if (status !== '') params.set('status', status);
    if (opts?.sourceId) params.set('source_id', String(opts.sourceId));
    if (opts?.pic) params.set('pic', opts.pic);
    if (opts?.sort) params.set('sort', opts.sort);
    if (opts?.recycle) params.set('recycle', '1');
    return apiFetch<{
      items: VideoItem[];
      pagination: { page: number; total: number; total_pages: number };
      recycle_count?: number;
    }>(`/admin/videos?${params.toString()}`);
  },
  restoreVideos: (ids: number[]) =>
    apiFetch<{ restored: number }>('/admin/videos/restore', { method: 'POST', body: JSON.stringify({ ids }) }),
  purgeVideos: (ids: number[], all = false) =>
    apiFetch<{ purged: number }>('/admin/videos/purge', { method: 'POST', body: JSON.stringify({ ids, all }) }),
  batchVideosByFilter: (payload: Record<string, unknown>) =>
    apiFetch<{ matched: number; affected: number; dry_run: boolean }>('/admin/videos/batch-by-filter', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  createVideo: (payload: Partial<VideoItem>) =>
    apiFetch<VideoItem>('/admin/videos', { method: 'POST', body: JSON.stringify(payload) }),
  updateVideo: (id: number, payload: Record<string, unknown>) =>
    apiFetch<VideoItem>(`/admin/videos/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteVideo: (id: number) => apiFetch<{ deleted: number }>(`/admin/videos/${id}`, { method: 'DELETE' }),
  getVideoEpisodes: (videoId: number) =>
    apiFetch<{ play_lines: PlayLineGroup[] }>(`/admin/videos/${videoId}/episodes`),
  saveVideoEpisodes: (videoId: number, sourceId: number, episodes: EpisodeItem[]) =>
    apiFetch<{ saved: boolean }>(`/admin/videos/${videoId}/episodes`, {
      method: 'PUT',
      body: JSON.stringify({ source_id: sourceId, episodes }),
    }),

  // Play Sources + V2.0 Batch Maintenance & Sort
  listPlaySources: () => apiFetch<{ items: PlaySourceItem[] }>('/admin/play-sources'),
  createPlaySource: (payload: Partial<PlaySourceItem>) =>
    apiFetch<PlaySourceItem>('/admin/play-sources', { method: 'POST', body: JSON.stringify(payload) }),
  updatePlaySource: (id: number, payload: Partial<PlaySourceItem>) =>
    apiFetch<PlaySourceItem>(`/admin/play-sources/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deletePlaySource: (id: number) => apiFetch<{ deleted: number }>(`/admin/play-sources/${id}`, { method: 'DELETE' }),
  batchPlaySources: (payload: { ids: number[]; action: string; primary_parser?: string; backup_parser?: string; source_type?: string }) =>
    apiFetch<{ affected: number }>('/admin/play-sources/batch', { method: 'POST', body: JSON.stringify(payload) }),
  savePlaySourcesSort: (items: { id: number; sort_order: number }[]) =>
    apiFetch<{ updated: number }>('/admin/play-sources/sort', { method: 'PUT', body: JSON.stringify({ items }) }),
  smartOptimizePlaySources: (payload?: {
    auto_rename?: boolean;
    auto_probe?: boolean;
    auto_sort?: boolean;
    auto_disable_dead?: boolean;
  }) =>
    apiFetch<SmartOptimizeReport>('/admin/play-sources/smart-optimize', {
      method: 'POST',
      body: JSON.stringify(payload ?? {}),
    }),

  // MacCMS Collector
  listCollectSources: () => apiFetch<{ items: CollectSourceItem[] }>('/admin/collect/sources'),
  createCollectSource: (payload: Partial<CollectSourceItem>) =>
    apiFetch<CollectSourceItem>('/admin/collect/sources', { method: 'POST', body: JSON.stringify(payload) }),
  updateCollectSource: (id: number, payload: Partial<CollectSourceItem>) =>
    apiFetch<CollectSourceItem>(`/admin/collect/sources/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  testCollectSource: (api_url: string, attach_param = '') =>
    apiFetch<TestCollectResult>('/admin/collect/test', { method: 'POST', body: JSON.stringify({ api_url, attach_param }) }),
  deleteCollectSource: (id: number) =>
    apiFetch<{ deleted: number }>(`/admin/collect/sources/${id}`, { method: 'DELETE' }),
  fetchRemoteCategories: (id: number) =>
    apiFetch<{ items: RemoteCategory[] }>(`/admin/collect/sources/${id}/remote-categories`),
  getMappings: (id: number) =>
    apiFetch<{ items: CollectMappingItem[] }>(`/admin/collect/sources/${id}/mappings`),
  saveMappings: (id: number, mappings: CollectMappingItem[]) =>
    apiFetch<{ saved: number }>(`/admin/collect/sources/${id}/mappings`, {
      method: 'PUT',
      body: JSON.stringify({ mappings }),
    }),
  runCollect: (id: number, hours: number, startPage = 1, remoteTypeId = '') =>
    apiFetch<CollectLogItem>(`/admin/collect/sources/${id}/run`, {
      method: 'POST',
      body: JSON.stringify({ hours, start_page: startPage, remote_type_id: remoteTypeId }),
    }),
  runCollectAll: (hours = 24) =>
    apiFetch<{ started: number; logs: CollectLogItem[] }>('/admin/collect/run-all', {
      method: 'POST',
      body: JSON.stringify({ hours }),
    }),
  syncCollectCategories: (id: number) =>
    apiFetch<{ created_categories: number; mapped_count: number; mappings: CollectMappingItem[] }>(
      `/admin/collect/sources/${id}/sync-categories`,
      { method: 'POST' },
    ),
  cancelCollect: (logId: number) =>
    apiFetch<{ cancelled: boolean }>(`/admin/collect/logs/${logId}/cancel`, { method: 'POST' }),
  listCollectLogs: () => apiFetch<{ items: CollectLogItem[] }>('/admin/collect/logs'),

  // Phase 2: Media Upload & FFmpeg Transcode
  initUpload: (payload: Record<string, unknown>) =>
    apiFetch<InitUploadResponse>('/admin/media/upload/init', { method: 'POST', body: JSON.stringify(payload) }),
  uploadChunk: (uploadId: string, index: number, chunk: Blob) =>
    apiFetch<{ chunk: number; received: boolean }>(
      `/admin/media/upload/${encodeURIComponent(uploadId)}/chunk?index=${index}`,
      { method: 'PUT', body: chunk, headers: { 'Content-Type': 'application/octet-stream' } },
    ),
  completeUpload: (uploadId: string, totalChunks: number) =>
    apiFetch<TranscodeJobItem>('/admin/media/upload/complete', {
      method: 'POST',
      body: JSON.stringify({ upload_id: uploadId, total_chunks: totalChunks }),
    }),
  listMediaAssets: () => apiFetch<{ items: MediaAssetItem[] }>('/admin/media/assets'),
  listTranscodeJobs: () => apiFetch<{ items: TranscodeJobItem[] }>('/admin/transcode/jobs'),
  retranscodeAsset: (id: number, preset: string, encryptHls: boolean, generateSprite: boolean) =>
    apiFetch<TranscodeJobItem>(`/admin/media/assets/${id}/retranscode`, {
      method: 'POST',
      body: JSON.stringify({ preset, encrypt_hls: encryptHls, generate_sprite: generateSprite }),
    }),
  deleteMediaAsset: (id: number) => apiFetch<{ deleted: number }>(`/admin/media/assets/${id}`, { method: 'DELETE' }),

  // Phase 3: Themes ZIP Upload & Settings
  getThemes: () =>
    apiFetch<{ active?: ThemeManifest; active_settings?: Record<string, unknown>; available: ThemeManifest[] }>(
      '/admin/themes',
    ),
  uploadThemeZip: (file: File) => {
    const fd = new FormData();
    fd.append('file', file);
    return apiFetch<ThemeManifest>('/admin/themes/upload', { method: 'POST', body: fd });
  },
  activateTheme: (id: string) => apiFetch<{ active_theme: string }>(`/admin/themes/${id}/activate`, { method: 'POST' }),
  saveThemeSettings: (id: string, values: Record<string, unknown>) =>
    apiFetch<{ settings: Record<string, unknown> }>(`/admin/themes/${id}/settings`, {
      method: 'PUT',
      body: JSON.stringify(values),
    }),

  // Phase 3: Plugins Lifecycle
  listPlugins: () => apiFetch<{ items: PluginState[] }>('/admin/plugins'),
  uploadPluginZip: (file: File) => {
    const fd = new FormData();
    fd.append('file', file);
    return apiFetch<PluginManifest>('/admin/plugins/upload', { method: 'POST', body: fd });
  },
  togglePlugin: (id: string, enabled: boolean) =>
    apiFetch<{ id: string; is_enabled: boolean }>(`/admin/plugins/${id}/toggle`, {
      method: 'POST',
      body: JSON.stringify({ enabled }),
    }),
  updatePluginConfig: (id: string, cfg: Record<string, unknown>) =>
    apiFetch<{ saved: boolean }>(`/admin/plugins/${id}/config`, { method: 'PUT', body: JSON.stringify(cfg) }),

  // Phase 3 & V1.4: Comments Approval & UGC Governance
  listComments: () => apiFetch<{ items: CommentItem[] }>('/admin/comments'),
  approveComment: (id: number) => apiFetch<{ approved: number }>(`/admin/comments/${id}/approve`, { method: 'POST' }),
  deleteComment: (id: number) => apiFetch<{ deleted: number }>(`/admin/comments/${id}`, { method: 'DELETE' }),
  getGovernance: () => apiFetch<GovernanceConfig>('/admin/governance'),
  saveGovernance: (cfg: GovernanceConfig) =>
    apiFetch<GovernanceConfig>('/admin/governance', { method: 'PUT', body: JSON.stringify(cfg) }),

  // V1.4: Admin Member Management (MacCMS user/index + user/info)
  listUsers: (q = '', groupId = 0, status = '', page = 1) => {
    const params = new URLSearchParams({ q, page: String(page), page_size: '20' });
    if (groupId > 0) params.set('group_id', String(groupId));
    if (status !== '') params.set('status', status);
    return apiFetch<{ items: AdminMemberItem[]; page: number; page_size: number; total: number; total_pages: number }>(
      `/admin/users?${params.toString()}`,
    );
  },
  updateUser: (id: number, payload: Record<string, unknown>) =>
    apiFetch<AdminMemberItem>(`/admin/users/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  setUserStatus: (id: number, status: number) =>
    apiFetch<{ id: number; status: number }>(`/admin/users/${id}/status`, { method: 'PUT', body: JSON.stringify({ status }) }),
  deleteUser: (id: number) => apiFetch<{ deleted: number }>(`/admin/users/${id}`, { method: 'DELETE' }),

  // V1.0 GA: Subtitles, Redeem Cards, Ad Slots, 2FA, Audit Logs
  uploadSubtitle: (episodeId: number, file: File, lang = 'zh-CN', label = '简体中文') => {
    const fd = new FormData();
    fd.append('file', file);
    fd.append('lang', lang);
    fd.append('label', label);
    return apiFetch<{ lang: string; label: string; url: string }>(`/admin/episodes/${episodeId}/subtitles`, {
      method: 'POST',
      body: fd,
    });
  },
  listCards: () => apiFetch<{ items: RedeemCardItem[] }>('/admin/cards'),
  generateCards: (payload: { card_type: string; value: number; count: number; prefix: string }) =>
    apiFetch<{ items: RedeemCardItem[] }>('/admin/cards/generate', { method: 'POST', body: JSON.stringify(payload) }),
  deleteCard: (id: number) => apiFetch<{ deleted: number }>(`/admin/cards/${id}`, { method: 'DELETE' }),

  listAds: () => apiFetch<{ items: AdSlotItem[] }>('/admin/ads'),
  saveAdSlot: (slotKey: string, payload: { name: string; html_code: string; is_enabled: boolean }) =>
    apiFetch<AdSlotItem>(`/admin/ads/${encodeURIComponent(slotKey)}`, { method: 'PUT', body: JSON.stringify(payload) }),

  setup2FA: () => apiFetch<TOTPSetupInfo>('/admin/security/2fa/setup'),
  enable2FA: (code: string) =>
    apiFetch<{ enabled: boolean }>('/admin/security/2fa/enable', { method: 'POST', body: JSON.stringify({ code }) }),
  disable2FA: (code: string) =>
    apiFetch<{ enabled: boolean }>('/admin/security/2fa/disable', { method: 'POST', body: JSON.stringify({ code }) }),
  changePassword: (old_password: string, new_password: string) =>
    apiFetch<{ updated: boolean }>('/admin/security/password', {
      method: 'PUT',
      body: JSON.stringify({ old_password, new_password }),
    }),
  listAuditLogs: () => apiFetch<{ items: AuditLogItem[] }>('/admin/audit-logs'),

  // V1.1: Official Plugin Store, TMDB Scraper, Topics, Orders, Dead-Link Health & Hot/Missing Searches
  listStorePlugins: () => apiFetch<{ items: StoreAppItem[] }>('/admin/store/plugins'),
  installStorePlugin: (id: string) =>
    apiFetch<PluginManifest>(`/admin/store/plugins/${encodeURIComponent(id)}/install`, { method: 'POST' }),
  uninstallPlugin: (id: string) =>
    apiFetch<{ uninstalled: string }>(`/admin/plugins/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  callPluginAdmin: <T>(id: string, subPath: string, payload?: Record<string, unknown>) =>
    apiFetch<T>(`/admin/plugins/${encodeURIComponent(id)}/call/${subPath.replace(/^\//, '')}`, {
      method: payload ? 'POST' : 'GET',
      body: payload ? JSON.stringify(payload) : undefined,
    }),

  scrapeTMDB: (videoId: number, payload: { api_key?: string; query?: string; media_type?: string; lock_all?: boolean }) =>
    apiFetch<VideoItem>(`/admin/videos/${videoId}/scrape-tmdb`, { method: 'POST', body: JSON.stringify(payload) }),

  listTopics: () => apiFetch<{ items: TopicItem[] }>('/admin/topics'),
  createTopic: (payload: Partial<TopicItem>) =>
    apiFetch<TopicItem>('/admin/topics', { method: 'POST', body: JSON.stringify(payload) }),
  updateTopic: (id: number, payload: Partial<TopicItem>) =>
    apiFetch<TopicItem>(`/admin/topics/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteTopic: (id: number) => apiFetch<{ deleted: number }>(`/admin/topics/${id}`, { method: 'DELETE' }),
  setTopicVideos: (id: number, videoIds: number[]) =>
    apiFetch<{ saved: number }>(`/admin/topics/${id}/videos`, { method: 'PUT', body: JSON.stringify({ video_ids: videoIds }) }),

  runHealthProbe: (limit = 40) =>
    apiFetch<HealthReport>('/admin/health/probe', { method: 'POST', body: JSON.stringify({ limit }) }),
  listHealthLogs: () => apiFetch<{ items: HealthLogItem[] }>('/admin/health/logs'),
  getSearchAnalytics: () => apiFetch<{ hot: SearchKeywordItem[]; missing: SearchKeywordItem[] }>('/admin/analytics/searches'),

  listOrders: () => apiFetch<{ items: OrderItem[] }>('/admin/orders'),
  markOrderPaid: (orderNo: string) =>
    apiFetch<OrderItem>(`/admin/orders/${encodeURIComponent(orderNo)}/mark-paid`, { method: 'POST' }),

  saveSetting: (group_name: string, key_name: string, value: unknown, is_secret = false) =>
    apiFetch<unknown>('/admin/settings', {
      method: 'PUT',
      body: JSON.stringify({ group_name, key_name, value, is_secret }),
    }),

  // V1.2: MacCMS Parity Operations (Batch, Downloads, Collector Rules, Articles, Reports, Guestbook, Links, Popup)
  batchVideos: (payload: Record<string, unknown>) =>
    apiFetch<{ affected: number }>('/admin/videos/batch', { method: 'POST', body: JSON.stringify(payload) }),
  listVideoDownloads: (videoId: number) =>
    apiFetch<{ items: VideoDownloadItem[] }>(`/admin/videos/${videoId}/downloads`),
  saveVideoDownloads: (videoId: number, items: VideoDownloadItem[]) =>
    apiFetch<{ saved: number }>(`/admin/videos/${videoId}/downloads`, {
      method: 'PUT',
      body: JSON.stringify({ items }),
    }),

  getCollectRules: () => apiFetch<CollectRules>('/admin/collect/rules'),
  saveCollectRules: (rules: CollectRules) =>
    apiFetch<CollectRules>('/admin/collect/rules', { method: 'PUT', body: JSON.stringify(rules) }),

  listArticles: () => apiFetch<{ items: ArticleItem[] }>('/admin/articles'),
  createArticle: (payload: Partial<ArticleItem>) =>
    apiFetch<ArticleItem>('/admin/articles', { method: 'POST', body: JSON.stringify(payload) }),
  updateArticle: (id: number, payload: Partial<ArticleItem>) =>
    apiFetch<ArticleItem>(`/admin/articles/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteArticle: (id: number) => apiFetch<{ deleted: number }>(`/admin/articles/${id}`, { method: 'DELETE' }),

  listReports: () => apiFetch<{ items: VideoReportItem[] }>('/admin/reports'),
  resolveReport: (id: number, status: string, admin_note = '') =>
    apiFetch<VideoReportItem>(`/admin/reports/${id}`, {
      method: 'PUT',
      body: JSON.stringify({ status, admin_note }),
    }),

  listGuestbook: () => apiFetch<{ items: GuestbookItem[] }>('/admin/gbook'),
  replyGuestbook: (id: number, reply: string, status = 'fulfilled') =>
    apiFetch<GuestbookItem>(`/admin/gbook/${id}/reply`, {
      method: 'PUT',
      body: JSON.stringify({ reply, status }),
    }),
  deleteGuestbook: (id: number) => apiFetch<{ deleted: number }>(`/admin/gbook/${id}`, { method: 'DELETE' }),

  listLinks: () => apiFetch<{ items: FriendLinkItem[] }>('/admin/links'),
  createLink: (payload: Partial<FriendLinkItem>) =>
    apiFetch<FriendLinkItem>('/admin/links', { method: 'POST', body: JSON.stringify(payload) }),
  deleteLink: (id: number) => apiFetch<{ deleted: number }>(`/admin/links/${id}`, { method: 'DELETE' }),

  getSitePopup: () => apiFetch<SitePopupConfig>('/admin/site/popup'),
  saveSitePopup: (cfg: SitePopupConfig) =>
    apiFetch<SitePopupConfig>('/admin/site/popup', { method: 'PUT', body: JSON.stringify(cfg) }),

  // V1.3: Deep Design APIs (Duplicate Merge, Collector Cherry-Pick/Auto-Map, Member Groups, Point Logs, Actors, SEO Templates, Ops)
  findDuplicateVideos: () => apiFetch<{ items: DuplicateGroupItem[] }>('/admin/videos/duplicates'),
  mergeDuplicateVideos: (keep_id: number, drop_ids: number[]) =>
    apiFetch<{ keep_id: number; merged_videos: number; moved_episodes: number }>('/admin/videos/merge', {
      method: 'POST',
      body: JSON.stringify({ keep_id, drop_ids }),
    }),

  browseRemoteSource: (sourceId: number, wd = '', pg = 1, t = '') => {
    const params = new URLSearchParams({ wd, pg: String(pg) });
    if (t) params.set('t', t);
    return apiFetch<{ page: number; pagecount: number; total: number; items: RemotePreviewItem[] }>(
      `/admin/collect/sources/${sourceId}/browse?${params.toString()}`,
    );
  },
  cherryPickSource: (sourceId: number, ids: number[], local_category_id: number) =>
    apiFetch<{ created: number; updated: number; skipped: number }>(`/admin/collect/sources/${sourceId}/cherry-pick`, {
      method: 'POST',
      body: JSON.stringify({ ids, local_category_id }),
    }),
  autoMapSource: (sourceId: number) =>
    apiFetch<{ mapped_count: number; mappings: CollectMappingItem[] }>(`/admin/collect/sources/${sourceId}/auto-map`, {
      method: 'POST',
    }),

  listMemberGroups: () => apiFetch<{ items: MemberGroupItem[] }>('/admin/member-groups'),
  updateMemberGroup: (id: number, patch: Partial<MemberGroupItem>) =>
    apiFetch<MemberGroupItem>(`/admin/member-groups/${id}`, { method: 'PUT', body: JSON.stringify(patch) }),
  listPointLogs: () => apiFetch<{ items: PointLogItem[] }>('/admin/point-logs'),

  listActors: (q = '') => apiFetch<{ items: ActorProfileItem[] }>(`/admin/actors?q=${encodeURIComponent(q)}`),
  upsertActor: (payload: Partial<ActorProfileItem>) =>
    apiFetch<ActorProfileItem>('/admin/actors', { method: 'POST', body: JSON.stringify(payload) }),
  deleteActor: (id: number) => apiFetch<{ deleted: number }>(`/admin/actors/${id}`, { method: 'DELETE' }),
  scrapeActorTMDB: (name: string, api_key = '') =>
    apiFetch<ActorProfileItem>('/admin/actors/scrape-tmdb', { method: 'POST', body: JSON.stringify({ name, api_key }) }),

  getSEOTemplates: () => apiFetch<SEOTemplates>('/admin/seo/templates'),
  saveSEOTemplates: (tpl: SEOTemplates) =>
    apiFetch<SEOTemplates>('/admin/seo/templates', { method: 'PUT', body: JSON.stringify(tpl) }),
  flushHitsBuffer: () => apiFetch<{ flushed_videos: number }>('/admin/ops/flush-hits', { method: 'POST' }),
  reindexSearch: () => apiFetch<{ indexed: number }>('/admin/ops/reindex-search', { method: 'POST' }),
  purgeCache: () => apiFetch<{ purged: boolean; epoch: string }>('/admin/ops/purge-cache', { method: 'POST' }),
  downloadBackup: async (format: 'json' | 'sqlite') => {
    const token = getToken();
    const res = await fetch(`/api/v1/admin/ops/backup?format=${format}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!res.ok) {
      const body = await res.json().catch(() => null);
      throw new Error(body?.message || `备份导出失败 (HTTP ${res.status})`);
    }
    const blob = await res.blob();
    const disp = res.headers.get('Content-Disposition') || '';
    const m = /filename="([^"]+)"/.exec(disp);
    const filename = m ? m[1] : `openvod-backup.${format === 'sqlite' ? 'db' : 'json'}`;
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
    return filename;
  },

  // V1.6: Multi-Admin RBAC Management (super_admin only)
  listAdmins: () => apiFetch<{ items: AdminUser[] }>('/admin/admins'),
  createAdmin: (payload: { username: string; email: string; nickname: string; password: string; role: string }) =>
    apiFetch<AdminUser>('/admin/admins', { method: 'POST', body: JSON.stringify(payload) }),
  updateAdminRole: (id: number, role: string) =>
    apiFetch<AdminUser>(`/admin/admins/${id}/role`, { method: 'PUT', body: JSON.stringify({ role }) }),

  // V1.7: SMTP Mailer & Runtime Prometheus Metrics Summary
  getMetricsSummary: () => apiFetch<MetricsSummary>('/admin/ops/metrics-summary'),
  getSMTP: () => apiFetch<{ config: SMTPConfig; has_password: boolean }>('/admin/smtp'),
  saveSMTP: (cfg: SMTPConfig) =>
    apiFetch<{ saved: boolean }>('/admin/smtp', { method: 'PUT', body: JSON.stringify(cfg) }),
  testSMTP: (to_email: string) =>
    apiFetch<{ sent: boolean; to_email: string }>('/admin/smtp/test', {
      method: 'POST',
      body: JSON.stringify({ to_email }),
    }),
  restoreBackup: (file: File) => {
    const fd = new FormData();
    fd.append('file', file);
    return apiFetch<{ source_version: string; restored: Record<string, number> }>('/admin/ops/restore', {
      method: 'POST',
      body: fd,
    });
  },

  // V2.0: Generic Image Upload, Global Site Settings, Data Replace & Online Theme Template Editor
  uploadImage: (file: File) => {
    const fd = new FormData();
    fd.append('file', file);
    return apiFetch<{ url: string; key: string }>('/admin/upload/image', { method: 'POST', body: fd });
  },
  getSiteConfig: () => apiFetch<SiteConfig>('/admin/site/config'),
  saveSiteConfig: (cfg: SiteConfig) =>
    apiFetch<SiteConfig>('/admin/site/config', { method: 'PUT', body: JSON.stringify(cfg) }),
  getAppConfig: () => apiFetch<AppClientConfig>('/admin/app/config'),
  saveAppConfig: (cfg: AppClientConfig) =>
    apiFetch<AppClientConfig>('/admin/app/config', { method: 'PUT', body: JSON.stringify(cfg) }),
  dataReplace: (payload: { table: string; field: string; search: string; replace: string; dry_run: boolean }) =>
    apiFetch<DataReplaceResult>('/admin/ops/data-replace', { method: 'POST', body: JSON.stringify(payload) }),
  listThemeFiles: (themeId: string) =>
    apiFetch<{ items: ThemeFileEntry[] }>(`/admin/themes/${encodeURIComponent(themeId)}/files`),
  readThemeFile: (themeId: string, path: string) =>
    apiFetch<{ path: string; content: string }>(
      `/admin/themes/${encodeURIComponent(themeId)}/file?path=${encodeURIComponent(path)}`,
    ),
  writeThemeFile: (themeId: string, path: string, content: string) =>
    apiFetch<{ saved: boolean; path: string }>(`/admin/themes/${encodeURIComponent(themeId)}/file`, {
      method: 'PUT',
      body: JSON.stringify({ path, content }),
    }),
};
