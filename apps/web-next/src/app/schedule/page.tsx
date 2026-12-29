import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function SchedulePage({
  searchParams,
}: {
  searchParams: Promise<{ day?: string }>;
}) {
  const sp = await searchParams;
  const data = await publicApi.getSchedule();
  const activeDay = Number(sp.day) || data?.today_weekday || 1;
  const current = data?.days.find((d) => d.weekday === activeDay) || data?.days[0];

  return (
    <section>
      <div className="section-head">
        <h1>追番追剧周更日历</h1>
        <span style={{ fontSize: 13, color: '#94a3b8' }}>每日同步最新连载更新排期</span>
      </div>

      {!data ? (
        <div className="notice">暂无排期数据，请确认 Go 后端服务正常运行。</div>
      ) : (
        <>
          <div className="tabs">
            {data.days.map((d) => (
              <Link
                key={d.weekday}
                href={`/schedule?day=${d.weekday}`}
                className={`tab-pill ${d.weekday === activeDay ? 'active' : ''}`}
              >
                {d.label}
                {d.weekday === data.today_weekday ? ' · 今天' : ''} ({d.videos.length})
              </Link>
            ))}
          </div>

          {!current || current.videos.length === 0 ? (
            <div className="notice">当天暂无排期更新影片。</div>
          ) : (
            <div className="grid">
              {current.videos.map((v) => (
                <Link key={v.id} href={`/video/${v.slug}`} className="card">
                  <div className="poster">
                    <img src={v.poster_url} alt={v.title} />
                    {v.rating > 0 && <span className="score-pill">{v.rating.toFixed(1)}</span>}
                  </div>
                  <h3>{v.title}</h3>
                  <p>{v.remarks || `${v.release_year} · ${v.region}`}</p>
                </Link>
              ))}
            </div>
          )}
        </>
      )}
    </section>
  );
}
