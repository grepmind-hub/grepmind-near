/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  basePath: '/customer',
  skipTrailingSlashRedirect: true,
  async rewrites() {
    return [{
      source: '/api/v1/:path*',
      destination: `${process.env.API_PROXY_TARGET || 'http://api:8080/api/v1'}/:path*`,
      basePath: false,
    }];
  },
  images: {
    unoptimized: true,
    // 9B.7: restricted optimizer hosts (was wildcard '**' — an open proxy).
    remotePatterns: [
      { protocol: 'https', hostname: 'api.abashyaka.com' },
      { protocol: 'https', hostname: 'abashyaka.com' },
      { protocol: 'https', hostname: 'images.unsplash.com' },
      { protocol: 'https', hostname: '**.abashyaka.com' },
    ],
  },
  // 9B.7 indexation policy: authenticated/staging surfaces stay noindex
  // until the production launch flip (NEXT_PUBLIC_INDEXABLE=true at 9B.8).
  async headers() {
    if (process.env.NEXT_PUBLIC_INDEXABLE === 'true') return [];
    return [
      {
        source: '/:path*',
        headers: [{ key: 'X-Robots-Tag', value: 'noindex, nofollow' }],
      },
    ];
  },
};

module.exports = nextConfig;
