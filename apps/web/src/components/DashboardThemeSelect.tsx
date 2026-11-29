'use client';

import { useEffect, useState } from 'react';

import { STORAGE_KEY } from './dashboardTheme';
type Theme = 'existing' | 'lavender';

export function DashboardThemeSelect() {
  const [theme, setTheme] = useState<Theme>('existing');

  useEffect(() => {
    setTheme(document.documentElement.dataset.rev360Theme === 'lavender' ? 'lavender' : 'existing');
  }, []);

  return (
    <label className="rev360-field flex h-9 items-center rounded-md border border-violet-300/25 bg-[#15122b]/90 text-slate-200">
      <span className="flex h-full items-center rounded-l-md border-r border-white/10 bg-violet-500/10 px-3 text-[10px] font-semibold uppercase tracking-[0.14em] text-violet-200">
        Theme
      </span>
      <select
        aria-label="Dashboard theme"
        className="h-full bg-transparent px-3 text-[11px] font-semibold text-slate-100 outline-none"
        value={theme}
        onChange={(event) => {
          const next = event.target.value as Theme;
          setTheme(next);
          document.documentElement.dataset.rev360Theme = next;
          try {
            window.localStorage.setItem(STORAGE_KEY, next);
          } catch {
            // The selection still applies for the current page.
          }
        }}
      >
        <option className="bg-slate-900 text-slate-100" value="existing">Dark</option>
        <option className="bg-slate-900 text-slate-100" value="lavender">Light</option>
      </select>
    </label>
  );
}
