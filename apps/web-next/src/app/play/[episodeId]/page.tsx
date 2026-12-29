import Link from 'next/link';
import { publicApi } from '@/lib/api';
import { HlsPlayer } from '@/components/HlsPlayer';

export const dynamic = 'force-dynamic';

export default async function PlayPage({ params }: { params: Promise<{ episodeId: string }> }) {
  const { episodeId } = await params;
  const manifest = await publicApi.getPlayManifest(episodeId);

  if (!manifest) {
    return <div className="notice">剧集不存在或 Go 后端未启动。</div>;
  }

  return (
    <div className="player-card">
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 14 }}>
        <Link href={`/video/${manifest.video_slug}`}>← 返回 {manifest.video_title}</Link>
        {manifest.next_episode_id > 0 && (
          <Link href={`/play/${manifest.next_episode_id}`} className="ep-btn">
            下一集 →
          </Link>
        )}
      </div>
      <h1 style={{ marginTop: 0 }}>{manifest.video_title} · {manifest.episode_title}</h1>
      <p style={{ color: '#94a3b8', fontSize: 13 }}>线路：{manifest.source_name}（模式：{manifest.playback.mode}）</p>
      <HlsPlayer
        episodeId={manifest.episode_id}
        streamUrl={manifest.playback.url}
        mode={manifest.playback.mode}
        iframeUrl={manifest.playback.iframe_url}
      />
    </div>
  );
}
