'use client';

import { useState } from 'react';
import { useRouter } from 'next/navigation';

export default function GbookForm() {
  const router = useRouter();
  const [authorName, setAuthorName] = useState('');
  const [category, setCategory] = useState<'request' | 'feedback'>('request');
  const [content, setContent] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [msg, setMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!content.trim()) return;
    setSubmitting(true);
    setMsg(null);
    try {
      const token = typeof window !== 'undefined' ? localStorage.getItem('openvod_member_token') : '';
      const headers: Record<string, string> = { 'Content-Type': 'application/json' };
      if (token) headers.Authorization = `Bearer ${token}`;
      const res = await fetch('/api/v1/public/gbook', {
        method: 'POST',
        headers,
        body: JSON.stringify({ author_name: authorName.trim(), category, content: content.trim() }),
      });
      const json = (await res.json()) as { code: number; message: string };
      if (!res.ok || json.code !== 0) throw new Error(json.message || '提交失败');
      setContent('');
      setMsg({ type: 'ok', text: '留言已提交！站长补片后会在此页面回复您。' });
      router.refresh();
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '提交失败' });
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <form className="panel form-stack" style={{ marginBottom: 24 }} onSubmit={onSubmit}>
      <h2 style={{ margin: 0, fontSize: 18 }}>提交求片或改进建议</h2>
      {msg && <div className={msg.type === 'ok' ? 'alert-ok' : 'alert-err'}>{msg.text}</div>}
      <div className="form-row">
        <input
          className="input"
          placeholder="您的昵称（选填）"
          value={authorName}
          onChange={(e) => setAuthorName(e.target.value)}
        />
        <select
          className="input"
          style={{ maxWidth: 160 }}
          value={category}
          onChange={(e) => setCategory(e.target.value as 'request' | 'feedback')}
        >
          <option value="request">求片补档</option>
          <option value="feedback">功能建议</option>
        </select>
      </div>
      <textarea
        className="input"
        rows={3}
        required
        placeholder="请写明片名、年份或期望清晰度（如：流浪地球2 2023 4K）..."
        value={content}
        onChange={(e) => setContent(e.target.value)}
      />
      <div>
        <button type="submit" className="btn-primary" disabled={submitting}>
          {submitting ? '提交中...' : '发布留言'}
        </button>
      </div>
    </form>
  );
}
