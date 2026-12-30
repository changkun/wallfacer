// The window with the console. Whatever is opened gets a frame of its own with the demo in it, which
// begins anew each time. What was there stays until the new one can be used.

/** What is shown in the window: a story, or a page of the console. */
interface Shown {
  address: string;
  says: string;
}
const GIVEN_UP_MS = 30_000;

const narrow = matchMedia('(max-width: 640px)');
const still = matchMedia('(prefers-reduced-motion: reduce)');
/** "zh-Hans" is "zh" to the console. */
const language = document.documentElement.lang.split('-')[0];
const theme = () => (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light');

export function mountDemo(): void {
  const section = document.querySelector<HTMLElement>('[data-demo]');
  if (!section) return;
  const find = <T extends HTMLElement>(name: string) => section.querySelector<T>(name)!;
  const start = find<HTMLButtonElement>('[data-start]');
  const stories = [...section.querySelectorAll<HTMLButtonElement>('[data-story]')];
  const others = [...document.querySelectorAll<HTMLElement>('.top, .bottom, main > section')].filter((part) => part !== section);
  const bar = document.querySelector<HTMLElement>('.top')!;
  const label = start.querySelector('span')!;
  const idle = label.textContent;
  let last: Shown | undefined;
  let frame: HTMLIFrameElement | undefined;
  let coming: HTMLIFrameElement | undefined;
  let waiting: ReturnType<typeof setTimeout>;

  function open(shown: Shown) {
    last = shown;
    coming?.remove();
    clearTimeout(waiting);
    const [query, page] = shown.address.split('#');
    coming = document.createElement('iframe');
    coming.title = section!.getAttribute('aria-label')!;
    coming.src = `${section!.dataset.demo}?theme=${theme()}&lang=${language}${query}${page ? `#${page}` : ''}`;
    find('.demo-page').append(coming);
    find('[data-now]').textContent = shown.says;
    section!.classList.add('is-loading');
    start.disabled = true;
    label.textContent = label.dataset.loading!;
    waiting = setTimeout(() => {
      coming?.remove();
      coming = undefined;
      section!.classList.remove('is-loading');
      start.disabled = false;
      label.textContent = label.dataset.failed!;
    }, GIVEN_UP_MS);
    if (narrow.matches) enlarge();
    // The page moves only when a part of the window, or of what can be done in it, is out of sight.
    else if (section!.getBoundingClientRect().top < bar.offsetHeight || find('.demo-window').getBoundingClientRect().bottom > innerHeight) section!.scrollIntoView({ behavior: still.matches ? 'auto' : 'smooth' });
  }
  window.addEventListener('message', ({ origin, source, data }: MessageEvent<{ demo?: string } | null>) => {
    if (origin !== location.origin || !coming || source !== coming.contentWindow || data?.demo !== 'ready') return;
    clearTimeout(waiting);
    frame?.remove();
    frame = coming;
    coming = undefined;
    section.classList.remove('is-loading');
    section.classList.add('is-open');
    find('.demo-buttons').hidden = false;
    label.textContent = idle;
    frame.focus({ preventScroll: true });
  });
  window.addEventListener('themechange', () => {
    for (const one of [frame, coming]) one?.contentWindow?.postMessage({ demo: 'theme', theme: theme() }, location.origin);
  });

  const tell = (button: HTMLButtonElement) => {
    for (const story of stories) story.setAttribute('aria-pressed', String(story === button));
    const says = (narrow.matches && button.dataset.onPhone) || button.dataset.says!;
    open({ address: `&story=${button.dataset.story}`, says });
  };
  for (const story of stories) story.addEventListener('click', () => tell(story));
  start.addEventListener('click', () => (last ? open(last) : tell(stories[0])));
  for (const button of section.querySelectorAll('[data-again]')) button.addEventListener('click', () => { if (last) open(last); });
  for (const name of document.querySelectorAll<HTMLButtonElement>('[data-at]')) {
    name.addEventListener('click', () => {
      for (const story of stories) story.setAttribute('aria-pressed', 'false');
      open({ address: `#${name.dataset.at}`, says: name.dataset.says! });
    });
  }

  // The window can take the place of the whole page, and does so on a phone, where a page that
  // scrolls inside one that scrolls cannot be used with a finger. The way back is that of the browser.
  function large(on: boolean) {
    section!.classList.toggle('is-large', on);
    document.documentElement.classList.toggle('is-covered', on);
    for (const part of others) part.inert = on;
  }
  function enlarge() {
    if (section!.classList.contains('is-large')) return;
    history.pushState({ large: true }, '');
    large(true);
  }
  find('[data-large]').addEventListener('click', enlarge);
  find('[data-back]').addEventListener('click', () => history.back());
  window.addEventListener('popstate', () => large(Boolean(last) && history.state?.large === true));
  if (history.state?.large) history.replaceState(null, '');
}
