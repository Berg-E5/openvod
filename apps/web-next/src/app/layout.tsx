import type { Metadata } from 'next';
import Link from 'next/link';
import { publicApi } from '@/lib/api';
import './globals.css';

export const metadata: Metadata = {
  title: 'OpenVOD Headless Next.js 前台',
  description: 'OpenVOD 开源影视 CMS 全端 Headless Next.js 15 前台应用',
  manifest: '/manifest.json',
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
              {(boot?.categories ?? []).slice(0, 5).map((cat) => (
                <Link key={cat.id} href={`/browse?category=${cat.slug}`}>
                  {cat.name}
                </Link>
              ))}
              <Link href="/rank">排行榜</Link>
              <Link href="/schedule">追番表</Link>
              <Link href="/topics">专题</Link>
              <Link href="/news">资讯</Link>
              <Link href="/actors">明星</Link>
              <Link href="/gbook">求片</Link>
            </nav>
            <div className="topbar-actions">
              <form action="/browse" method="get" className="search-box">
                <input name="q" placeholder="搜索片名、演员..." />
                <button type="submit">搜索</button>
              </form>
              <Link href="/user" className="user-entry">会员中心</Link>
            </div>
          </div>
        </header>
        <main className="wrap main">{children}</main>
        <footer className="footer">
          <div className="wrap">OpenVOD CMS Headless Next.js 15 Storefront · Powered by Go ViewModel API</div>
        </footer>
      </body>
    </html>
  );
}
