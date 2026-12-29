import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function TopicDetailPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const data = await publicApi.getTopicDetail(slug);

  if (!data) {
    return (
      <div className="notice">
        未找到该专题或后端暂不可达。<Link href="/topics" style={{ color: '#e50914', marginLeft: 8 }}>返回专题列表</Link>
      </div>
    );
  }

  return (
    <section>
      <div className="panel" style={{ marginBottom: 24 }}>
        <span className="badge">精选专题</span>
        <h1 style={{ margin: '10px 0 6px' }}>{data.topic.title}</h1>
        {data.topic.sub_title && <p style={{ margin: '0 0 8px', color: '#cbd5e1' }}>{data.topic.sub_title}</p>}
        <p style={{ margin: 0, color: '#94a3b8', fontSize: 14 }}>{data.topic.description}</p>
      </div>

      {data.videos.length === 0 ? (
        <div className="notice">该专题暂未关联影片。</div>
      ) : (
        <div className="grid">
          {data.videos.map((v) => (
            <Link key={v.id} href={`/video/${v.slug}`} className="card">
              <div className="poster">
                <img src={v.poster_url} alt={v.title} />
              </div>
              <h3>{v.title}</h3>
              <p>{v.release_year} · {v.region} · {v.remarks}</p>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}
