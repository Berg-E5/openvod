import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function HomePage() {
  const home = await publicApi.getHome();

  if (!home) {
    return (
      <div className="notice">
        <h2>Headless Next.js 前台骨架已就绪</h2>
        <p>当前未检测到运行中的 Go 后端服务（默认地址：<code>http://127.0.0.1:8080/api/v1/public</code>）。</p>
        <p>启动 Go 主服务后刷新本页，将通过同一套 ViewModel API 自动渲染首页轮播、分类片单与详情播放页。</p>
      </div>
    );
  }

  return (
    <section>
      <h2>最新上线</h2>
      <div className="grid">
        {home.latest.map((v) => (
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
  );
}
