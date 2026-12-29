import { beforeEach, expect, it } from 'vitest';
import { control, press, settle, show, stores } from '../../tests/page';
import type { View } from '../lib/display';
import { useDisplay } from '../stores/display';
import DisplayMenu from './DisplayMenu.vue';

interface Own extends View { finished: string; empty: boolean }
const STANDARD: Own = { layout: 'board', group: 'status', order: 'hand', finished: 'all', empty: false, shown: ['tags'] };
let display: ReturnType<typeof useDisplay<Own>>;

const choices = (values: string[]) => values.map((value) => ({ value, label: value }));
const LAYOUTS = [{ value: 'list', label: 'List', icon: 'list' }, { value: 'board', label: 'Board', icon: 'board' }];
const PARTS = [
  [{ key: 'group', label: 'Columns', options: choices(['status', 'project', 'none']) }, { key: 'order', label: 'Order', options: choices(['hand', 'cost']) }],
  [{ key: 'finished', label: 'Finished tasks', options: [{ value: 'all', label: 'All' }, { value: 'week', label: 'Past week' }] }, { key: 'empty', label: 'Empty columns' }],
];

beforeEach(() => localStorage.clear());
async function open(offered: object = { parts: PARTS, properties: choices(['tags', 'cost']) }) {
  const pinia = stores();
  display = useDisplay('board', STANDARD);
  await show({
    components: { DisplayMenu },
    setup: () => ({ display, offered, layouts: LAYOUTS }),
    template: '<DisplayMenu :view="display.view.value" :changed="display.changed.value" :layouts="layouts" v-bind="offered" @change="display.change" @reset="display.reset" />',
  }, { pinia });
  await press('Display');
}
const field = (name: string) => document.querySelector<HTMLElement>(`[role="combobox"][aria-label="${name}"]`);
async function choose(name: string, option: string) {
  field(name)!.click();
  await settle();
  await press(option, document.querySelector('[role="listbox"]')!);
}

it('changes the view at once, and brings the standard back', async () => {
  await open();
  expect((control('Reset') as HTMLButtonElement).disabled).toBe(true);
  await choose('Columns', 'project');
  await choose('Order', 'cost');
  await choose('Finished tasks', 'Past week');
  await press('Empty columns');
  await press('cost', document.querySelector('[role="group"][aria-label="Show"]')!);
  expect(display.view.value).toEqual({ ...STANDARD, group: 'project', order: 'cost', finished: 'week', empty: true, shown: ['tags', 'cost'] });
  expect(document.querySelector('[title="Not the usual view"]')).toBeTruthy();
  await press('Reset');
  expect(display.view.value).toEqual(STANDARD);
  expect(document.querySelector('[title="Not the usual view"]')).toBeNull();
});

it('offers what the page names for the layout, and nothing else', async () => {
  await open({ parts: [[{ key: 'empty', label: 'Empty groups' }]] });
  await press('List');
  expect(display.view.value.layout).toBe('list');
  expect([field('Columns'), field('Order'), document.querySelector('[aria-label="Show"]')]).toEqual([null, null, null]);
  await press('Empty groups');
  expect(display.view.value.empty).toBe(true);
});
