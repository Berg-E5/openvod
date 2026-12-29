import Link from 'next/link';
import { publicApi } from '@/lib/api';
import { HlsPlayer } from '@/components/HlsPlayer';

export const dynamic = 'force-dynamic';

export default async function PlayPage({ params }: { params: Promise<{ episodeId: string }> }) {
  const { episodeId } = await params;
  const manifest = await publicApi.getPlayManifest(episodeId);

  if (!manifest) {
    return (
      <div className="notice">
        剧集不存在、需要会员权限或 Go 后端未启动。<Link href="/" style={{ color: '#e50914', marginLeft: 8 }}>返回首页</Link>
      </div>
    );
  }

  const detail = await publicApi.getVideoDetail(manifest.video_slug);
  const playLines = detail?.play_lines ?? [];

  // Identify sibling source episodes with the same episode_no for automatic failover
  let currentEpNo = 1;
  for (const l of playLines) {
    const found = l.episodes.find((ep) => ep.id === manifest.episode_id);
    if (found) {
      currentEpNo = found.episode_no;
      break;
    }
  }
  const failoverIds = playLines
    .flatMap((l) => l.episodes)
    .filter((ep) => ep.id !== manifest.episode_id && ep.episode_no === currentEpNo)
    .map((ep) => ep.id);

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 22 }}>
      <div className="player-card">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 10, marginBottom: 14 }}>
          <Link href={`/video/${manifest.video_slug}`} className="btn-secondary">
            ← 返回 {manifest.video_title}
          </Link>
          <div style={{ display: 'flex', gap: 8 }}>
            {failoverIds.length > 0 && (
              <Link href={`/play/${failoverIds[0]}`} className="btn-secondary">
                卡顿切换备用源
              </Link>
            )}
            {manifest.next_episode_id > 0 && (
              <Link href={`/play/${manifest.next_episode_id}`} className="btn-primary">
                下一集 →
              </Link>
            )}
          </div>
        </div>

        <h1 style={{ margin: '0 0 6px', fontSize: 22 }}>
          {manifest.video_title} · {manifest.episode_title}
        </h1>
        <p style={{ color: '#94a3b8', fontSize: 13, margin: '0 0 12px' }}>
          当前线路：{manifest.source_name}（模式：{manifest.playback.mode}）
        </p>

        {manifest.playback.play_tip && (
          <div className="alert-ok" style={{ marginBottom: 12 }}>
            线路提示：{manifest.playback.play_tip}
          </div>
        )}

        <HlsPlayer
          episodeId={manifest.episode_id}
          streamUrl={manifest.playback.url}
          mode={manifest.playback.mode}
          iframeUrl={manifest.playback.iframe_url}
          fallbackParsers={manifest.playback.fallback_parsers}
          failoverEpisodeIds={failoverIds}
        />
      </div>

      {playLines.length > 0 && (
        <section className="panel">
          <h2 style={{ margin: '0 0 14px', fontSize: 18 }}>切换线路与选集</h2>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
            {playLines.map((line) => (
              <div key={line.source.id}>
                <div style={{ fontSize: 13.5, fontWeight: 700, marginBottom: 8, color: '#cbd5e1' }}>
                  {line.source.name}
                </div>
                <div className="ep-list" style={{ marginTop: 0 }}>
                  {line.episodes.map((ep) => (
                    <Link
                      key={ep.id}
                      href={`/play/${ep.id}`}
                      className="ep-btn"
                      style={
                        ep.id === manifest.episode_id
                          ? { background: '#e50914', borderColor: '#e50914', color: '#fff', fontWeight: 700 }
                          : undefined
                      }
                    >
                      {ep.title}
                    </Link>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
