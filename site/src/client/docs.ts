export function mountDocs(): void {
  // The list of all pages is open beside the text and closed above it.
  const pages = document.querySelector<HTMLDetailsElement>('[data-pages]');
  if (pages) {
    const beside = matchMedia('(min-width: 900px)');
    const fit = () => { pages.open = beside.matches; };
    beside.addEventListener('change', fit);
    fit();
    if (beside.matches) pages.scrollTop = pages.querySelector<HTMLElement>('[aria-current]')!.offsetTop - pages.clientHeight / 2;
  }
  markSection();
}

/** Marks the section that is being read in the list of sections. */
function markSection(): void {
  const links = [...document.querySelectorAll<HTMLAnchorElement>('[data-contents] a')];
  if (links.length === 0) return;
  const headings = links.map((link) => document.getElementById(decodeURIComponent(link.hash.slice(1)))!);
  const mark = () => {
    const end = innerHeight + scrollY >= document.documentElement.scrollHeight - 2;
    const at = end ? headings.length - 1 : headings.findLastIndex((h) => h.getBoundingClientRect().top < 120);
    links.forEach((link, i) => {
      if (i === at) link.setAttribute('aria-current', 'true');
      else link.removeAttribute('aria-current');
    });
    const list = links[0].closest('nav')!;
    const now = links[at];
    if (now && (now.offsetTop < list.scrollTop || now.offsetTop > list.scrollTop + list.clientHeight - 40)) list.scrollTop = now.offsetTop - list.clientHeight / 2;
  };
  let asked = false;
  addEventListener('scroll', () => {
    if (asked) return;
    asked = true;
    requestAnimationFrame(() => { asked = false; mark(); });
  }, { passive: true });
  mark();
}
