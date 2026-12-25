import { doerOf, type StepId } from '../steps.ts';
import { lowerFirst } from '../words.ts';

/** The switches color the steps they take over, and name what is left to you. */
export function mountAutonomy(): void {
  const section = document.querySelector<HTMLElement>('[data-autonomy]');
  if (!section) return;
  const steps = [...section.querySelectorAll<HTMLElement>('[data-step]')];
  const left = section.querySelector('.left span')!;
  const paint = () => {
    const on = [...section.querySelectorAll<HTMLInputElement>('input:checked')].map((input) => input.name);
    for (const step of steps) step.dataset.by = doerOf(step.dataset.step as StepId, on);
    const yours = steps.filter((step) => step.dataset.by === 'you').map((step) => lowerFirst(step.querySelector('b')!.textContent!));
    left.textContent = yours.join(section.dataset.between!) || section.dataset.last!;
  };
  section.addEventListener('change', paint);
  // A browser may bring back the switches of the last visit.
  paint();
}
