export type DomainKey = 'workspace' | 'content' | 'media_hub' | 'commerce' | 'community' | 'system';
export type WorkspaceMode = 'clean' | 'pro';

export type TabKey =
  | 'dashboard'
  | 'insights'
  | 'videos'
  | 'categories'
  | 'topics'
  | 'actors'
  | 'articles'
  | 'collector'
  | 'duplicates'
  | 'sources'
  | 'media'
  | 'users'
  | 'groups'
  | 'orders'
  | 'cards'
  | 'ads'
  | 'feedback'
  | 'comments'
  | 'seo_ops'
  | 'operations'
  | 'store'
  | 'plugins'
  | 'themes'
  | 'security';

export interface NavItem {
  id: TabKey;
  domain: DomainKey;
  label: string;
  desc: string;
  icon: string;
  keywords: string[];
  core?: boolean;
}

export interface DomainConfig {
  id: DomainKey;
  label: string;
  icon: string;
  defaultTab: TabKey;
  core?: boolean;
}

export const DOMAINS: DomainConfig[] = [
  { id: 'workspace', label: '工作台', icon: 'LayoutDashboard', defaultTab: 'dashboard', core: true },
  { id: 'content', label: '内容片库', icon: 'Film', defaultTab: 'videos', core: true },
  { id: 'media_hub', label: '片源媒资', icon: 'CloudDownload', defaultTab: 'collector', core: true },
  { id: 'commerce', label: '会员商业', icon: 'Users', defaultTab: 'users', core: false },
  { id: 'community', label: '站点运营', icon: 'SlidersHorizontal', defaultTab: 'operations', core: true },
  { id: 'system', label: '主题安全', icon: 'Palette', defaultTab: 'themes', core: true },
];

export const NAV_ITEMS: NavItem[] = [
  // 1. 工作台
  { id: 'dashboard', domain: 'workspace', label: '概览看板', desc: '全站片库分布、智能诊断、开站引导与快捷入口', icon: 'LayoutDashboard', keywords: ['首页', '仪表盘', '统计', '诊断', 'kpi', 'home'], core: true },
  { id: 'insights', domain: 'workspace', label: '死链巡检与热搜', desc: '并发检测播放死链、热搜榜与缺片告警', icon: 'Activity', keywords: ['巡检', '死链', '热搜', '缺片', 'health'], core: true },

  // 2. 内容片库
  { id: 'videos', domain: 'content', label: '影片与剧集', desc: '片库检索、批量运维、双模剧集编辑器与回收站', icon: 'Film', keywords: ['视频', '电影', '剧集', '回收站', 'vod', 'video'], core: true },
  { id: 'categories', domain: 'content', label: '分类管理', desc: '二级树形分类、行内快编、数据转移与筛选词', icon: 'FolderTree', keywords: ['栏目', '分类树', '子分类', 'type', 'category'], core: true },
  { id: 'topics', domain: 'content', label: '专题影单', desc: '编辑精选合集与 /topics 专题页管理', icon: 'Sparkles', keywords: ['合集', '专题', 'topic'], core: true },
  { id: 'actors', domain: 'content', label: '明星档案库', desc: '独立演员/导演档案与 TMDB 人物一键刮削', icon: 'UserSquare2', keywords: ['演员', '导演', '明星', 'actor'] },
  { id: 'articles', domain: 'content', label: '影视资讯', desc: '影评解说、资讯文章与 SEO 长尾流量', icon: 'Newspaper', keywords: ['文章', '新闻', '资讯', 'news', 'article'] },

  // 3. 片源媒资
  { id: 'collector', domain: 'media_hub', label: '采集中心', desc: '全源一键采当天、资源库、分类映射与可视化定时计划', icon: 'CloudDownload', keywords: ['采集', '资源站', '补片', '火车头', 'collect'], core: true },
  { id: 'sources', domain: 'media_hub', label: '播放线路与优选', desc: '智能测速优选、一键美化线路名、批量解析与去广告', icon: 'PlayCircle', keywords: ['播放器', '线路', '测速', '美化', '解析', 'source', 'vodplayer'], core: true },
  { id: 'duplicates', domain: 'media_hub', label: '重名查重合并', desc: '自动识别重名重复影片并一键无损合并线路', icon: 'GitMerge', keywords: ['查重', '去重', '合并', 'duplicate'], core: true },
  { id: 'media', domain: 'media_hub', label: '自有上传与转码', desc: 'SHA-256 秒传、分片上传、FFmpeg ABR HLS 加密切片', icon: 'HardDriveUpload', keywords: ['上传', '转码', 'ffmpeg', 'hls', 'media'] },

  // 4. 会员商业 (完整专业模式)
  { id: 'users', domain: 'commerce', label: '会员账号管理', desc: '会员检索、封禁解封、VIP 延期与积分人工调整', icon: 'Users', keywords: ['用户', '会员', '账号', 'user'] },
  { id: 'groups', domain: 'commerce', label: '会员组与权限矩阵', desc: '4 周期积分定价、分分类 5 维权限矩阵与积分账本', icon: 'Crown', keywords: ['会员组', '权限', '积分', 'group', 'popedom'] },
  { id: 'orders', domain: 'commerce', label: '在线订单与财务', desc: '易支付 / Stripe / TVOD 点播订单与收款核销', icon: 'Receipt', keywords: ['订单', '财务', '支付', 'order'] },
  { id: 'cards', domain: 'commerce', label: 'VIP 积分卡密', desc: '批量生成会员天数与积分兑换卡密', icon: 'Ticket', keywords: ['卡密', '兑换码', 'card'] },
  { id: 'ads', domain: 'commerce', label: '广告位管理', desc: '全站可视化横幅/播放器广告位 HTML 代码配置', icon: 'Megaphone', keywords: ['广告', '变现', 'ad'] },

  // 5. 站点运营
  { id: 'operations', domain: 'community', label: '站点设置与治理', desc: '跨主题全局站名/Logo/备案号/统计代码、UGC 治理、弹窗、友链与 SMTP', icon: 'SlidersHorizontal', keywords: ['站点', 'logo', '备案', '统计', '治理', '敏感词', '维护', '弹窗', '友链', '密钥', 'smtp'], core: true },
  { id: 'feedback', domain: 'community', label: '报错工单与求片', desc: '播放异常报错工单处理与求片留言板回复', icon: 'MessageSquareWarning', keywords: ['报错', '求片', '留言', 'gbook', 'report'], core: true },
  { id: 'seo_ops', domain: 'community', label: 'SEO 与数据替换', desc: '动态变量 SEO 模板、全库域名/文案批量替换急救箱与备份恢复', icon: 'SearchCheck', keywords: ['seo', 'sitemap', '索引', '刷盘', '替换', '域名', 'datareplace', '图床', '备份'], core: true },
  { id: 'comments', domain: 'community', label: '影评审核', desc: '先审后发影评审核通过与违规内容清理', icon: 'MessageSquareCheck', keywords: ['评论', '影评', '审核', 'comment'] },

  // 6. 主题安全
  { id: 'themes', domain: 'system', label: '主题与模板编辑', desc: '5 套官方 SSR 主题热切换、参数配置与在线模板编辑器', icon: 'Palette', keywords: ['主题', '模板', '皮肤', 'theme'], core: true },
  { id: 'security', domain: 'system', label: '安全 2FA 与审计', desc: '密码修改、TOTP 双因素认证与管理员操作审计日志', icon: 'ShieldCheck', keywords: ['安全', '2fa', '审计', '密码', 'security'], core: true },
  { id: 'store', domain: 'system', label: '官方应用商店', desc: 'TVBox 源接口、苹果CMS v10 无损迁移器一键安装', icon: 'Store', keywords: ['商店', 'tvbox', '迁移', 'store'] },
  { id: 'plugins', domain: 'system', label: 'Goja 插件沙箱', desc: '上传插件 ZIP、启停热加载与 JSON 参数配置', icon: 'Puzzle', keywords: ['插件', '沙箱', 'plugin'] },
];

export function getNavItem(tab: TabKey): NavItem {
  return NAV_ITEMS.find((i) => i.id === tab) ?? NAV_ITEMS[0];
}

export function getDomain(domainId: DomainKey): DomainConfig {
  return DOMAINS.find((d) => d.id === domainId) ?? DOMAINS[0];
}

export function getVisibleDomains(mode: WorkspaceMode = 'pro'): DomainConfig[] {
  if (mode === 'clean') return DOMAINS.filter((d) => d.core);
  return DOMAINS;
}

export function getDomainItems(domainId: DomainKey, mode: WorkspaceMode = 'pro'): NavItem[] {
  return NAV_ITEMS.filter((i) => i.domain === domainId && (mode === 'pro' || i.core));
}
