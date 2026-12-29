import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick, ref } from 'vue';
import { press, show, stores, windowIs, wordsOf } from '../../tests/page';
import { barIsTight } from './bar';
import InBar from './InBar.vue';
import PageBar from './PageBar.vue';
import PageFrame from './PageFrame.vue';
import PageTabs from './PageTabs.vue';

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
