// The long film of the start page. There are four recordings, for a wide and a narrow window in both
// themes, and the parts begin at other seconds in each.
import { dark, Player } from './player.ts';

export function mountFilm(): void {
  const section = document.querySelector<HTMLElement>('[data-parts]');
  if (!section) return;
  const buttons = [...section.querySelectorAll<HTMLButtonElement>('[data-part]')];
  const narrow = matchMedia('(max-width: 640px)');
  const player = new Player(section.querySelector<HTMLElement>('[data-film]')!, () => (narrow.matches ? 'phone' : 'desktop') + dark(), ({ now, at, part }) => {
    buttons.forEach((button, i) => {
      const done = (at - now.parts[i]) / ((now.parts[i + 1] ?? now.seconds) - now.parts[i]);
      button.style.setProperty('--done', String(Math.min(1, Math.max(0, done))));
      if (i === part) button.setAttribute('aria-current', 'step');
      else button.removeAttribute('aria-current');
    });
  });
  buttons.forEach((button, i) => button.addEventListener('click', () => player.from(i)));
  narrow.addEventListener('change', () => player.change());
}
