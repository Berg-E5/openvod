import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

const LETTERS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('');

export default async function ActorsPage({
  searchParams,
}: {
  searchParams: Promise<{ q?: string; letter?: string }>;
}) {
  const sp = await searchParams;
  const data = await publicApi.getActors(sp.q || '', sp.letter || '');
  const items = data?.items ?? [];

  return (
    <section>
      <div className="section-head">
        <h1>明星库与演职员档案</h1>
        <form action="/actors" method="get" className="search-box">
          <input name="q" defaultValue={sp.q || ''} placeholder="搜索导演或演员..." />
          <button type="submit">查找</button>
        </form>
      </div>

      <div className="tabs">
        <Link href="/actors" className={`tab-pill ${!sp.letter ? 'active' : ''}`}>全部</Link>
        {LETTERS.map((l) => (
          <Link key={l} href={`/actors?letter=${l}`} className={`tab-pill ${sp.letter === l ? 'active' : ''}`}>
            {l}
          </Link>
        ))}
      </div>

      {items.length === 0 ? (
        <div className="notice">暂无匹配的明星档案。</div>
      ) : (
        <div className="actor-grid">
          {items.map((a) => (
            <Link key={`${a.name}-${a.id}`} href={`/actor/${encodeURIComponent(a.name)}`} className="actor-card">
              <div className="actor-avatar">
                {a.avatar_url ? (
                  <img src={a.avatar_url} alt={a.name} />
                ) : (
                  <div style={{ width: '100%', height: '100%', display: 'grid', placeItems: 'center', fontWeight: 700, color: '#94a3b8' }}>
                    {a.name.slice(0, 1)}
                  </div>
                )}
              </div>
              <div style={{ minWidth: 0 }}>
                <div style={{ fontWeight: 700, fontSize: 15 }}>{a.name}</div>
                <div style={{ fontSize: 12, color: '#94a3b8', marginTop: 3 }}>
                  {a.profession} {a.region ? `· ${a.region}` : ''} · {a.video_count} 部作品
                </div>
                {a.sample_work && (
                  <div style={{ fontSize: 12, color: '#cbd5e1', marginTop: 4, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                    代表作：{a.sample_work}
                  </div>
                )}
              </div>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}
