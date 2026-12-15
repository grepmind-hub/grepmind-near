import type { Config } from 'tailwindcss';

const config: Config = {
  darkMode: 'class',
  content: ['./app/**/*.{ts,tsx}', './components/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        primary: '#00545B',
        accent: '#008C95',
        mint: '#28B7A4',
        pearl: '#F3F7F8',
        teal: {
          DEFAULT: '#008C95',
          deep: '#00545B',
          ocean: '#0B3D44',
        },
        ink: '#0F172A',
        muted: '#475569',
        surface: '#F3F7F8',
        success: '#10B981',
        warning: '#F59E0B',
        danger: '#EF4444',
        info: '#0EA5E9',
      },
      fontFamily: {
        sans: ['var(--font-inter)', 'Inter', '-apple-system', 'BlinkMacSystemFont', 'Segoe UI', 'Roboto', 'sans-serif'],
      },
      borderRadius: {
        card: '16px',
      },
    },
  },
  plugins: [],
};

export default config;
