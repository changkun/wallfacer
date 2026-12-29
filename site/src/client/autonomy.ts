import { doerOf, type StepId } from '../steps.ts';

/** The switches move the steps that they take over from one list to the other. */
export function mountAutonomy(): void {
  const section = document.querySelector<HTMLElement>('[data-autonomy]');
  if (!section) return;
  const steps = [...section.querySelectorAll<HTMLElement>('[data-step]')].sort((a, b) => Number(a.dataset.at) - Number(b.dataset.at));
  const groups = [...section.querySelectorAll<HTMLElement>('[data-doer]')];
  const paint = () => {
    const on = [...section.querySelectorAll<HTMLInputElement>('input:checked')].map((input) => input.name);
    for (const step of steps) groups.find((group) => group.dataset.doer === doerOf(step.dataset.step as StepId, on))!.querySelector('ul')!.append(step);
    for (const group of groups) group.hidden = !group.querySelector('li');
  };
  section.addEventListener('change', paint);
  // A browser may bring back the switches of the last visit.
  paint();
}
