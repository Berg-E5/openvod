'use client';

import { useEffect, useRef, useState } from 'react';
import Hls from 'hls.js';

interface Props {
  episodeId: number;
  streamUrl: string;
  mode: string;
  iframeUrl?: string;
}

export function HlsPlayer({ episodeId, streamUrl, mode, iframeUrl }: Props) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const [dmInput, setDmInput] = useState('');
  const [dmList, setDmList] = useState<Array<{ id: number; content: string; time_offset: number }>>([]);
  const [statusMsg, setStatusMsg] = useState('');

  const apiBase = process.env.NEXT_PUBLIC_OPENVOD_API_BASE || 'http://127.0.0.1:8080/api/v1/public';

  useEffect(() => {
    if (mode === 'iframe' || !videoRef.current || !streamUrl) return;
    const video = videoRef.current;

    const resolvedUrl = streamUrl.startsWith('/')
      ? apiBase.replace(/\/api\/v1\/public$/, '') + streamUrl
      : streamUrl;

    let hls: Hls | null = null;
    if (Hls.isSupported()) {
      hls = new Hls();
      hls.loadSource(resolvedUrl);
      hls.attachMedia(video);
    } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
      video.src = resolvedUrl;
    }

    return () => {
      if (hls) hls.destroy();
    };
  }, [streamUrl, mode, apiBase]);

  useEffect(() => {
    fetch(`${apiBase}/danmaku?episode_id=${episodeId}`)
      .then((r) => r.json())
      .then((j) => setDmList(j.data?.items || []))
      .catch(() => {});
  }, [episodeId, apiBase]);

  async function sendDanmaku(e: React.FormEvent) {
    e.preventDefault();
    if (!dmInput.trim()) return;
    const timeOffset = Math.floor(videoRef.current?.currentTime || 0);
    try {
      const res = await fetch(`${apiBase}/danmaku`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          episode_id: episodeId,
          time_offset: timeOffset,
          color: '#FFFFFF',
          mode: 0,
          content: dmInput.trim(),
        }),
      });
      if (res.ok) {
        const j = await res.json();
        setDmList((prev) => [...prev, j.data]);
        setDmInput('');
        setStatusMsg('弹幕已发送');
      }
    } catch {
      setStatusMsg('发送失败');
    }
  }

  if (mode === 'iframe') {
    return (
      <iframe
        src={iframeUrl}
        style={{ width: '100%', aspectRatio: '16 / 9', border: 'none', borderRadius: 10 }}
        allowFullScreen
      />
    );
  }

  return (
    <div>
      <video
        ref={videoRef}
        controls
        playsInline
        style={{ width: '100%', aspectRatio: '16 / 9', background: '#000', borderRadius: 10 }}
      />
      <form onSubmit={sendDanmaku} style={{ display: 'flex', gap: 10, marginTop: 12 }}>
        <input
          value={dmInput}
          onChange={(e) => setDmInput(e.target.value)}
          placeholder="发送弹幕..."
          maxLength={100}
          style={{ flex: 1, padding: '9px 12px', borderRadius: 8, background: '#141925', border: '1px solid #28334c', color: '#fff' }}
        />
        <button
          type="submit"
          style={{ padding: '9px 18px', borderRadius: 8, background: '#e50914', color: '#fff', border: 'none', fontWeight: 600, cursor: 'pointer' }}
        >
          发送 ({dmList.length})
        </button>
      </form>
      {statusMsg && <p style={{ fontSize: 12, color: '#6ee7b7', marginTop: 6 }}>{statusMsg}</p>}
    </div>
  );
}
