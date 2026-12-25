/** In a wide window one picture is shown, beside the list of all screens. */
export function mountScreens(): void {
  const stacked = matchMedia('(max-width: 1099px)');
  const items = [...document.querySelectorAll<HTMLElement>('[data-screens] > li')];
  // In a narrow one all pictures are there, and the names are only headings.
  const settle = () => {
    for (const item of items) item.querySelector('button')!.disabled = stacked.matches;
  };
  stacked.addEventListener('change', settle);
  settle();
  for (const item of items) {
    item.querySelector('h3 button')!.addEventListener('click', () => {
      for (const other of items) {
        other.classList.toggle('open', other === item);
        other.querySelector('h3 button')!.setAttribute('aria-pressed', String(other === item));
      }
    });
  }
}
