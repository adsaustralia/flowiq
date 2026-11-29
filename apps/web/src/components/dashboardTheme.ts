export const STORAGE_KEY = 'flowiq:rev360-theme';

export const initializeDashboardTheme = `try {
  if (localStorage.getItem('${STORAGE_KEY}') === 'lavender') {
    document.documentElement.dataset.rev360Theme = 'lavender';
  }
} catch {}`;
