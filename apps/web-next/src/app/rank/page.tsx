import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

const PERIODS = [
  { key: 'day', label: '日榜' },
  { key: 'week', label: '周榜' },
  { key: 'month', label: '月榜' },
  { key: 'rating', label: '高分榜' },
  { key: 'total', label: '总热度榜' },
];

export default async function RankPage({
  searchParams,
}: {
  searchParams: Promise<{ period?: string }>;
}) {
  const sp = await searchParams;
  const period = sp.period || 'day';
  const data = await publicApi.getRankings(period);

  return (
    <section>
      <div className="section-head">
        <h1>全站热度排行榜</h1>
        <div className="tabs" style={{ margin: 0 }}>
          {PERIODS.map((p) => (
            <Link
              key={p.key}
              href={`/rank?period=${p.key}`}
              className={`tab-pill ${period === p.key ? 'active' : ''}`}
            >
              {p.label}
            </Link>
          ))}
        </div>
      </div>

      {!data || data.overall.length === 0 ? (
        <div className="notice">暂无榜单数据，请确认 Go 后端服务已启动并导入影片。</div>
      ) : (
        <>
          <div className="grid">
            {data.overall.map((v, idx) => (
              <Link key={v.id} href={`/video/${v.slug}`} className="card">
                <div className="poster">
                  <img src={v.poster_url} alt={v.title} />
                  <span className={`rank-num ${idx < 3 ? `top${idx + 1}` : ''}`}>{idx + 1}</span>
                  {v.rating > 0 && <span className="score-pill">{v.rating.toFixed(1)}</span>}
                </div>
                <h3>{v.title}</h3>
                <p>
                  {v.release_year} · {v.region} · 热度 {v.hits_total ?? 0}
                </p>
              </Link>
            ))}
          </div>

          {data.by_category?.length > 0 && (
            <div className="rank-cols">
              {data.by_category.map((col) => (
                <div key={col.category.id} className="panel">
                  <div className="section-head" style={{ marginBottom: 8 }}>
                    <h3 style={{ margin: 0 }}>{col.category.name} 榜</h3>
                    <Link href={`/browse?category=${col.category.slug}`} style={{ fontSize: 12, color: '#94a3b8' }}>
                      更多 →
                    </Link>
                  </div>
                  <ul className="rank-list">
                    {col.videos.slice(0, 10).map((v, idx) => (
                      <li key={v.id}>
                        <Link href={`/video/${v.slug}`}>
                          <span className="idx">{idx + 1}</span>
                          <span className="title">{v.title}</span>
                          <span style={{ fontSize: 12, color: '#94a3b8' }}>{v.rating > 0 ? v.rating.toFixed(1) : v.remarks}</span>
                        </Link>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          )}
        </>
      )}
    </section>
  );
}
