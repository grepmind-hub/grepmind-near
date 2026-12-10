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
    remotePatterns: [
      { protocol: 'https', hostname: '**' },
      { protocol: 'http', hostname: '**' },
    ],
  },
};

module.exports = nextConfig;
