import type { MetadataRoute } from 'next';

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: 'Abashyaka — Everything Nearby',
    short_name: 'Abashyaka',
    description: 'Local shops, food, groceries, doctors, services and transport near you.',
    start_url: '/customer/',
    scope: '/customer/',
    display: 'standalone',
    background_color: '#F3F7F8',
    theme_color: '#00545B',
    icons: [
      {
        src: '/customer/abashyaka_logo.png',
        sizes: '512x512',
        type: 'image/png',
        purpose: 'any',
      },
    ],
  };
}
