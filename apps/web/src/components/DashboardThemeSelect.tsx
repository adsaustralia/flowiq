'use client';

import { useEffect, useState } from 'react';
import { Moon, Sun } from 'lucide-react';

import { STORAGE_KEY } from './dashboardTheme';
type Theme = 'existing' | 'lavender';

export function DashboardThemeSelect() {
  const [theme, setTheme] = useState<Theme>('existing');

  useEffect(() => {
    setTheme(document.documentElement.dataset.rev360Theme === 'lavender' ? 'lavender' : 'existing');
  }, []);

  return (
    <button
        type="button"
        role="switch"
        aria-label="Light theme"
        aria-checked={theme === 'lavender'}
        title={`Switch to ${theme === 'lavender' ? 'dark' : 'light'} theme`}
        className="rev360-field flex h-9 items-center gap-2.5 rounded-full border border-violet-300/25 bg-[#15122b]/90 px-3 text-slate-200 transition hover:border-violet-400 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-violet-400 focus-visible:ring-offset-2"
        onClick={() => {
          const next: Theme = theme === 'lavender' ? 'existing' : 'lavender';
          setTheme(next);
          document.documentElement.dataset.rev360Theme = next;
          try {
            window.localStorage.setItem(STORAGE_KEY, next);
          } catch {
            // The selection still applies for the current page.
          }
        }}
    >
      {theme === 'lavender' ? <Sun aria-hidden="true" className="h-4 w-4" /> : <Moon aria-hidden="true" className="h-4 w-4" />}
      <span className="text-[11px] font-semibold">{theme === 'lavender' ? 'Light' : 'Dark'}</span>
      <span aria-hidden="true" className={`flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors ${theme === 'lavender' ? 'bg-violet-600' : 'bg-slate-600'}`}>
        <span className={`h-4 w-4 rounded-full bg-white shadow-sm transition-transform ${theme === 'lavender' ? 'translate-x-4' : 'translate-x-0'}`} />
      </span>
    </button>
  );
}
