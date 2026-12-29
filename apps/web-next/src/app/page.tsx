import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function HomePage() {
  const home = await publicApi.getHome();

  if (!home) {
    return (
      <div className="notice">
        <h2>Headless Next.js 15 全端前台已就绪</h2>
        <p>当前未检测到运行中的 Go 后端服务（默认地址：<code>http://127.0.0.1:8080/api/v1/public</code>）。</p>
        <p>启动 Go 主服务后刷新本页，将自动渲染首页推荐、排行榜、追番表、专题、资讯、明星库、求片留言板与会员中心。</p>
      </div>
    );
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 36 }}>
      {home.featured?.length > 0 && (
        <section>
          <div className="section-head">
            <h2>精选推荐</h2>
            <Link href="/rank" style={{ fontSize: 13, color: '#94a3b8' }}>查看热榜 →</Link>
          </div>
          <div className="topic-grid">
            {home.featured.slice(0, 3).map((v) => (
              <Link key={v.id} href={`/video/${v.slug}`} className="topic-card">
                <div
                  className="topic-cover"
                  style={{ backgroundImage: `url(${v.backdrop_url || v.poster_url})`, minHeight: 200 }}
                >
                  <div className="topic-overlay">
                    <span className="badge">{v.remarks || 'HD'}</span>
                    <h2>{v.title}</h2>
                    <p>{v.synopsis}</p>
                  </div>
                </div>
              </Link>
            ))}
          </div>
        </section>
      )}

      <section>
        <div className="section-head">
          <h2>最新上线</h2>
          <Link href="/browse?sort=latest" style={{ fontSize: 13, color: '#94a3b8' }}>全部影片 →</Link>
        </div>
        <div className="grid">
          {home.latest.map((v) => (
            <Link key={v.id} href={`/video/${v.slug}`} className="card">
              <div className="poster">
                <img src={v.poster_url} alt={v.title} />
                {v.rating > 0 && <span className="score-pill">{v.rating.toFixed(1)}</span>}
              </div>
              <h3>{v.title}</h3>
              <p>{v.release_year} · {v.region} · {v.remarks}</p>
            </Link>
          ))}
        </div>
      </section>

      {home.sections?.map((sec) => (
        <section key={sec.category.id}>
          <div className="section-head">
            <h2>{sec.category.name}</h2>
            <Link href={`/browse?category=${sec.category.slug}`} style={{ fontSize: 13, color: '#94a3b8' }}>
              更多 {sec.category.name} →
            </Link>
          </div>
          <div className="grid">
            {sec.videos.map((v) => (
              <Link key={v.id} href={`/video/${v.slug}`} className="card">
                <div className="poster">
                  <img src={v.poster_url} alt={v.title} />
                </div>
                <h3>{v.title}</h3>
                <p>{v.release_year} · {v.region} · {v.remarks}</p>
              </Link>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}
