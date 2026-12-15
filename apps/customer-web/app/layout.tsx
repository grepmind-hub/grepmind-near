import type { Metadata } from 'next';
import { Inter, Noto_Sans_Oriya } from 'next/font/google';
import './globals.css';
import './wave-animations.css';
import { CartProvider } from '@/lib/store';
import { SiteHeader } from '@/components/SiteHeader';
import { SiteFooter } from '@/components/SiteFooter';
import { LocationServiceModal } from '@/components/LocationServiceModal';
import { CartDrawer } from '@/components/CartDrawer';
import { MobileBottomNav } from '@/components/MobileBottomNav';
import { LaunchAnnouncementBar } from '@/components/LaunchAnnouncementBar';

const inter = Inter({
  subsets: ['latin'],
  variable: '--font-inter',
  display: 'swap',
});

const notoOriya = Noto_Sans_Oriya({
  subsets: ['oriya'],
  weight: ['400', '600', '700'],
  variable: '--font-oriya',
  display: 'swap',
});

export const metadata: Metadata = {
  title: 'Abashyaka — Everything Nearby',
  description: 'Discover local shops, services, doctors, transport and offers near you in Odisha.',
  manifest: '/customer/manifest.webmanifest',
  icons: { icon: '/customer/abashyaka_logo.png', apple: '/customer/abashyaka_logo.png' },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${inter.variable} ${notoOriya.variable}`} suppressHydrationWarning>
      <body className="min-h-screen font-sans antialiased">
        <CartProvider>
          <LaunchAnnouncementBar />
          <SiteHeader />
          <main>{children}</main>
          <SiteFooter />
          <LocationServiceModal />
          <CartDrawer />
          <MobileBottomNav />
        </CartProvider>
      </body>
    </html>
  );
}
