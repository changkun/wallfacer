import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { defineComponent, h, nextTick, ref } from 'vue';
import { atFoot, fieldAtFoot, withFoot } from '../../tests/foot';
import { control, field, fill, press, serve, settle, show, stores, windowIs, wordsOf } from '../../tests/page';
import AtFoot from './AtFoot.vue';
import FootButton from './FootButton.vue';
import MarkdownField from './markdown/MarkdownField.vue';
import SendButton from './SendButton.vue';

beforeEach(() => serve({}));
afterEach(() => vi.unstubAllGlobals());

const commenting = ref(false);
const away = ref(false);
const text = ref('');
const added = ref('');
const sent = ref('');
beforeEach(() => { commenting.value = away.value = false; text.value = added.value = sent.value = ''; });

/** A page with a field and a step, and a comment that somebody can ask for. */
const Page = defineComponent(() => () => [
  h('p', 'What it is about'),
  h(AtFoot, { hidden: away.value }, { default: () => h(MarkdownField, {
    modelValue: text.value, 'onUpdate:modelValue': (v: string) => { text.value = v; }, label: 'Reply', placeholder: 'Reply to the agent',
    adds: [{ id: 'files', label: 'Files…' }], onAdd: (id: string) => { added.value = id; },
  }, { default: () => h(SendButton, { label: 'Send', disabled: !text.value, onClick: () => { sent.value = text.value; } }) }) }),
  h(AtFoot, { as: 'step' }, { default: () => h('button', 'Merge') }),
  commenting.value && h(AtFoot, { about: 'Comment on line 7', leave: 'Cancel', onLeave: () => { commenting.value = false; } },
    { default: () => h(MarkdownField, { modelValue: '', label: 'Comment' }) }),
]);
const page = () => document.querySelector('.the-page')!;

it('has the field and the step of a page at the foot of a phone', async () => {
  windowIs(390);
  await show(withFoot(Page), { pinia: stores() });
  expect(wordsOf(page() as HTMLElement)).toBe('What it is about');
  expect(fieldAtFoot()?.getAttribute('aria-label')).toBe('Reply');
  expect(control('Merge').closest('.foot-place__in')).not.toBeNull();
});

it('has them in the page in a wider window', async () => {
  windowIs(1200);
  await show(withFoot(Page), { pinia: stores() });
  expect(atFoot()).toEqual([]);
  expect(page().contains(field('Reply'))).toBe(true);
  expect(page().contains(control('Merge'))).toBe(true);
});

it('gives the place to the field that was asked for last, until it is put away', async () => {
  windowIs(390);
  await show(withFoot(Page), { pinia: stores() });
  commenting.value = true;
  await settle();
  expect(fieldAtFoot()?.getAttribute('aria-label')).toBe('Comment');
  expect(document.body.textContent).toContain('Comment on line 7');
  await press('Cancel');
  expect(fieldAtFoot()?.getAttribute('aria-label')).toBe('Reply');
});

it('leaves the foot free while its part of the page is out of sight', async () => {
  windowIs(390);
  await show(withFoot(Page), { pinia: stores() });
  away.value = true;
  await settle();
  expect([fieldAtFoot(), page().contains(field('Reply'))]).toEqual([null, true]);
});

it('is one line until somebody writes, with what can be added behind one button', async () => {
  windowIs(390);
  await show(withFoot(Page), { pinia: stores() });
  const names = () => [...atFoot()[0].querySelectorAll<HTMLElement>('button')].filter((b) => !(b as HTMLButtonElement).disabled).map((b) => b.getAttribute('aria-label'));
  expect(names()).toEqual(['Insert']);
  await press('Insert');
  await press('Files…');
  expect(added.value).toBe('files');
  await fill(field('Reply'), 'More of it');
  await settle();
  expect(names()).toEqual(['Insert', 'Formatting', 'Send']);
  await press('Send');
  expect(sent.value).toBe('More of it');
});

it('stands on the keyboard while that is up', async () => {
  windowIs(390);
  const seen = Object.assign(new EventTarget(), { height: 844, offsetTop: 0, scale: 1 });
  vi.stubGlobal('visualViewport', seen);
  vi.spyOn(document.documentElement, 'clientHeight', 'get').mockReturnValue(844);
  await show(withFoot(Page), { pinia: stores() });
  const place = document.querySelector<HTMLElement>('.foot-place__in')!;
  const below = async (over: object) => {
    Object.assign(seen, over);
    seen.dispatchEvent(new Event('resize'));
    await nextTick();
    return place.style.getPropertyValue('--foot-below');
  };
  expect(await below({ height: 508 })).toBe('344px');
  expect(await below({ offsetTop: 100 }), 'the browser moved the page').toBe('244px');
  expect(await below({ height: 844, offsetTop: 0 }), 'it is down').toBe('');
});

const asked = ref(0);
const List = () => h(FootButton, { label: 'New task', onPress: () => { asked.value += 1; } }, { default: () => h('button', 'New task in the bar') });
it('has the first step of a list as a button over it', async () => {
  windowIs(390);
  asked.value = 0;
  await show(withFoot(List), { pinia: stores() });
  await press('New task');
  expect(asked.value).toBe(1);
  expect(document.body.textContent).not.toContain('in the bar');
});

it('has that button in the bar of a wider window', async () => {
  windowIs(1200);
  await show(withFoot(List), { pinia: stores() });
  expect(control('New task in the bar')).toBeTruthy();
});
