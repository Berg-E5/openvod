import { publicApi } from '@/lib/api';
import GbookForm from '@/components/GbookForm';

export const dynamic = 'force-dynamic';

export default async function GbookPage() {
  const data = await publicApi.getGuestbook();
  const items = data?.items ?? [];

  return (
    <section style={{ maxWidth: 880, margin: '0 auto' }}>
      <div className="section-head">
        <h1>求片与留言板</h1>
        <span style={{ fontSize: 13, color: '#94a3b8' }}>找不到想看的影片？在这里告诉站长</span>
      </div>

      <GbookForm />

      {items.length === 0 ? (
        <div className="notice">暂无公开留言，快来提交第一条求片需求吧！</div>
      ) : (
        <div className="form-stack">
          {items.map((g) => (
            <div key={g.id} className="gbook-item">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 6 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  <strong>{g.author_name || '影迷'}</strong>
                  <span className="badge" style={{ background: g.category === 'request' ? '#2563eb' : '#475569' }}>
                    {g.category === 'request' ? '求片' : '建议'}
                  </span>
                  {g.status === 'fulfilled' && (
                    <span className="badge" style={{ background: '#059669' }}>已补片</span>
                  )}
                </div>
                <span style={{ fontSize: 12, color: '#64748b' }}>
                  {new Date(g.created_at).toLocaleDateString()}
                </span>
              </div>
              <p style={{ margin: 0, color: '#e2e8f0', fontSize: 14 }}>{g.content}</p>
              {g.admin_reply && (
                <div className="gbook-reply">
                  <strong>站长回复：</strong>
                  {g.admin_reply}
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
