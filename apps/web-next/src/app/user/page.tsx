'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';

interface MemberProfile {
  id: number;
  username: string;
  email: string;
  nickname: string;
  points: number;
  invite_code: string;
  vip_expire_at?: string | null;
  group?: { id: number; name: string; can_watch_vip: boolean; ad_free: boolean };
}

interface MemberGroup {
  id: number;
  name: string;
  level: number;
  points_day: number;
  points_week: number;
  points_month: number;
  points_year: number;
  can_watch_vip: boolean;
  ad_free: boolean;
}

interface HistoryItem {
  id: number;
  video_id: number;
  episode_id: number;
  progress_sec: number;
  video?: { slug: string; title: string; poster_url: string };
}

interface FavItem {
  id: number;
  video_id: number;
  video?: { slug: string; title: string; poster_url: string; release_year: number; region: string };
}

const TOKEN_KEY = 'openvod_member_token';

export default function UserCenterPage() {
  const [token, setToken] = useState('');
  const [user, setUser] = useState<MemberProfile | null>(null);
  const [groups, setGroups] = useState<MemberGroup[]>([]);
  const [histories, setHistories] = useState<HistoryItem[]>([]);
  const [favorites, setFavorites] = useState<FavItem[]>([]);
  const [mode, setMode] = useState<'login' | 'register' | 'reset'>('login');
  const [username, setUsername] = useState('');
  const [email, setEmail] = useState('');
  const [emailCode, setEmailCode] = useState('');
  const [inviteCode, setInviteCode] = useState('');
  const [password, setPassword] = useState('');
  const [cardCode, setCardCode] = useState('');
  const [cooldown, setCooldown] = useState(0);
  const [notice, setNotice] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const loadSession = useCallback(async (tok: string) => {
    if (!tok) {
      setUser(null);
      return;
    }
    try {
      const headers = { Authorization: `Bearer ${tok}` };
      const [meRes, grpRes, histRes, favRes] = await Promise.all([
        fetch('/api/v1/me', { headers }),
        fetch('/api/v1/public/member-groups'),
        fetch('/api/v1/me/histories', { headers }),
        fetch('/api/v1/me/favorites', { headers }),
      ]);
      if (!meRes.ok) throw new Error('expired');
      const meJ = (await meRes.json()) as { data: MemberProfile };
      setUser(meJ.data);
      if (grpRes.ok) {
        const gJ = (await grpRes.json()) as { data: { items: MemberGroup[] } };
        setGroups((gJ.data?.items ?? []).filter((g) => g.level > 0));
      }
      if (histRes.ok) {
        const hJ = (await histRes.json()) as { data: { items: HistoryItem[] } };
        setHistories(hJ.data?.items ?? []);
      }
      if (favRes.ok) {
        const fJ = (await favRes.json()) as { data: { items: FavItem[] } };
        setFavorites(fJ.data?.items ?? []);
      }
    } catch {
      localStorage.removeItem(TOKEN_KEY);
      setToken('');
      setUser(null);
    }
  }, []);

  useEffect(() => {
    const saved = localStorage.getItem(TOKEN_KEY) || '';
    if (saved) {
      setToken(saved);
      void loadSession(saved);
    }
  }, [loadSession]);

  useEffect(() => {
    if (cooldown <= 0) return;
    const t = setTimeout(() => setCooldown((c) => c - 1), 1000);
    return () => clearTimeout(t);
  }, [cooldown]);

  async function sendEmailCode() {
    if (!email.includes('@')) {
      setNotice({ type: 'err', text: '请先填写有效的邮箱地址' });
      return;
    }
    setNotice(null);
    const res = await fetch('/api/v1/auth/send-code', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, purpose: mode === 'reset' ? 'reset_password' : 'register' }),
    });
    const j = (await res.json()) as { code: number; message: string };
    if (!res.ok || j.code !== 0) {
      setNotice({ type: 'err', text: j.message || '发送验证码失败' });
      return;
    }
    setCooldown(60);
    setNotice({ type: 'ok', text: '6 位验证码已发送至邮箱，10 分钟内有效' });
  }

  async function submitAuth(e: React.FormEvent) {
    e.preventDefault();
    setNotice(null);
    if (mode === 'reset') {
      const res = await fetch('/api/v1/auth/reset-password', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, code: emailCode, new_password: password }),
      });
      const j = (await res.json()) as { code: number; message: string };
      if (!res.ok || j.code !== 0) {
        setNotice({ type: 'err', text: j.message || '重置失败' });
        return;
      }
      setMode('login');
      setUsername(email);
      setPassword('');
      setNotice({ type: 'ok', text: '密码重置成功，请使用新密码登录' });
      return;
    }
    const endpoint = mode === 'register' ? '/api/v1/auth/register' : '/api/v1/auth/login';
    const payload =
      mode === 'register'
        ? { username, email, email_code: emailCode, password, invite_code: inviteCode }
        : { identifier: username, password };
    const res = await fetch(endpoint, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const j = (await res.json()) as { code: number; message: string; data?: { access_token: string } };
    if (!res.ok || j.code !== 0 || !j.data?.access_token) {
      setNotice({ type: 'err', text: j.message || '认证失败' });
      return;
    }
    localStorage.setItem(TOKEN_KEY, j.data.access_token);
    setToken(j.data.access_token);
    await loadSession(j.data.access_token);
  }

  async function doCheckin() {
    const res = await fetch('/api/v1/me/checkin', {
      method: 'POST',
      headers: { Authorization: `Bearer ${token}` },
    });
    const j = (await res.json()) as { code: number; message: string; data?: { points_awarded: number } };
    if (!res.ok || j.code !== 0) {
      setNotice({ type: 'err', text: j.message || '今日已签到' });
      return;
    }
    setNotice({ type: 'ok', text: `签到成功！获得 +${j.data?.points_awarded ?? 10} 积分` });
    await loadSession(token);
  }

  async function doRedeem(e: React.FormEvent) {
    e.preventDefault();
    if (!cardCode.trim()) return;
    const res = await fetch('/api/v1/me/redeem', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
      body: JSON.stringify({ code: cardCode.trim() }),
    });
    const j = (await res.json()) as { code: number; message: string };
    if (!res.ok || j.code !== 0) {
      setNotice({ type: 'err', text: j.message || '卡密核销失败' });
      return;
    }
    setCardCode('');
    setNotice({ type: 'ok', text: '卡密核销成功，会员权益已到账！' });
    await loadSession(token);
  }

  async function upgradeGroup(groupId: number, cycle: string) {
    const res = await fetch('/api/v1/me/upgrade-group', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
      body: JSON.stringify({ group_id: groupId, cycle }),
    });
    const j = (await res.json()) as { code: number; message: string };
    if (!res.ok || j.code !== 0) {
      setNotice({ type: 'err', text: j.message || '积分升级失败' });
      return;
    }
    setNotice({ type: 'ok', text: '会员组升级成功！' });
    await loadSession(token);
  }

  function logout() {
    localStorage.removeItem(TOKEN_KEY);
    setToken('');
    setUser(null);
  }

  if (!user) {
    return (
      <section style={{ maxWidth: 440, margin: '28px auto' }} className="panel">
        <div className="tabs" style={{ marginBottom: 16 }}>
          <button type="button" className={`tab-pill ${mode === 'login' ? 'active' : ''}`} onClick={() => setMode('login')}>
            登录
          </button>
          <button type="button" className={`tab-pill ${mode === 'register' ? 'active' : ''}`} onClick={() => setMode('register')}>
            注册会员
          </button>
          <button type="button" className={`tab-pill ${mode === 'reset' ? 'active' : ''}`} onClick={() => setMode('reset')}>
            找回密码
          </button>
        </div>

        {notice && <div className={notice.type === 'ok' ? 'alert-ok' : 'alert-err'} style={{ marginBottom: 12 }}>{notice.text}</div>}

        <form className="form-stack" onSubmit={submitAuth}>
          {mode !== 'reset' && (
            <input
              className="input"
              required
              placeholder={mode === 'register' ? '用户名（至少 3 位）' : '用户名或邮箱'}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
          )}
          {mode !== 'login' && (
            <>
              <input
                className="input"
                type="email"
                required={mode === 'reset'}
                placeholder={mode === 'reset' ? '注册时绑定的邮箱' : '邮箱（选填，若开启验证则必填）'}
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
              <div className="form-row">
                <input
                  className="input"
                  maxLength={6}
                  required={mode === 'reset'}
                  placeholder="6 位邮箱验证码"
                  value={emailCode}
                  onChange={(e) => setEmailCode(e.target.value)}
                />
                <button type="button" className="btn-secondary" disabled={cooldown > 0} onClick={sendEmailCode}>
                  {cooldown > 0 ? `${cooldown}s` : '获取验证码'}
                </button>
              </div>
            </>
          )}
          {mode === 'register' && (
            <input
              className="input"
              placeholder="好友邀请码（选填）"
              value={inviteCode}
              onChange={(e) => setInviteCode(e.target.value)}
            />
          )}
          <input
            className="input"
            type="password"
            required
            placeholder={mode === 'reset' ? '设置新密码（至少 6 位）' : '密码（至少 6 位）'}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          <button type="submit" className="btn-primary">
            {mode === 'login' ? '立即登录' : mode === 'register' ? '注册账号' : '重置密码'}
          </button>
        </form>
      </section>
    );
  }

  return (
    <section>
      <div className="panel" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 16, marginBottom: 24 }}>
        <div>
          <h1 style={{ margin: '0 0 6px' }}>{user.nickname || user.username}</h1>
          <div style={{ fontSize: 13, color: '#94a3b8' }}>
            会员等级：<strong style={{ color: '#f59e0b' }}>{user.group?.name || '普通会员'}</strong> · 当前积分：<strong>{user.points}</strong> · 邀请码：<code>{user.invite_code}</code>
          </div>
        </div>
        <div style={{ display: 'flex', gap: 10 }}>
          <button type="button" className="btn-primary" onClick={doCheckin}>每日签到领积分</button>
          <button type="button" className="btn-secondary" onClick={logout}>退出登录</button>
        </div>
      </div>

      {notice && <div className={notice.type === 'ok' ? 'alert-ok' : 'alert-err'} style={{ marginBottom: 18 }}>{notice.text}</div>}

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))', gap: 18, marginBottom: 28 }}>
        <form className="panel form-stack" onSubmit={doRedeem}>
          <h3 style={{ margin: 0 }}>卡密兑换 VIP / 积分</h3>
          <div className="form-row">
            <input className="input" placeholder="输入站长派发的卡密码..." value={cardCode} onChange={(e) => setCardCode(e.target.value)} />
            <button type="submit" className="btn-primary">立即核销</button>
          </div>
        </form>

        <div className="panel">
          <h3 style={{ margin: '0 0 10px' }}>积分升级 VIP 会员组</h3>
          {groups.length === 0 ? (
            <p style={{ margin: 0, fontSize: 13, color: '#94a3b8' }}>暂无可升级的 VIP 会员组。</p>
          ) : (
            <div className="form-stack">
              {groups.map((g) => (
                <div key={g.id} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                  <span>
                    <strong>{g.name}</strong> {g.ad_free ? '· 免广告' : ''}
                  </span>
                  <div style={{ display: 'flex', gap: 6 }}>
                    {g.points_day > 0 && (
                      <button type="button" className="btn-secondary" onClick={() => upgradeGroup(g.id, 'day')}>
                        日 {g.points_day}分
                      </button>
                    )}
                    {g.points_month > 0 && (
                      <button type="button" className="btn-secondary" onClick={() => upgradeGroup(g.id, 'month')}>
                        月 {g.points_month}分
                      </button>
                    )}
                    {g.points_year > 0 && (
                      <button type="button" className="btn-secondary" onClick={() => upgradeGroup(g.id, 'year')}>
                        年 {g.points_year}分
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {histories.length > 0 && (
        <div style={{ marginBottom: 28 }}>
          <h2>最近观看历史 ({histories.length})</h2>
          <div className="grid">
            {histories.map((h) => (
              <Link key={h.id} href={`/play/${h.episode_id}`} className="card">
                <div className="poster">
                  {h.video?.poster_url && <img src={h.video.poster_url} alt={h.video.title} />}
                </div>
                <h3>{h.video?.title || `影片 #${h.video_id}`}</h3>
                <p>上次看到 {Math.floor(h.progress_sec / 60)} 分 {h.progress_sec % 60} 秒</p>
              </Link>
            ))}
          </div>
        </div>
      )}

      <div>
        <h2>我的追剧收藏 ({favorites.length})</h2>
        {favorites.length === 0 ? (
          <div className="notice">还没有收藏影片，去片库逛逛吧！</div>
        ) : (
          <div className="grid">
            {favorites.map((f) => (
              <Link key={f.id} href={`/video/${f.video?.slug || f.video_id}`} className="card">
                <div className="poster">
                  {f.video?.poster_url && <img src={f.video.poster_url} alt={f.video.title} />}
                </div>
                <h3>{f.video?.title || `影片 #${f.video_id}`}</h3>
                <p>{f.video?.release_year} · {f.video?.region}</p>
              </Link>
            ))}
          </div>
        )}
      </div>
    </section>
  );
}
