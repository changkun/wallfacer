// The window in which the console plays its films, one after the other. Each has a frame of its
// own with the demo in it, see frontend/demo/film/. The next one is loaded while the last part of
// the one before it is played, so that nobody waits between them. Whoever presses the window has
// the console as it is then, and the films rest.

/** What the demo says, see frontend/demo/wayIn.ts. */
type Said = { demo: 'ready' } | { demo: 'part'; part: number; seconds: number } | { demo: 'over' };

interface Showing { film: string; frame: HTMLIFrameElement; ready: boolean }

const GIVEN_UP_MS = 30_000;
/** So long before the end of a film the next one is loaded. */
const AHEAD_MS = 5000;
/** The console is never drawn narrower than this in a window that is at least so wide, but smaller. */
const LEAST: [window: number, console: number][] = [[900, 1200], [600, 1024], [0, 0]];
const PHONE = { film: 'phone', width: 390, height: 780, edge: 20 };

const narrow = matchMedia('(max-width: 640px)');
/** Nothing moves or is loaded by itself for somebody who does not want it. */
const quiet = matchMedia('(prefers-reduced-motion: reduce)').matches || (navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData === true;
/** "zh-Hans" is "zh" to the console. */
const language = document.documentElement.lang.split('-')[0];
const theme = () => (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light');

export function mountDemo(): void {
  const section = document.querySelector<HTMLElement>('[data-demo]');
  if (!section) return;
  const find = <T extends HTMLElement>(name: string) => section.querySelector<T>(name)!;
  const page = find('.demo-page');
  const play = find<HTMLButtonElement>('[data-play]');
  /** What somebody wants to do, each with a list of steps. A step is a part of a film, or a whole one. */
  const cases = [...section.querySelectorAll<HTMLButtonElement>('[data-case]')];
  const steps = [...section.querySelectorAll<HTMLElement>('[data-film]')];
  const films = [...new Set(steps.map((step) => step.dataset.film!))];
  const others = [...document.querySelectorAll<HTMLElement>('.top, .bottom, main > section, .demo-tabs, .demo-steps')].filter((part) => part !== section);

  let now: Showing | undefined;
  let next: Showing | undefined;
  /** The film that is asked for, which may still be loading. */
  let asked = films[0];
  let wanted = !quiet;
  let seen = false;
  /** A person has the console. */
  let used = false;
  let bar: Animation | undefined;
  let ahead: ReturnType<typeof setTimeout>;

  const say = (to: Showing | undefined, what: string) => to?.frame.contentWindow?.postMessage({ demo: what, theme: theme() }, location.origin);
  const after = (film: string) => films[(films.indexOf(film) + 1) % films.length];

  function drop(what: Showing | undefined) {
    what?.frame.remove();
    if (what === next) next = undefined;
    if (what === now) now = undefined;
  }

  /** The room in the window, and how small the console has to be drawn for it. */
  function fit({ film, frame }: Showing) {
    const { clientWidth: width, clientHeight: height } = page;
    const phone = film === PHONE.film && !narrow.matches;
    const drawn = phone ? { width: PHONE.width, scale: Math.min(1, (height - 2 * PHONE.edge) / PHONE.height) } : { width: Math.max(width, LEAST.find(([from]) => width >= from)![1]), scale: 1 };
    const scale = phone ? drawn.scale : width / drawn.width;
    frame.classList.toggle('is-phone', phone);
    Object.assign(frame.style, {
      width: `${drawn.width}px`, height: `${phone ? PHONE.height : height / scale}px`, transform: `scale(${scale})`,
      left: phone ? `${(width - PHONE.width * scale) / 2}px` : '0', top: phone ? `${(height - PHONE.height * scale) / 2}px` : '0',
    });
  }

  function load(film: string): Showing {
    drop(next);
    const frame = document.createElement('iframe');
    frame.title = section!.getAttribute('aria-label')!;
    frame.src = `${section!.dataset.demo}?${new URLSearchParams({ film, held: '', theme: theme(), lang: language })}`;
    frame.inert = true;
    frame.className = 'is-coming';
    const coming: Showing = { film, frame, ready: false };
    fit(coming);
    page.append(frame);
    setTimeout(() => { if (coming === next && !coming.ready) { drop(coming); wanted = false; run(); } }, GIVEN_UP_MS);
    return coming;
  }

  /** Plays, or rests while nobody sees it. */
  function run() {
    const on = wanted && seen && !document.hidden;
    if (on && !now && !next) next = load(asked);
    if (now && !used && now.film === asked) say(now, on ? 'go' : 'hold');
    if (on) bar?.play();
    else bar?.pause();
    paint();
  }

  function paint() {
    play.classList.toggle('is-playing', wanted);
    play.ariaLabel = wanted ? play.dataset.pause! : play.dataset.play!;
  }

  function name(film: string) {
    const [first] = partsOf(film);
    const list = first.closest<HTMLElement>('[data-steps]')!;
    for (const one of section!.querySelectorAll<HTMLElement>('[data-steps]')) one.hidden = one !== list;
    for (const one of cases) one.ariaPressed = String(one.dataset.case === list.dataset.steps);
    find('[data-now]').textContent = (first.querySelector('button') ?? find('[data-case][aria-pressed="true"] .wide-only')).textContent;
    mark(film, 0);
  }

  const partsOf = (film: string) => steps.filter((step) => step.dataset.film === film);

  /** The bar of a step before this one is full, and that of a later one is empty. */
  function mark(film: string, part: number): HTMLElement | undefined {
    bar?.cancel();
    bar = undefined;
    const here = partsOf(film)[part];
    for (const step of steps) { if (step === here) step.setAttribute('aria-current', 'step'); else step.removeAttribute('aria-current'); }
    // Where there is no room for all of them, they are moved sideways.
    const list = here?.parentElement;
    if (list && list.scrollWidth > list.clientWidth) list.scrollTo({ left: here.offsetLeft - parseFloat(getComputedStyle(list).paddingLeft), behavior: quiet ? 'auto' : 'smooth' });
    return here;
  }

  /** What was loaded takes the place of what there was. */
  function show(showing: Showing) {
    const before = now;
    now = showing;
    next = undefined;
    used = false;
    section!.classList.add('is-open');
    section!.classList.remove('is-used');
    showing.frame.className = showing.frame.classList.contains('is-phone') ? 'is-phone' : '';
    before?.frame.remove();
    name(showing.film);
    run();
  }

  /** Goes to a film as soon as it can be played. What was there stays until then. */
  function open(film: string) {
    clearTimeout(ahead);
    asked = film;
    wanted = true;
    if (next?.film === film && next.ready) return show(next);
    if (next?.film !== film) next = load(film);
    say(now, 'hold');
    name(film);
    return paint();
  }

  addEventListener('message', ({ origin, source, data }: MessageEvent<Said | null>) => {
    if (origin !== location.origin || !data) return;
    if (next && source === next.frame.contentWindow && data.demo === 'ready') {
      next.ready = true;
      if (next.film === asked) show(next);
    }
    if (!now || used || asked !== now.film || source !== now.frame.contentWindow) return;
    if (data.demo === 'part') {
      const step = mark(now.film, data.part);
      const ms = data.seconds * 1000;
      bar = step?.querySelector('i')!.animate([{ transform: 'scaleX(0)' }, { transform: 'scaleX(1)' }], { duration: ms, fill: 'forwards', pseudoElement: '::after' });
      const { film } = now;
      if (data.part === partsOf(film).length - 1) ahead = setTimeout(() => { if (now?.film === film && !used && !next && asked === film) next = load(after(film)); }, Math.max(0, ms - AHEAD_MS));
    } else if (data.demo === 'over') {
      bar?.finish();
      if (wanted) open(after(now.film));
    }
  });

  for (const button of cases) button.addEventListener('click', () => open(button.dataset.case!));
  for (const step of steps) step.querySelector('button')?.addEventListener('click', () => open(step.dataset.film!));
  play.addEventListener('click', () => {
    if (used) open(now!.film);
    else { wanted = !wanted; run(); }
  });
  find('[data-use]').addEventListener('click', () => {
    if (!now) return open(asked);
    clearTimeout(ahead);
    drop(next);
    asked = now.film;
    say(now, 'leave');
    used = true;
    wanted = false;
    now.frame.inert = false;
    section.classList.add('is-used');
    if (narrow.matches) enlarge();
    now.frame.focus({ preventScroll: true });
    return run();
  });
  addEventListener('themechange', () => { for (const one of [now, next]) say(one, 'theme'); });
  document.addEventListener('visibilitychange', run);
  new ResizeObserver(() => { for (const one of [now, next]) if (one) fit(one); }).observe(page);
  // The page itself comes first.
  const watch = () => new IntersectionObserver(([entry]) => { seen = entry.isIntersecting; run(); }, { rootMargin: '80px' }).observe(page);
  if (document.readyState === 'complete') watch();
  else addEventListener('load', watch, { once: true });

  // The window can take the place of the whole page, and does so when somebody uses it on a phone, where a
  // page that scrolls inside one that scrolls cannot be used with a finger. The way back is that of the browser.
  function large(on: boolean) {
    if (on === section!.classList.contains('is-large')) return;
    section!.classList.toggle('is-large', on);
    document.documentElement.classList.toggle('is-covered', on);
    for (const part of others) part.inert = on;
    if (!on && used && narrow.matches) open(now!.film);
  }
  function enlarge() {
    if (section!.classList.contains('is-large')) return;
    history.pushState({ large: true }, '');
    large(true);
  }
  find('[data-large]').addEventListener('click', () => { if (section.classList.contains('is-large')) history.back(); else enlarge(); });
  find('[data-back]').addEventListener('click', () => history.back());
  addEventListener('popstate', () => large(Boolean(now) && history.state?.large === true));
  if (history.state?.large) history.replaceState(null, '');
  name(asked);
}
