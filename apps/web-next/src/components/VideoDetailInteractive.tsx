'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import type { PlayLineGroup, VideoDownload } from '@/lib/api';

interface CommentEntry {
  id: number;
  author_name: string;
  content: string;
  rating: number;
  created_at: string;
}

interface Props {
  videoId: number;
  initialUp: number;
  initialDown: number;
  playLines: PlayLineGroup[];
  downloads: VideoDownload[];
}

export function VideoActionsBar({
  videoId,
  firstEpisodeId,
  initialUp,
  initialDown,
}: {
  videoId: number;
  firstEpisodeId?: number;
  initialUp: number;
  initialDown: number;
}) {
  const [up, setUp] = useState(initialUp);
  const [down, setDown] = useState(initialDown);
  const [fav, setFav] = useState(false);
  const [tip, setTip] = useState('');

  useEffect(() => {
    const tok = localStorage.getItem('openvod_member_token');
    if (!tok) return;
    fetch('/api/v1/me/favorites', { headers: { Authorization: `Bearer ${tok}` } })
      .then((r) => (r.ok ? r.json() : null))
      .then((j) => {
        const items = (j?.data?.items || []) as Array<{ video_id: number }>;
        setFav(items.some((it) => it.video_id === videoId));
      })
      .catch(() => {});
  }, [videoId]);

  async function toggleFav() {
    const tok = localStorage.getItem('openvod_member_token');
    if (!tok) {
      setTip('请先前往会员中心登录后收藏');
      return;
    }
    const res = await fetch(`/api/v1/me/favorites/${videoId}`, {
      method: fav ? 'DELETE' : 'POST',
      headers: { Authorization: `Bearer ${tok}` },
    });
    if (res.ok) {
      setFav(!fav);
      setTip(fav ? '已取消收藏' : '已加入我的追剧收藏');
    }
  }

  async function vote(dir: 'up' | 'down') {
    const res = await fetch(`/api/v1/public/videos/${videoId}/vote`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ dir }),
    });
    if (res.ok) {
      const j = (await res.json()) as { data: { up_count: number; down_count: number } };
      setUp(j.data.up_count);
      setDown(j.data.down_count);
    }
  }

  return (
    <div style={{ marginTop: 16 }}>
      <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap' }}>
        {firstEpisodeId && (
          <Link href={`/play/${firstEpisodeId}`} className="btn-primary">
            ▶ 立即播放
          </Link>
        )}
        <button type="button" className="btn-secondary" onClick={toggleFav}>
          {fav ? '★ 已收藏追剧' : '☆ 收藏追剧'}
        </button>
        <button type="button" className="btn-secondary" onClick={() => vote('up')}>
          👍 顶 ({up})
        </button>
        <button type="button" className="btn-secondary" onClick={() => vote('down')}>
          👎 踩 ({down})
        </button>
      </div>
      {tip && <p style={{ margin: '8px 0 0', fontSize: 12.5, color: '#6ee7b7' }}>{tip}</p>}
    </div>
  );
}

export function VideoDetailTabsAndComments({ videoId, playLines, downloads }: Omit<Props, 'initialUp' | 'initialDown'>) {
  const [activeLine, setActiveLine] = useState(0);
  const [reverse, setReverse] = useState(false);
  const [copiedId, setCopiedId] = useState<number | null>(null);
  const [comments, setComments] = useState<CommentEntry[]>([]);
  const [author, setAuthor] = useState('');
  const [rating, setRating] = useState(0);
  const [content, setContent] = useState('');
  const [msg, setMsg] = useState('');

  useEffect(() => {
    fetch(`/api/v1/public/comments?video_id=${videoId}`)
      .then((r) => (r.ok ? r.json() : null))
      .then((j) => setComments((j?.data?.items || []) as CommentEntry[]))
      .catch(() => {});
  }, [videoId]);

  async function submitComment(e: React.FormEvent) {
    e.preventDefault();
    if (!content.trim()) return;
    setMsg('');
    const headers: Record<string, string> = { 'Content-Type': 'application/json' };
    const tok = localStorage.getItem('openvod_member_token');
    if (tok) headers.Authorization = `Bearer ${tok}`;
    const res = await fetch('/api/v1/public/comments', {
      method: 'POST',
      headers,
      body: JSON.stringify({ video_id: videoId, author_name: author.trim(), rating, content: content.trim() }),
    });
    const j = (await res.json().catch(() => null)) as { code?: number; message?: string; data?: CommentEntry & { status?: number } } | null;
    if (res.ok && j?.code === 0) {
      setContent('');
      if (j.data?.status === 0) {
        setMsg('影评已提交，等待管理员审核通过后展示');
      } else if (j.data) {
        setComments((prev) => [j.data!, ...prev]);
        setMsg('影评发表成功！');
      }
    } else {
      setMsg(j?.message || '发表失败');
    }
  }

  const currentLine = playLines[activeLine];
  const episodes = currentLine ? (reverse ? [...currentLine.episodes].reverse() : currentLine.episodes) : [];

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 28, marginTop: 28 }}>
      <section className="panel">
        <div className="section-head" style={{ marginBottom: 14 }}>
          <h2 style={{ fontSize: 18 }}>播放线路与选集</h2>
          {playLines.length > 0 && (
            <button type="button" className="btn-secondary" onClick={() => setReverse((r) => !r)}>
              {reverse ? '正序排列 ↑' : '倒序排列 ↓'}
            </button>
          )}
        </div>
        {playLines.length === 0 ? (
          <p style={{ margin: 0, color: '#94a3b8' }}>当前暂无可用播放线路。</p>
        ) : (
          <>
            <div className="tabs" style={{ marginBottom: 14 }}>
              {playLines.map((line, idx) => (
                <button
                  key={line.source.id}
                  type="button"
                  className={`tab-pill ${idx === activeLine ? 'active' : ''}`}
                  onClick={() => setActiveLine(idx)}
                >
                  {line.source.name} ({line.episodes.length}集)
                </button>
              ))}
            </div>
            <div className="ep-list">
              {episodes.map((ep) => (
                <Link key={ep.id} href={`/play/${ep.id}`} className="ep-btn">
                  {ep.is_vip ? '👑 ' : ''}
                  {ep.title}
                </Link>
              ))}
            </div>
          </>
        )}
      </section>

      {downloads.length > 0 && (
        <section className="panel">
          <h2 style={{ margin: '0 0 14px', fontSize: 18 }}>网盘 / 磁力资源下载</h2>
          <div className="form-stack">
            {downloads.map((dl) => (
              <div
                key={dl.id}
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  alignItems: 'center',
                  flexWrap: 'wrap',
                  gap: 10,
                  padding: '10px 14px',
                  borderRadius: 10,
                  background: '#161c2c',
                  border: '1px solid #242d46',
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                  <span className="badge">{dl.provider}</span>
                  <strong>{dl.title}</strong>
                  {dl.file_size && <span style={{ fontSize: 12, color: '#94a3b8' }}>{dl.file_size}</span>}
                  {dl.extract_code && (
                    <span style={{ fontSize: 12, color: '#fcd34d' }}>提取码：{dl.extract_code}</span>
                  )}
                </div>
                <div style={{ display: 'flex', gap: 8 }}>
                  {dl.extract_code && (
                    <button
                      type="button"
                      className="btn-secondary"
                      onClick={() => {
                        void navigator.clipboard?.writeText(dl.extract_code);
                        setCopiedId(dl.id);
                      }}
                    >
                      {copiedId === dl.id ? '已复制' : '复制提取码'}
                    </button>
                  )}
                  <a href={dl.download_url} target="_blank" rel="noopener noreferrer" className="btn-primary">
                    前往下载 ↗
                  </a>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      <section className="panel">
        <h2 style={{ margin: '0 0 14px', fontSize: 18 }}>影评与讨论 ({comments.length})</h2>
        <form className="form-stack" style={{ marginBottom: 18 }} onSubmit={submitComment}>
          <div className="form-row">
            <input className="input" placeholder="你的昵称（选填）" value={author} onChange={(e) => setAuthor(e.target.value)} />
            <select className="input" style={{ maxWidth: 160 }} value={rating} onChange={(e) => setRating(Number(e.target.value))}>
              <option value={0}>不评分</option>
              <option value={10}>10 分 · 神作</option>
              <option value={8}>8 分 · 推荐</option>
              <option value={6}>6 分 · 还行</option>
              <option value={4}>4 分 · 一般</option>
            </select>
          </div>
          <textarea
            className="input"
            rows={3}
            placeholder="写下你的观影感受..."
            value={content}
            onChange={(e) => setContent(e.target.value)}
          />
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
            <span style={{ fontSize: 12.5, color: '#6ee7b7' }}>{msg}</span>
            <button type="submit" className="btn-primary">发表评论</button>
          </div>
        </form>

        {comments.length === 0 ? (
          <p style={{ margin: 0, color: '#94a3b8', fontSize: 13.5 }}>暂无影评，来抢沙发吧！</p>
        ) : (
          <div className="form-stack">
            {comments.map((c) => (
              <div key={c.id} className="gbook-item">
                <div style={{ display: 'flex', gap: 10, alignItems: 'center', marginBottom: 6, fontSize: 12.5, color: '#94a3b8' }}>
                  <strong style={{ color: '#f8fafc', fontSize: 14 }}>{c.author_name || '影迷'}</strong>
                  {c.rating > 0 && <span className="badge" style={{ background: '#f59e0b', color: '#111' }}>{c.rating} 分</span>}
                  <span>{new Date(c.created_at).toLocaleString()}</span>
                </div>
                <p style={{ margin: 0, fontSize: 14, color: '#e2e8f0' }}>{c.content}</p>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
