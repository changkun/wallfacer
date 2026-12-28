import { h, type VNode } from 'vue';
import { beforeEach, expect, it, vi } from 'vitest';
import { aDrawing, drawWith } from '../../../tests/diagrams';
import { control, key, press, settle, show, stores } from '../../../tests/page';
import AppDialog from '../AppDialog.vue';
import MarkdownText from '../MarkdownText.vue';
import { enlarged } from './enlarged';
import EnlargedDiagram from './EnlargedDiagram.vue';

const drawn = { ...aDrawing, links: [{ name: 'The plan', href: 'https://plans.example/one' }] };
const TEXT = '```mermaid\nflowchart LR\n  A --> B\n```';
const dialogs = () => [...document.querySelectorAll<HTMLElement>('[role="dialog"]')];
const dialog = () => dialogs().at(-1);
const area = () => dialog()!.querySelector<HTMLElement>('[role="group"]')!;
const picture = () => area().querySelector('iframe')!;
/** Where the diagram is drawn, and how wide. */
function seen() {
  const [x, y] = /translate\((-?[\d.]+)px, (-?[\d.]+)px\)/.exec(picture().style.transform)!.slice(1).map(Number);
  return { x, y, width: Math.round(Number.parseFloat(picture().style.width)) };
}
async function finger(name: string, pointerId: number, clientX: number, clientY: number) {
  area().dispatchEvent(new PointerEvent(name, { pointerId, clientX, clientY, pointerType: 'touch', bubbles: true }));
  await settle();
}

/** Shows the text of a component beside what the layout has for an enlarged diagram. */
async function read(text: () => VNode) {
  await show({ render: () => [h(EnlargedDiagram), text()] }, { pinia: stores() });
  await vi.waitFor(() => control('Enlarge the diagram'));
}
beforeEach(() => {
  drawWith(() => Promise.resolve(drawn));
  return () => { enlarged.value = null; };
});

it('opens from the keyboard, and Escape goes back to the diagram in the text', async () => {
  await read(() => h(MarkdownText, { text: TEXT }));
  const opener = control('Enlarge the diagram');
  expect(opener.tagName).toBe('BUTTON'); // so Tab reaches it, and Enter presses it
  opener.focus();
  await press('Enlarge the diagram');
  expect(dialog()!.getAttribute('aria-modal')).toBe('true');
  expect(picture().srcdoc).toContain('A to B');
  expect(document.activeElement).toBe(area());
  await key(area(), 'Escape');
  expect(dialogs()).toEqual([]);
  expect(document.activeElement).toBe(opener);
});

it('is moved by the arrow keys, and scaled by plus, minus and 0', async () => {
  await read(() => h(MarkdownText, { text: TEXT }));
  await press('Enlarge the diagram');
  await key(area(), '0');
  const whole = seen();
  expect(whole.width).toBe(600); // twice its size, and no more
  await key(area(), 'ArrowRight');
  await key(area(), 'ArrowDown');
  expect(seen()).toEqual({ x: whole.x - 50, y: whole.y - 50, width: 600 });
  await key(area(), '-');
  expect(seen().width).toBeLessThan(600);
  await key(area(), '+');
  expect(seen().width).toBe(600);
});

it('goes where a finger pulls it, and grows when two fingers part', async () => {
  await read(() => h(MarkdownText, { text: TEXT }));
  await press('Enlarge the diagram');
  await press('Show everything');
  const whole = seen();
  await finger('pointerdown', 1, 100, 100);
  await finger('pointermove', 1, 160, 130);
  expect(seen()).toEqual({ x: whole.x + 60, y: whole.y + 30, width: 600 });
  await finger('pointerdown', 2, 260, 130);
  await finger('pointermove', 2, 285, 130);
  expect(seen().width).toBe(750);
  await finger('pointerup', 2, 285, 130);
  await finger('pointerup', 1, 160, 130);
  const now = seen();
  await finger('pointermove', 1, 300, 300);
  expect(seen()).toEqual(now);
});

it('lists the links of a diagram, which its frame cannot open', async () => {
  await read(() => h(MarkdownText, { text: TEXT }));
  await press('Enlarge the diagram');
  const link = control('The plan', dialog()!) as HTMLAnchorElement;
  expect([link.href, link.target, link.rel]).toEqual(['https://plans.example/one', '_blank', 'noopener noreferrer']);
});

it('lies over the dialog that the diagram stands in, and leads back to it', async () => {
  await read(() => h(AppDialog, { open: true, title: 'A spec' }, () => h(MarkdownText, { text: TEXT })));
  control('Enlarge the diagram').focus();
  await press('Enlarge the diagram');
  expect(dialogs().map((d) => d.querySelector('h2')!.textContent)).toEqual(['A spec', 'Diagram']);
  await key(area(), 'Escape');
  expect(dialogs().map((d) => d.querySelector('h2')!.textContent)).toEqual(['A spec']);
  expect(document.activeElement).toBe(control('Enlarge the diagram'));
});
