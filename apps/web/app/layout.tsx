import type { Metadata } from 'next';
import './globals.css';
import './rev360-theme.css';
import { initializeDashboardTheme } from '../src/components/dashboardTheme';

export const metadata: Metadata = {
  title: 'ADS Connect',
  description: 'Campaign scheduling and PrintIQ quote workflow',
  icons: {
    icon: [{ url: '/ads-logo.webp', type: 'image/webp' }],
    shortcut: '/ads-logo.webp',
    apple: '/ads-logo.webp',
  },
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: initializeDashboardTheme }} />
      </head>
      <body suppressHydrationWarning>
        <div id="app-root-content">{children}</div>
      </body>
    </html>
  );
}
