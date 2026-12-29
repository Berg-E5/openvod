import Link from 'next/link';
import { publicApi } from '@/lib/api';
import { VideoActionsBar, VideoDetailTabsAndComments } from '@/components/VideoDetailInteractive';

export const dynamic = 'force-dynamic';

export default async function VideoDetailPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const detail = await publicApi.getVideoDetail(slug);

  if (!detail) {
    return (
      <div className="notice">
        影片不存在或 Go 后端未启动。<Link href="/" style={{ color: '#e50914', marginLeft: 8 }}>返回首页</Link>
      </div>
    );
  }

  const v = detail.video;
  const firstEpId = detail.play_lines?.[0]?.episodes?.[0]?.id;

  return (
    <article>
      <div
        className="panel"
        style={{
          display: 'grid',
          gridTemplateColumns: 'minmax(180px, 220px) 1fr',
          gap: 24,
          alignItems: 'start',
          backgroundImage: v.backdrop_url
            ? `linear-gradient(120deg, rgba(11,14,26,0.94), rgba(11,14,26,0.82)), url(${v.backdrop_url})`
            : undefined,
          backgroundSize: 'cover',
          backgroundPosition: 'center',
        }}
      >
        <div className="poster" style={{ margin: 0 }}>
          <img src={v.poster_url || '/poster-fallback.svg'} alt={v.title} />
        </div>
        <div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
            <h1 style={{ margin: 0, fontSize: 28 }}>{v.title}</h1>
            {v.rating > 0 && (
              <span className="badge" style={{ background: '#f59e0b', color: '#111', fontSize: 13 }}>
                ★ {v.rating.toFixed(1)}
              </span>
            )}
          </div>
          <p style={{ color: '#94a3b8', fontSize: 13.5, margin: '8px 0' }}>
            {v.release_year > 0 ? `${v.release_year} · ` : ''}
            {v.region || '精选'}
            {v.language ? ` · ${v.language}` : ''}
            {v.remarks ? ` · ${v.remarks}` : ''}
            {typeof v.hits_total === 'number' ? ` · 热度 ${v.hits_total}` : ''}
          </p>
          {v.genres && v.genres.length > 0 && (
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', margin: '10px 0' }}>
              {v.genres.map((g) => (
                <Link
                  key={g}
                  href={`/browse?q=${encodeURIComponent(g)}`}
                  style={{ padding: '3px 10px', borderRadius: 999, background: '#1a2136', border: '1px solid #2b3554', fontSize: 12 }}
                >
                  {g}
                </Link>
              ))}
            </div>
          )}
          {v.directors && v.directors.length > 0 && (
            <p style={{ margin: '6px 0', fontSize: 13.5, color: '#cbd5e1' }}>
              <strong>导演：</strong>
              {v.directors.map((d, i) => (
                <span key={d}>
                  <Link href={`/actor/${encodeURIComponent(d)}`} style={{ textDecoration: 'underline' }}>{d}</Link>
                  {i < v.directors!.length - 1 ? ' / ' : ''}
                </span>
              ))}
            </p>
          )}
          {v.actors && v.actors.length > 0 && (
            <p style={{ margin: '6px 0', fontSize: 13.5, color: '#cbd5e1' }}>
              <strong>主演：</strong>
              {v.actors.map((a, i) => (
                <span key={a}>
                  <Link href={`/actor/${encodeURIComponent(a)}`} style={{ textDecoration: 'underline' }}>{a}</Link>
                  {i < v.actors!.length - 1 ? ' / ' : ''}
                </span>
              ))}
            </p>
          )}
          <p style={{ margin: '10px 0 0', fontSize: 14, color: '#e2e8f0', lineHeight: 1.7 }}>
            {v.synopsis || '暂无剧情简介。'}
          </p>
          <VideoActionsBar
            videoId={v.id}
            firstEpisodeId={firstEpId}
            initialUp={v.up_count ?? 0}
            initialDown={v.down_count ?? 0}
          />
        </div>
      </div>

      <VideoDetailTabsAndComments
        videoId={v.id}
        playLines={detail.play_lines ?? []}
        downloads={detail.downloads ?? []}
      />

      {detail.related && detail.related.length > 0 && (
        <section style={{ marginTop: 32 }}>
          <h2>相关推荐</h2>
          <div className="grid">
            {detail.related.map((rv) => (
              <Link key={rv.id} href={`/video/${rv.slug}`} className="card">
                <div className="poster">
                  <img src={rv.poster_url || '/poster-fallback.svg'} alt={rv.title} />
                  {rv.rating > 0 && <span className="score-pill">{rv.rating.toFixed(1)}</span>}
                </div>
                <h3>{rv.title}</h3>
                <p>
                  {rv.release_year > 0 ? `${rv.release_year} · ` : ''}
                  {rv.region}
                </p>
              </Link>
            ))}
          </div>
        </section>
      )}
    </article>
  );
}
