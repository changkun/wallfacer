import { dark, Player } from './player.ts';

/** In a wide window one film is open, beside the list of all. In a narrow one each opens below its name. */
export function mountScreens(): void {
  const narrow = matchMedia('(max-width: 1099px)');
  const items = [...document.querySelectorAll<HTMLElement>('[data-screens] > li')];
  const show = (item: HTMLElement, open: boolean) => {
    item.classList.toggle('open', open);
    item.querySelector('h3 button')!.setAttribute('aria-expanded', String(open));
  };
  const only = (item: HTMLElement) => items.forEach((other) => show(other, other === item));
  for (const item of items) {
    new Player(item.querySelector<HTMLElement>('[data-film]')!, () => `film${dark()}`);
    item.querySelector('h3 button')!.addEventListener('click', () => {
      if (narrow.matches) show(item, !item.classList.contains('open'));
      else only(item);
    });
  }
  narrow.addEventListener('change', () => {
    if (!narrow.matches && items.length > 0) only(items.find((item) => item.classList.contains('open')) ?? items[0]);
  });
}
