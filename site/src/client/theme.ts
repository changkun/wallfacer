// The theme is light until somebody chooses dark. The choice is kept under the
// name that the other pages of changkun.de use, so it holds there as well.
export function mountTheme(): void {
  const root = document.documentElement;
  document.querySelector('[data-theme-button]')!.addEventListener('click', () => {
    const theme = root.dataset.theme === 'dark' ? 'light' : 'dark';
    show(theme);
    try { localStorage.setItem('theme', theme); } catch { /* A private window keeps nothing. */ }
  });
  window.addEventListener('storage', (e: StorageEvent) => { if (e.key === 'theme') show(e.newValue === 'dark' ? 'dark' : 'light'); });
}

function show(theme: 'light' | 'dark'): void {
  document.documentElement.dataset.theme = theme;
  dispatchEvent(new Event('themechange'));
}
