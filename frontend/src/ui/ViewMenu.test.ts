import { beforeEach, describe, expect, it } from 'vitest';
import { ref } from 'vue';
import { control, key, press, settle, show, stores } from '../../tests/page';
import type { Arrangement, Picture, View } from '../lib/display';
import { GLYPH_COLOR, type Glyph } from '../lib/labels';
import ViewMenu from './ViewMenu.vue';

interface Own extends View { cards: string }
const view = ref<Own>({ layout: 'columns', group: 'status', order: 'hand', cards: 'small', shown: [] });
const GROUPS: Glyph[][] = [['todo', 'todo'], ['run'], ['wait', 'failed'], []];
const PICTURES: Record<string, Picture> = {
  Columns: { as: 'columns', groups: GROUPS },
  List: { as: 'list', groups: GROUPS },
  Lanes: { as: 'lanes', lanes: [[['todo'], ['run'], ['failed'], []], [['todo'], [], ['wait'], []]] },
  Map: { as: 'map', things: [{ x: 0, y: 0, state: 'todo' }, { x: 9, y: 4, state: 'todo' }, { x: 9, y: 9, state: 'run' }, { x: 3, y: 1, state: 'wait' }, { x: 1, y: 1, state: 'failed' }], lines: [[0, 1], [3, 2]] },
};
const pictures = ref(PICTURES);
const choices = (...values: string[]) => values.map((value) => ({ value, label: value }));
const ROWS = [{ key: 'order', label: 'Order', options: choices('hand', 'cost') }, { key: 'cards', label: 'Cards', options: choices('small', 'large'), few: true }];

beforeEach(async () => {
  view.value = { layout: 'columns', group: 'status', order: 'hand', cards: 'small', shown: [] };
  pictures.value = PICTURES;
  await show({
    components: { ViewMenu },
    setup: () => ({
      view, ROWS, change: (to: Partial<Own>) => { view.value = { ...view.value, ...to }; },
      arrangements: () => Object.entries(pictures.value).map(([label, picture]): Arrangement => ({ value: label.toLowerCase(), label, picture })),
    }),
    template: '<ViewMenu :view="view" :arrangements="arrangements()" :rows="ROWS" @change="change" />',
  }, { pinia: stores() });
  await press('View');
});

const tiles = () => [...document.querySelectorAll<HTMLElement>('[role="radiogroup"] [role="radio"]')];
const tile = (name: string) => tiles().find((t) => t.textContent!.trim() === name)!;
const chosen = () => tiles().filter((t) => t.getAttribute('aria-checked') === 'true').map((t) => t.textContent!.trim());

describe('the menu View', () => {
  it('has one choice of an arrangement, which a press or an arrow makes at once', async () => {
    expect([tiles().map((t) => t.textContent!.trim()), chosen()]).toEqual([['Columns', 'List', 'Lanes', 'Map'], ['Columns']]);
    tile('Lanes').click();
    await settle();
    expect([view.value.layout, chosen()]).toEqual(['lanes', ['Lanes']]);
    await key(tile('Lanes'), 'ArrowRight');
    await key(tile('Map'), 'ArrowRight');
    expect([chosen(), document.activeElement]).toEqual([['Columns'], tile('Columns')]);
    await key(tile('Columns'), 'ArrowLeft');
    expect([chosen(), document.activeElement]).toEqual([['Map'], tile('Map')]);
    // Tab reaches the chosen one and then leaves the group.
    expect(tiles().filter((t) => t.tabIndex === 0)).toEqual([tile('Map')]);
  });

  it('has a row for each other choice, and nothing that the page does not name', async () => {
    document.querySelector<HTMLElement>('[role="combobox"][aria-label="Order"]')!.click();
    await settle();
    await press('cost', document.querySelector('[role="listbox"]')!);
    await press('large', document.querySelector('[role="group"][aria-label="Cards"]')!);
    expect(view.value).toMatchObject({ order: 'cost', cards: 'large' });
    expect(control('large').getAttribute('aria-pressed')).toBe('true');
    expect([...document.querySelectorAll('[role="dialog"] [role="combobox"]')]).toHaveLength(1);
  });
});

describe('the drawing of an arrangement', () => {
  const NAME_OF = Object.fromEntries((['todo', 'run', 'wait', 'failed'] as const).map((state) => [GLYPH_COLOR[state], state]));
  const blocks = (name: string) => [...tile(name).querySelectorAll('rect[fill]')].map((r) => ({
    state: NAME_OF[r.getAttribute('fill')!], ...Object.fromEntries(['x', 'y', 'width', 'height'].map((a) => [a, Number(r.getAttribute(a))])) as Record<'x' | 'y' | 'width' | 'height', number>,
  }));
  const states = (name: string) => blocks(name).map((b) => b.state).sort();

  it('has a block for each thing in the color of its state', () => {
    const all = GROUPS.flat().sort();
    expect(Object.keys(PICTURES).map(states)).toEqual([all, all, all, all]);
  });

  it('has it where the arrangement puts it', () => {
    const of = (name: string, state: Glyph) => blocks(name).filter((b) => b.state === state);
    const [first, second] = of('Columns', 'todo');
    expect([second.x, second.y > first.y + first.height]).toEqual([first.x, true]);
    expect(of('Columns', 'run')[0].x).toBeGreaterThan(first.x + first.width);
    expect(new Set(blocks('List').map((b) => b.x)).size).toBe(1);
    // The columns are the same in each lane.
    const [above, below] = of('Lanes', 'todo');
    expect([below.x, below.y > above.y + above.height]).toEqual([above.x, true]);
    expect(of('Lanes', 'wait')[0].x).toBe(of('Lanes', 'failed')[0].x);
    expect([tile('Map').querySelectorAll('line').length, of('Map', 'todo')[1].x]).toEqual([2, of('Map', 'run')[0].x]);
  });

  it('has lower blocks when there are many, and only those that are in it', async () => {
    const { height } = blocks('Columns')[0];
    const many = Array<Glyph>(400).fill('todo');
    pictures.value = { ...PICTURES, Columns: { as: 'columns', groups: [many, ['run']] }, List: { as: 'list', groups: [many] }, Lanes: { as: 'lanes', lanes: [[many], [['run']], [['wait']]] } };
    await settle();
    for (const name of ['Columns', 'List', 'Lanes']) {
      const all = blocks(name);
      expect([name, all.length > 3 && all.length < 20, all.every((b) => b.height >= 3 && b.height < height && b.y < 56)]).toEqual([name, true, true]);
    }
    // One lane is not all of the drawing.
    expect(states('Lanes').filter((s) => s !== 'todo')).toEqual(['run', 'wait']);
  });

  it('has empty blocks when there is nothing', async () => {
    pictures.value = { Columns: { as: 'columns', groups: [[], []] }, List: { as: 'list', groups: [] }, Lanes: { as: 'lanes', lanes: [] }, Map: { as: 'map', things: [], lines: [] } };
    await settle();
    for (const name of Object.keys(PICTURES)) expect([name, blocks(name).length > 3, new Set(states(name))]).toEqual([name, true, new Set([undefined])]);
  });
});
