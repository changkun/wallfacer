// The film of the start page. There are four recordings, for a wide and a narrow
// window in both themes, and the parts begin at other seconds in each.

interface Recording { parts: number[]; seconds: number }

export function mountFilm(): void {
  const box = document.querySelector<HTMLElement>('[data-film]');
  if (!box) return;
  const video = box.querySelector('video')!;
  const play = box.querySelector<HTMLButtonElement>('.film-play')!;
  const stills = box.querySelectorAll<HTMLImageElement>('.film-still');
  const parts = [...box.querySelectorAll<HTMLButtonElement>('[data-part]')];
  const recordings = JSON.parse(box.dataset.parts!) as Record<string, Recording>;
  const narrow = matchMedia('(max-width: 640px)');
  // A person who asked for less motion, or who stopped the film, starts it.
  let wanted = !matchMedia('(prefers-reduced-motion: reduce)').matches;
  let visible = false;
  let version = '';

  const file = (ending: string) => box.getAttribute(`data-src-${version}-${ending}`) ?? '';
  const now = () => recordings[version];
  const current = () => now().parts.findLastIndex((start) => video.currentTime >= start - 0.05);

  function load(): void {
    const next = (narrow.matches ? 'phone' : 'desktop') + (document.documentElement.dataset.theme === 'dark' ? '-dark' : '');
    if (next === version) return;
    const part = version ? Math.max(0, current()) : 0;
    const within = version ? video.currentTime - now().parts[part] : 0;
    version = next;
    video.replaceChildren(...['webm', 'mp4'].filter(file).map((ending) => {
      const source = document.createElement('source');
      source.src = file(ending);
      source.type = ending === 'webm' ? 'video/webm; codecs="av01.0.08M.10"' : 'video/mp4';
      return source;
    }));
    video.poster = file('webp');
    // The page comes with the light stills. One lies below the film and shows at an
    // edge that falls between two pixels of the screen.
    for (const still of stills) still.src = file('webp');
    video.hidden = play.hidden = false;
    video.load();
    if (part > 0 || within > 0) video.currentTime = now().parts[part] + within;
  }
  function run(): void {
    if (wanted && visible) void video.play().catch(() => { wanted = false; paint(); });
    else video.pause();
    paint();
  }
  function paint(): void {
    play.classList.toggle('is-playing', wanted);
    play.setAttribute('aria-label', wanted ? play.dataset.pause! : play.dataset.play!);
    const at = current();
    parts.forEach((button, i) => {
      const { parts: starts, seconds } = now();
      const done = (video.currentTime - starts[i]) / ((starts[i + 1] ?? seconds) - starts[i]);
      button.style.setProperty('--done', String(Math.min(1, Math.max(0, done))));
      if (i === at) button.setAttribute('aria-current', 'step');
      else button.removeAttribute('aria-current');
    });
  }
  function frame(): void {
    paint();
    if (!video.paused) requestAnimationFrame(frame);
  }

  play.addEventListener('click', () => { wanted = !wanted; run(); });
  video.addEventListener('click', () => { wanted = !wanted; run(); });
  video.addEventListener('playing', frame);
  video.addEventListener('ended', () => { video.currentTime = 0; run(); });
  parts.forEach((button, i) => button.addEventListener('click', () => {
    video.currentTime = now().parts[i];
    wanted = true;
    run();
  }));
  const change = () => { if (version) { load(); run(); } };
  addEventListener('themechange', change);
  narrow.addEventListener('change', change);
  // Nothing is fetched before the film is near, and it rests while out of sight.
  new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    if (visible) load();
    if (version) run();
  }, { rootMargin: '100px' }).observe(video.parentElement!);
}
