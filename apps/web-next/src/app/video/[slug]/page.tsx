import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function VideoDetailPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const detail = await publicApi.getVideoDetail(slug);

  if (!detail) {
    return <div className="notice">影片不存在或 Go 后端未启动。</div>;
  }

  return (
    <article>
      <h1>{detail.video.title}</h1>
      <p>{detail.video.release_year} · {detail.video.region} · {detail.video.remarks}</p>
      <p>{detail.video.synopsis}</p>

      <h2>播放线路与选集</h2>
      {detail.play_lines.map((line) => (
        <div key={line.source.id} style={{ marginBottom: 20 }}>
          <h3>{line.source.name} ({line.source.source_type})</h3>
          <div className="ep-list">
            {line.episodes.map((ep) => (
              <Link key={ep.id} href={`/play/${ep.id}`} className="ep-btn">
                {ep.title}
              </Link>
            ))}
          </div>
        </div>
      ))}
    </article>
  );
}
