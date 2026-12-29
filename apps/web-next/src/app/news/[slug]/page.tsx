import Link from 'next/link';
import { publicApi } from '@/lib/api';

export const dynamic = 'force-dynamic';

export default async function NewsDetailPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const article = await publicApi.getArticleDetail(slug);

  if (!article) {
    return (
      <div className="notice">
        未找到该资讯文章。<Link href="/news" style={{ color: '#e50914', marginLeft: 8 }}>返回资讯列表</Link>
      </div>
    );
  }

  return (
    <article className="panel" style={{ maxWidth: 880, margin: '0 auto' }}>
      <span className="badge">{article.category}</span>
      <h1 style={{ margin: '12px 0 8px', fontSize: 28 }}>{article.title}</h1>
      <div style={{ fontSize: 13, color: '#94a3b8', marginBottom: 18 }}>
        作者：{article.author} · 阅读：{article.hits} · 发布于 {new Date(article.published_at).toLocaleDateString()}
      </div>
      {article.cover_url && (
        <img
          src={article.cover_url}
          alt={article.title}
          style={{ width: '100%', maxHeight: 380, objectFit: 'cover', borderRadius: 12, marginBottom: 20 }}
        />
      )}
      <div
        style={{ lineHeight: 1.85, color: '#e2e8f0', fontSize: 15 }}
        dangerouslySetInnerHTML={{ __html: article.content_html }}
      />
      <div style={{ marginTop: 28 }}>
        <Link href="/news" className="btn-secondary">← 返回资讯列表</Link>
      </div>
    </article>
  );
}
