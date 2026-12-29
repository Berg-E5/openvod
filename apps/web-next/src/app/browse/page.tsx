import Link from 'next/link';

export const dynamic = 'force-dynamic';

interface VideoListResp {
  items: Array<{ id: number; slug: string; title: string; poster_url: string; release_year: number; region: string; remarks: string }>;
  pagination: { page: number; total: number; total_pages: number };
}

export default async function BrowsePage({
  searchParams,
}: {
  searchParams: Promise<{ category?: string; q?: string; sort?: string }>;
}) {
  const sp = await searchParams;
  const apiBase = process.env.OPENVOD_API_BASE || 'http://127.0.0.1:8080/api/v1/public';
  const qs = new URLSearchParams();
  if (sp.category) qs.set('category', sp.category);
  if (sp.q) qs.set('q', sp.q);
  if (sp.sort) qs.set('sort', sp.sort);

  let data: VideoListResp | null = null;
  try {
    const res = await fetch(`${apiBase}/videos?${qs.toString()}`, { cache: 'no-store' });
    if (res.ok) {
      const json = (await res.json()) as { code: number; data: VideoListResp };
      if (json.code === 0) data = json.data;
    }
  } catch {
    data = null;
  }

  return (
    <section>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 18 }}>
        <h2 style={{ margin: 0 }}>{sp.q ? `搜索：${sp.q}` : `片库浏览 (${data?.pagination.total ?? 0})`}</h2>
        <div style={{ display: 'flex', gap: 10 }}>
          <Link href={`/browse?category=${sp.category || ''}&q=${sp.q || ''}&sort=latest`} className="ep-btn">最新</Link>
          <Link href={`/browse?category=${sp.category || ''}&q=${sp.q || ''}&sort=hot`} className="ep-btn">最热</Link>
          <Link href={`/browse?category=${sp.category || ''}&q=${sp.q || ''}&sort=rating`} className="ep-btn">高分</Link>
        </div>
      </div>

      {!data || data.items.length === 0 ? (
        <div className="notice">暂无匹配影片。</div>
      ) : (
        <div className="grid">
          {data.items.map((v) => (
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
