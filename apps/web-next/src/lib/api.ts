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
  remarks: string;
  rating: number;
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
  episodes: Array<{ id: number; episode_no: number; title: string }>;
}

export interface VideoDetailView {
  video: Video;
  play_lines: PlayLineGroup[];
  related: Video[];
}

export interface PlayManifest {
  video_id: number;
  video_title: string;
  video_slug: string;
  episode_id: number;
  episode_title: string;
  source_name: string;
  playback: {
    mode: string;
    url: string;
    iframe_url: string;
  };
  next_episode_id: number;
}

const API_BASE = process.env.OPENVOD_API_BASE || 'http://127.0.0.1:8080/api/v1/public';

async function fetchPublic<T>(path: string): Promise<T | null> {
  try {
    const res = await fetch(`${API_BASE}${path}`, {
      next: { revalidate: 60 },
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
  getPlayManifest: (episodeId: string) => fetchPublic<PlayManifest>(`/play/${encodeURIComponent(episodeId)}`),
};
