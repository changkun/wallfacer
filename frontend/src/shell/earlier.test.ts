// The arrow to the view before. Only a history of the browser knows what was before.
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { nextTick, ref } from 'vue';
import { createWebHistory, type RouterHistory } from 'vue-router';
import { control, openWorkspace, press, serve, settle, show, stores, windowIs } from '../../tests/page';
import { useOneThing } from '../ui/bar';
import AppRail from './AppRail.vue';
import Topbar from './Topbar.vue';

let pinia: ReturnType<typeof stores>;
let history: RouterHistory;
beforeEach(() => {
  window.history.replaceState(null, '', '/');
  history = createWebHistory();
  pinia = stores();
  openWorkspace();
  windowIs(1440);
  serve({ 'GET /git/status': [], 'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: '' } });
});
afterEach(() => history.destroy());

const comes = (to: string) => expect.poll(() => `${location.pathname}${location.search}`).toBe(to).then(settle);
const arrows = () => [...document.querySelectorAll<HTMLButtonElement>('header.topbar [aria-label="Back"]')];

describe('the arrow in the sidebar', () => {
  it('leads to the view before, and is grey while there is none', async () => {
    const { router } = await show({ components: { AppRail }, template: '<AppRail :collapsed="false" />' }, { pinia, at: '/settings?tab=models', history });
    const back = () => control('Back') as HTMLButtonElement;
    expect(back().disabled).toBe(true);
    // An address that only gets more exact is no other view.
    await router.replace('/settings?tab=models&ws=one');
    expect(back().disabled).toBe(true);
    await router.push('/schedule?event=e1');
    await nextTick();
    expect(back().disabled).toBe(false);
    await press('Back');
    await comes('/settings?tab=models&ws=one');
    expect(back().disabled).toBe(true);
    // It went back in the history, and did not go on to the same page.
    expect(router.options.history.state.forward).toBe('/schedule?event=e1');
  });

  it('is not in the folded one', async () => {
    await show({ components: { AppRail }, template: '<AppRail :collapsed="true" />' }, { pinia, at: '/board', history });
    expect(() => control('Back')).toThrow();
  });
});

describe('the arrow in the bar', () => {
  it('is there where no sidebar has it, once there is a view before', async () => {
    const leads = ref(true);
    const { router } = await show({ components: { Topbar }, setup: () => ({ leads }), template: '<Topbar :leads-back="leads" />' }, { pinia, at: '/settings', history });
    expect(arrows()).toEqual([]);
    await router.push('/board');
    await nextTick();
    expect(arrows()).toHaveLength(1);
    leads.value = false;
    await nextTick();
    expect(arrows()).toEqual([]);
    leads.value = true;
    await nextTick();
    arrows()[0].click();
    await comes('/settings');
  });

  it('gives way to the way back that the page has', async () => {
    windowIs(390);
    const label = ref('');
    const Page = { components: { Topbar }, setup() { useOneThing(() => (label.value ? { label: label.value, to: '/notes' } : undefined)); }, template: '<Topbar leads-back />' };
    const { router } = await show(Page, { pinia, at: '/board', history });
    await router.push('/notes/n1');
    await nextTick();
    expect(document.querySelectorAll('.topbar__back')).toHaveLength(1);
    label.value = 'All notes';
    await nextTick();
    expect([...document.querySelectorAll('.topbar__back')].map((a) => a.getAttribute('aria-label'))).toEqual(['All notes']);
  });

  it('gives way to one that stands after the name of the page too', async () => {
    const Page = { components: { Topbar }, setup() { useOneThing(() => ({ label: 'All notes', to: '/notes', over: true, afterName: true })); }, template: '<Topbar leads-back />' };
    const { router } = await show(Page, { pinia, at: '/board', history });
    await router.push('/notes/n1');
    await nextTick();
    expect(control('All notes')).toBeTruthy();
    expect(arrows()).toEqual([]);
  });
});
