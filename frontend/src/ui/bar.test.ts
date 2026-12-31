import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick, ref } from 'vue';
import { control, press, show, stores, windowIs, wordsOf } from '../../tests/page';
import AppPanel from './AppPanel.vue';
import { barIsTight, useBarPanel, useOneThing, type WayBack } from './bar';
import BarMenu from './BarMenu.vue';
import InBar from './InBar.vue';
import PageBar from './PageBar.vue';
import PageFrame from './PageFrame.vue';
import PageTabs from './PageTabs.vue';
import { sideEnd } from './sideList';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const parts = { InBar, PageBar, PageFrame, PageTabs };
const bar = () => document.querySelector('header')!;
const headings = () => [...document.querySelectorAll('h1')].map((h) => h.textContent);

describe('the bar over a page', () => {
  it('has what the page puts there, in the order of the places, until the page goes', async () => {
    const here = ref(true);
    const Page = {
      components: parts, setup: () => ({ here }),
      template: `<PageBar name="Plan">at hand</PageBar>
        <main v-if="here"><InBar place="tools"><button>Find</button></InBar><InBar place="beside">Login</InBar>the text</main>`,
    };
    await show(Page, { pinia });
    expect(wordsOf(bar())).toBe('PlanLoginFindat hand');
    expect(wordsOf(document.querySelector('main')!)).toBe('the text');
    here.value = false;
    await nextTick();
    expect(wordsOf(bar())).toBe('Planat hand');
  });

  it('leaves a part where the page has it when it has no room, and where there is no bar', async () => {
    const off = ref(true);
    const page = '<main><InBar place="tools" :off="off"><button>Find</button></InBar></main>';
    await show({ components: parts, setup: () => ({ off }), template: `<PageBar name="Plan" />${page}` }, { pinia });
    expect([wordsOf(bar()), wordsOf(document.querySelector('main')!)]).toEqual(['Plan', 'Find']);
    off.value = false;
    await nextTick();
    expect([wordsOf(bar()), wordsOf(document.querySelector('main')!)]).toEqual(['PlanFind', '']);
  });

  it('works on a page without one', async () => {
    const { host } = await show({ components: parts, template: '<main><InBar place="tools"><button>Find</button></InBar></main>' }, { pinia });
    expect(wordsOf(host.querySelector('main')!)).toBe('Find');
  });

  it('is tight on a phone, and as soon as it is', async () => {
    windowIs(390);
    await show({ components: parts, template: '<PageBar name="Plan" />' }, { pinia });
    expect(barIsTight.value).toBe(true);
    windowIs(1200);
    await show({ components: parts, template: '<PageBar name="Plan" />' }, { pinia });
    expect(barIsTight.value).toBe(false);
  });
});

describe('the way back from the one thing that a page shows', () => {
  const NOTES: WayBack = { label: 'All notes', to: '/notes' };
  const withThing = (of: () => WayBack | boolean | undefined) => ({ components: parts, setup() { useOneThing(of); }, template: '<PageBar name="Notes" />' });

  it('is at the left of the bar in a narrow window', async () => {
    windowIs(390);
    const { router } = await show(withThing(() => NOTES), { pinia, at: '/notes/a' });
    await press('All notes', bar());
    expect(router.currentRoute.value.path).toBe('/notes');
  });

  it('is not needed where the list is beside it, nor for what is in none', async () => {
    windowIs(1200);
    await show(withThing(() => NOTES), { pinia });
    expect(() => control('All notes')).toThrow();
    windowIs(390);
    await show(withThing(() => true), { pinia });
    expect(() => control('All notes')).toThrow();
  });

  it.each([
    ['in place of the name', 1200, {}, 0, 'All notes'],
    ['after the name, where what that names is still there', 1200, { afterName: true }, 0, 'Notes All notes'],
    ['after the name of a list that is there in a narrow window', 900, { afterName: true }, 220, 'Notes All notes'],
  ])('has its words where the thing has taken the place of the list: %s', async (_, width, more, list, words) => {
    windowIs(width);
    sideEnd.value = list;
    await show(withThing(() => ({ ...NOTES, over: true, ...more })), { pinia });
    expect(wordsOf(bar())).toBe(words);
    sideEnd.value = 0;
  });

  it('is a round button on a phone, whatever it leads to', async () => {
    windowIs(390);
    await show(withThing(() => ({ ...NOTES, over: true, afterName: true })), { pinia });
    expect([wordsOf(bar()), control('All notes', bar()).className]).toEqual(['', 'icon-btn topbar__back']);
  });

  it('is that of the page and not of what is around it, and goes with it', async () => {
    windowIs(390);
    const open = ref(true);
    const Note = { setup() { useOneThing(() => NOTES); }, template: '<p />' };
    await show({ components: { ...parts, Note }, setup() { useOneThing(() => true); return { open }; }, template: '<PageBar name="Notes" /><Note v-if="open" />' }, { pinia });
    expect(control('All notes')).toBeTruthy();
    open.value = false;
    await nextTick();
    expect(() => control('All notes')).toThrow();
  });
});

describe('the menu of a tight bar', () => {
  const did: string[] = [];
  const Panel = {
    components: { AppPanel },
    setup: () => useBarPanel(() => ({ id: 'display', label: 'Display' })),
    template: '<AppPanel v-model:open="open" :anchor="anchor" label="Display"><button>Order</button></AppPanel>',
  };
  const Page = {
    components: { ...parts, BarMenu, Panel },
    setup: () => ({ items: [{ id: 'rename', label: 'Rename' }], commands: [{ id: 'terminal', label: 'Terminal', run: () => { did.push('terminal'); } }], did }),
    template: `<PageBar name="Chat" :commands="commands" /><InBar place="tools"><BarMenu :items="items" label="More for “Rail”" @select="did.push($event)" /></InBar><Panel />`,
  };
  const inMenu = () => [...document.querySelectorAll('[role="menu"] > li')].map((e) => wordsOf(e as HTMLElement) || '-');

  it('has the commands of the page, and after a line those of the frame', async () => {
    windowIs(390);
    did.length = 0;
    await show(Page, { pinia });
    expect(() => control('More for “Rail”')).toThrow();
    await press('More actions');
    expect(inMenu()).toEqual(['Rename', 'Display', '-', 'Terminal']);
    await press('Rename');
    await press('More actions');
    await press('Terminal');
    expect(did).toEqual(['rename', 'terminal']);
  });

  it('opens a panel, which closes with Escape and gives the focus back to the menu', async () => {
    windowIs(390);
    await show(Page, { pinia });
    control('More actions').focus();
    await press('More actions');
    await press('Display');
    expect(document.activeElement).toBe(control('Order'));
    expect(document.querySelector<HTMLElement>('[role="dialog"]')!.style.visibility, 'it has its place at the menu').toBe('');
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await nextTick();
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(control('More actions'));
  });

  it('is not there in a wide one, where the page has its own menu', async () => {
    windowIs(1200);
    did.length = 0;
    await show(Page, { pinia });
    expect(() => control('More actions')).toThrow();
    await press('More for “Rail”');
    await press('Rename');
    expect(did).toEqual(['rename']);
  });
});

describe('the heading of a page', () => {
  it('is its name in the bar, with the controls of the page beside it', async () => {
    await show({
      components: parts,
      template: `<PageBar name="Schedule" /><PageFrame><template #actions><button>New entry</button></template>
        <PageTabs label="Schedule" :tabs="[{ id: 'week', label: 'Week' }, { id: 'list', label: 'List' }]" of-page v-slot="{ tab }">open: {{ tab }}</PageTabs></PageFrame>`,
    }, { pinia, at: '/schedule' });
    expect(headings()).toEqual(['Schedule']);
    expect(wordsOf(bar())).toBe('ScheduleWeekListNew entry');
    await press('List', bar());
    expect(wordsOf(document.querySelector('main')!)).toBe('open: list');
  });

  it('is not said again below by a page that has the same name', async () => {
    await show({ components: parts, template: '<PageBar name="Shipping" /><PageFrame title="Shipping">the text</PageFrame>' }, { pinia, at: '/shipping' });
    expect(headings()).toEqual(['Shipping']);
    expect(wordsOf(document.querySelector('main')!)).toBe('the text');
  });

  it('is that of the page where it names something else, and then the only one', async () => {
    const title = ref('Login');
    await show({
      components: parts, setup: () => ({ title }),
      template: '<PageBar name="Plan" /><PageFrame :title="title"><template #actions><button>Validate</button></template></PageFrame>',
    }, { pinia, at: '/plan' });
    expect(headings()).toEqual(['Login']);
    expect(wordsOf(bar())).toBe('Plan');
    expect(wordsOf(document.querySelector('main')!)).toBe('LoginValidate');
    title.value = '';
    await nextTick();
    expect(headings()).toEqual(['Plan']);
    expect(wordsOf(bar())).toBe('PlanValidate');
  });
});
