export interface Category {
  id: number;
  name: string;
  slug: string;
}

export interface Video {
  id: number;
  slug: string;
  title: string;
  sub_title: string;
  poster_url: string;
  backdrop_url: string;
  synopsis: string;
  release_year: number;
  region: string;
  language?: string;
  genres?: string[];
  directors?: string[];
  actors?: string[];
  remarks: string;
  rating: number;
  hits_total?: number;
  hits_day?: number;
  up_count?: number;
  down_count?: number;
}

export interface BootstrapView {
  site_name: string;
  categories: Category[];
}

export interface HomeView {
  featured: Video[];
  latest: Video[];
  hot: Video[];
  sections: Array<{ category: Category; videos: Video[] }>;
}

export interface PlayLineGroup {
  source: { id: number; code: string; name: string; source_type: string };
  episodes: Array<{ id: number; episode_no: number; title: string; is_vip?: boolean }>;
}

export interface VideoDownload {
  id: number;
  provider: string;
  title: string;
  download_url: string;
  extract_code: string;
  file_size: string;
}

export interface VideoDetailView {
  video: Video;
  play_lines: PlayLineGroup[];
  downloads?: VideoDownload[];
  related: Video[];
}

export interface PlayManifest {
  video_id: number;
  video_title: string;
  video_slug: string;
  episode_id: number;
  episode_title: string;
  source_code?: string;
  source_name: string;
  source_type?: string;
  playback: {
    mode: string;
    url: string;
    iframe_url: string;
    play_tip?: string;
    fallback_parsers?: string[];
    preview_only?: boolean;
    preview_sec?: number;
  };
  next_episode_id: number;
}

export interface RankingsView {
  period: string;
  overall: Video[];
  by_category: Array<{ category: Category; videos: Video[] }>;
}

export interface ScheduleDay {
  weekday: number;
  label: string;
  videos: Video[];
}

export interface ScheduleView {
  today_weekday: number;
  days: ScheduleDay[];
}

export interface TopicSummary {
  id: number;
  slug: string;
  title: string;
  sub_title: string;
  cover_url: string;
  description: string;
  video_count: number;
}

export interface TopicDetailView {
  topic: TopicSummary;
  videos: Video[];
}

export interface ActorCard {
  id: number;
  name: string;
  profession: string;
  region: string;
  letter: string;
  avatar_url: string;
  video_count: number;
  sample_work: string;
  has_profile: boolean;
}

export interface ActorProfile {
  id: number;
  name: string;
  english_name: string;
  gender: string;
  region: string;
  profession: string;
  avatar_url: string;
  birthday: string;
  biography: string;
  hits: number;
  favorites_count: number;
}

export interface RichActorDetail {
  name: string;
  profile?: ActorProfile;
  directed_works: Video[];
  starred_works: Video[];
  total_works: number;
}

export interface Article {
  id: number;
  slug: string;
  title: string;
  category: string;
  cover_url: string;
  summary: string;
  content_html: string;
  author: string;
  hits: number;
  published_at: string;
}

export interface GuestbookEntry {
  id: number;
  author_name: string;
  category: string;
  content: string;
  admin_reply: string;
  status: string;
  created_at: string;
}

const API_BASE = process.env.OPENVOD_API_BASE || 'http://127.0.0.1:8080/api/v1/public';

async function fetchPublic<T>(path: string, revalidate = 60): Promise<T | null> {
  try {
    const res = await fetch(`${API_BASE}${path}`, {
      next: revalidate > 0 ? { revalidate } : undefined,
      cache: revalidate === 0 ? 'no-store' : undefined,
    });
    if (!res.ok) return null;
    const envelope = (await res.json()) as { code: number; data: T };
    return envelope.code === 0 ? envelope.data : null;
  } catch {
    return null;
  }
}

export const publicApi = {
  getBootstrap: () => fetchPublic<BootstrapView>('/bootstrap'),
  getHome: () => fetchPublic<HomeView>('/home'),
  getVideoDetail: (slug: string) => fetchPublic<VideoDetailView>(`/videos/${encodeURIComponent(slug)}`),
  getPlayManifest: (episodeId: string) => fetchPublic<PlayManifest>(`/play/${encodeURIComponent(episodeId)}`, 0),
  getRankings: (period = 'day') => fetchPublic<RankingsView>(`/rankings?period=${encodeURIComponent(period)}`),
  getSchedule: () => fetchPublic<ScheduleView>('/schedule'),
  getTopics: () => fetchPublic<{ items: TopicSummary[] }>('/topics'),
  getTopicDetail: (slug: string) => fetchPublic<TopicDetailView>(`/topics/${encodeURIComponent(slug)}`),
  getActors: (q = '', letter = '') => {
    const qs = new URLSearchParams();
    if (q) qs.set('q', q);
    if (letter) qs.set('letter', letter);
    return fetchPublic<{ items: ActorCard[] }>(`/actors?${qs.toString()}`);
  },
  getActorDetail: (name: string) => fetchPublic<RichActorDetail>(`/actors/${encodeURIComponent(name)}`),
  getArticles: (category = '') =>
    fetchPublic<{ items: Article[] }>(`/articles${category ? '?category=' + encodeURIComponent(category) : ''}`),
  getArticleDetail: (slug: string) => fetchPublic<Article>(`/articles/${encodeURIComponent(slug)}`),
  getGuestbook: () => fetchPublic<{ items: GuestbookEntry[] }>('/gbook', 0),
};
