'use client';

import { useEffect, useRef, useState } from 'react';
import { useRouter } from 'next/navigation';
import Hls from 'hls.js';

interface Props {
  episodeId: number;
  streamUrl: string;
  mode: string;
  iframeUrl?: string;
  fallbackParsers?: string[];
  failoverEpisodeIds?: number[];
}

export function HlsPlayer({
  episodeId,
  streamUrl,
  mode,
  iframeUrl,
  fallbackParsers = [],
  failoverEpisodeIds = [],
}: Props) {
  const router = useRouter();
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const [dmInput, setDmInput] = useState('');
  const [dmList, setDmList] = useState<Array<{ id: number; content: string; time_offset: number }>>([]);
  const [statusMsg, setStatusMsg] = useState('');
  const [activeIframe, setActiveIframe] = useState(iframeUrl || '');

  useEffect(() => {
    setActiveIframe(iframeUrl || '');
  }, [iframeUrl]);

  useEffect(() => {
    if (mode === 'iframe' || !videoRef.current || !streamUrl) return;
    const video = videoRef.current;

    let hls: Hls | null = null;
    let switched = false;
    const triggerFailover = () => {
      if (switched || failoverEpisodeIds.length === 0) return;
      switched = true;
      const nextId = failoverEpisodeIds[0];
      setStatusMsg('当前线路加载失败，正在自动切换备用线路...');
      setTimeout(() => router.push(`/play/${nextId}`), 900);
    };

    if (mode === 'mp4') {
      video.src = streamUrl;
      video.addEventListener('error', triggerFailover, { once: true });
    } else if (Hls.isSupported()) {
      hls = new Hls();
      hls.loadSource(streamUrl);
      hls.attachMedia(video);
      hls.on(Hls.Events.ERROR, (_ev, data) => {
        if (data.fatal) triggerFailover();
      });
    } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
      video.src = streamUrl;
      video.addEventListener('error', triggerFailover, { once: true });
    }

    return () => {
      if (hls) hls.destroy();
    };
  }, [streamUrl, mode, failoverEpisodeIds, router]);

  useEffect(() => {
    fetch(`/api/v1/public/danmaku?episode_id=${episodeId}`)
      .then((r) => (r.ok ? r.json() : null))
      .then((j) => setDmList(j?.data?.items || []))
      .catch(() => {});
  }, [episodeId]);

  async function sendDanmaku(e: React.FormEvent) {
    e.preventDefault();
    if (!dmInput.trim()) return;
    const timeOffset = Math.floor(videoRef.current?.currentTime || 0);
    try {
      const headers: Record<string, string> = { 'Content-Type': 'application/json' };
      const tok = localStorage.getItem('openvod_member_token');
      if (tok) headers.Authorization = `Bearer ${tok}`;
      const res = await fetch('/api/v1/public/danmaku', {
        method: 'POST',
        headers,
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
    const allParsers = [iframeUrl || '', ...fallbackParsers].filter(Boolean);
    return (
      <div>
        <iframe
          src={activeIframe}
          style={{ width: '100%', aspectRatio: '16 / 9', border: 'none', borderRadius: 10, background: '#000' }}
          referrerPolicy="no-referrer"
          allow="autoplay; fullscreen; encrypted-media; picture-in-picture"
          allowFullScreen
        />
        {allParsers.length > 1 && (
          <div className="tabs" style={{ marginTop: 12, marginBottom: 0 }}>
            {allParsers.map((u, i) => (
              <button
                key={u}
                type="button"
                className={`tab-pill ${activeIframe === u ? 'active' : ''}`}
                onClick={() => setActiveIframe(u)}
              >
                {i === 0 ? '主解析接口' : `备用解析 ${i}`}
              </button>
            ))}
          </div>
        )}
      </div>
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
          className="input"
          value={dmInput}
          onChange={(e) => setDmInput(e.target.value)}
          placeholder="发送弹幕..."
          maxLength={100}
        />
        <button type="submit" className="btn-primary">
          发送 ({dmList.length})
        </button>
      </form>
      {statusMsg && <p style={{ fontSize: 12.5, color: '#6ee7b7', marginTop: 8 }}>{statusMsg}</p>}
    </div>
  );
}
