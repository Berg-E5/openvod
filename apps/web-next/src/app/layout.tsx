import type { Metadata } from 'next';
import Link from 'next/link';
import { publicApi } from '@/lib/api';
import './globals.css';

export const metadata: Metadata = {
  title: 'OpenVOD Headless Next.js 前台',
  description: 'OpenVOD 开源影视 CMS 旗舰 Next.js 前台骨架',
};

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  const boot = await publicApi.getBootstrap();

  return (
    <html lang="zh-CN">
      <body>
        <header className="topbar">
          <div className="wrap topbar-inner">
            <Link href="/" className="brand">
              {boot?.site_name || 'OpenVOD'} <small>Next.js</small>
            </Link>
            <nav className="nav">
              <Link href="/">首页</Link>
              {(boot?.categories ?? []).map((cat) => (
                <Link key={cat.id} href={`/browse?category=${cat.slug}`}>
                  {cat.name}
                </Link>
              ))}
            </nav>
            <form action="/browse" method="get" style={{ display: 'flex', gap: 8, marginLeft: 'auto' }}>
              <input
                name="q"
                placeholder="搜索影片..."
                style={{ padding: '7px 11px', borderRadius: 8, background: '#141925', border: '1px solid #263147', color: '#fff' }}
              />
              <button
                type="submit"
                style={{ padding: '7px 14px', borderRadius: 8, background: '#e50914', color: '#fff', border: 'none', fontWeight: 600, cursor: 'pointer' }}
              >
                搜索
              </button>
            </form>
          </div>
        </header>
        <main className="wrap main">{children}</main>
      </body>
    </html>
  );
}
