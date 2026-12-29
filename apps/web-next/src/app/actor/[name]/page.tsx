import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function ActorDetailPage({
  params,
}: {
  params: Promise<{ name: string }>;
}) {
  const { name } = await params;
  const decoded = decodeURIComponent(name);
  const data = await publicApi.getActorDetail(decoded);

  if (!data) {
    return (
      <div className="notice">
        未找到影人「{decoded}」的档案。<Link href="/actors" style={{ color: '#e50914', marginLeft: 8 }}>返回明星库</Link>
      </div>
    );
  }

  return (
    <section>
      <div className="panel actor-hero">
        {data.profile?.avatar_url && (
          <img className="actor-portrait" src={data.profile.avatar_url} alt={data.name} />
        )}
        <div style={{ flex: 1, minWidth: 260 }}>
          <h1 style={{ margin: '0 0 8px' }}>
            {data.name}
            {data.profile?.english_name && (
              <small style={{ color: '#94a3b8', fontSize: 15, marginLeft: 10 }}>{data.profile.english_name}</small>
            )}
          </h1>
          <p style={{ margin: '0 0 10px', color: '#94a3b8', fontSize: 13 }}>
            {data.profile?.profession || '演职员'}
            {data.profile?.region ? ` · ${data.profile.region}` : ''}
            {data.profile?.birthday ? ` · 生日 ${data.profile.birthday}` : ''}
            {` · 站内关联作品 ${data.total_works} 部`}
          </p>
          <p style={{ margin: 0, color: '#cbd5e1', lineHeight: 1.7, fontSize: 14 }}>
            {data.profile?.biography || '暂无详细人物简介，管理员可在后台通过 TMDB 一键刮削补全。'}
          </p>
        </div>
      </div>

      {data.directed_works?.length > 0 && (
        <div style={{ marginBottom: 28 }}>
          <h2>执导作品 ({data.directed_works.length})</h2>
          <div className="grid">
            {data.directed_works.map((v) => (
              <Link key={v.id} href={`/video/${v.slug}`} className="card">
                <div className="poster"><img src={v.poster_url} alt={v.title} /></div>
                <h3>{v.title}</h3>
                <p>{v.release_year} · {v.region}</p>
              </Link>
            ))}
          </div>
        </div>
      )}

      {data.starred_works?.length > 0 && (
        <div>
          <h2>参演作品 ({data.starred_works.length})</h2>
          <div className="grid">
            {data.starred_works.map((v) => (
              <Link key={v.id} href={`/video/${v.slug}`} className="card">
                <div className="poster"><img src={v.poster_url} alt={v.title} /></div>
                <h3>{v.title}</h3>
                <p>{v.release_year} · {v.region}</p>
              </Link>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
