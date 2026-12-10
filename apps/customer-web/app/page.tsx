import type { Metadata } from 'next';
import HomeView from '@/components/HomeView';

export const metadata: Metadata = {
  title: 'Abashyaka — Everything Nearby',
  description: 'Discover local shops, services, doctors and offers near you.',
};

export default function HomePage() {
  return <HomeView />;
}
