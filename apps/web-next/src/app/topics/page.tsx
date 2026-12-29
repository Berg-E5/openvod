import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function TopicsPage() {
  const data = await publicApi.getTopics();
  const items = data?.items ?? [];

  return (
    <section>
      <div className="section-head">
        <h1>精选影单与专题策划</h1>
        <span style={{ fontSize: 13, color: '#94a3b8' }}>共 {items.length} 个专题</span>
      </div>

      {items.length === 0 ? (
        <div className="notice">暂无公开专题，站长可在后台“专题策划”中创建。</div>
      ) : (
        <div className="topic-grid">
          {items.map((t) => (
            <Link key={t.id} href={`/topic/${t.slug}`} className="topic-card">
              <div
                className="topic-cover"
                style={t.cover_url ? { backgroundImage: `url(${t.cover_url})` } : undefined}
              >
                <div className="topic-overlay">
                  <span className="badge">收录 {t.video_count} 部</span>
                  <h2>{t.title}</h2>
                  <p>{t.sub_title || t.description}</p>
                </div>
              </div>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}
