import type { Metadata } from 'next';
import './globals.css';
import './wave-animations.css';
import { CartProvider } from '@/lib/store';
import { SiteHeader } from '@/components/SiteHeader';
import { SiteFooter } from '@/components/SiteFooter';

export const metadata: Metadata = {
  title: 'Abashyaka — Everything Nearby',
  description: 'Discover local shops, services, doctors and offers near you in Jajpur & Cuttack.',
  icons: { icon: '/customer/abashyaka_logo.png' },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className="min-h-screen font-sans antialiased">
        <CartProvider>
          <SiteHeader />
          <main>{children}</main>
          <SiteFooter />
        </CartProvider>
      </body>
    </html>
  );
}
