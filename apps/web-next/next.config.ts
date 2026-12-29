import type { NextConfig } from 'next';

const backendOrigin = process.env.OPENVOD_BACKEND_ORIGIN || 'http://127.0.0.1:8080';

const nextConfig: NextConfig = {
  images: {
    unoptimized: true,
  },
  async rewrites() {
    return [
      { source: '/api/v1/:path*', destination: `${backendOrigin}/api/v1/:path*` },
      { source: '/manifest.json', destination: `${backendOrigin}/manifest.json` },
      { source: '/sw.js', destination: `${backendOrigin}/sw.js` },
      { source: '/pwa-icon.svg', destination: `${backendOrigin}/pwa-icon.svg` },
      { source: '/poster-fallback.svg', destination: `${backendOrigin}/poster-fallback.svg` },
    ];
  },
};

export default nextConfig;
