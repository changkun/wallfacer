import { beforeEach, expect, it } from 'vitest';
import { control, press, settle, show, stores } from '../../tests/page';
import type { View } from '../lib/display';
import { useDisplay } from '../stores/display';
import DisplayMenu from './DisplayMenu.vue';

const STANDARD: View = { layout: 'board', group: 'status', rows: 'none', order: 'hand', finished: 'all', empty: false, shown: ['tags'] };
let display: ReturnType<typeof useDisplay<View>>;

beforeEach(() => localStorage.clear());
async function open(groups = ['status', 'project', 'none']) {
  const pinia = stores();
  display = useDisplay('board', STANDARD);
  const choices = (values: string[]) => values.map((value) => ({ value, label: value }));
  await show({
    components: { DisplayMenu },
    setup: () => ({ display, groups: choices(groups), orders: choices(['hand', 'cost']), properties: choices(['tags', 'cost']) }),
    template: '<DisplayMenu :view="display.view.value" :changed="display.changed.value" :groups="groups" :orders="orders" :properties="properties" finished="Finished tasks" @change="display.change" @reset="display.reset" />',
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

it('has rows only for a board, and never the same as its columns', async () => {
  await open();
  await choose('Rows', 'project');
  await choose('Columns', 'project');
  expect(display.view.value).toMatchObject({ group: 'project', rows: 'none' });
  await press('List');
  expect(display.view.value.layout).toBe('list');
  expect([field('Rows'), field('Columns')]).toEqual([null, null]);
  expect(field('Groups')).toBeTruthy();
});

it('offers no rows where there is nothing else to divide by', async () => {
  await open(['status', 'none']);
  expect(field('Columns')).toBeTruthy();
  expect(field('Rows')).toBeNull();
});
