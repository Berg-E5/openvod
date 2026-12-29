import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function NewsPage({
  searchParams,
}: {
  searchParams: Promise<{ category?: string }>;
}) {
  const sp = await searchParams;
  const data = await publicApi.getArticles(sp.category || '');
  const items = data?.items ?? [];

  return (
    <section>
      <div className="section-head">
        <h1>影视资讯与深度影评</h1>
        <div className="tabs" style={{ margin: 0 }}>
          {['', '影视资讯', '深度影评', '定档预告'].map((cat) => (
            <Link
              key={cat || 'all'}
              href={cat ? `/news?category=${encodeURIComponent(cat)}` : '/news'}
              className={`tab-pill ${(sp.category || '') === cat ? 'active' : ''}`}
            >
              {cat || '全部'}
            </Link>
          ))}
        </div>
      </div>

      {items.length === 0 ? (
        <div className="notice">暂无已发布资讯文章。</div>
      ) : (
        <div className="news-grid">
          {items.map((a) => (
            <Link key={a.id} href={`/news/${a.slug}`} className="news-card">
              {a.cover_url && <img src={a.cover_url} alt={a.title} />}
              <div className="news-body">
                <span className="badge" style={{ width: 'fit-content' }}>{a.category}</span>
                <h2>{a.title}</h2>
                <p>{a.summary}</p>
                <div style={{ marginTop: 'auto', fontSize: 12, color: '#64748b' }}>
                  {a.author} · 阅读 {a.hits}
                </div>
              </div>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}
