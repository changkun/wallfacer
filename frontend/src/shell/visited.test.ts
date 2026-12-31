// The arrows to the views before and after. The browser knows them, and so does the history of the demo.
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

describe('the arrows in the sidebar', () => {
  it('lead to the view before and back again, and are grey while there is none', async () => {
    const { router } = await show({ components: { AppRail }, template: '<AppRail :collapsed="false" />' }, { pinia, at: '/settings?tab=models', history });
    const [back, forward] = ['Back', 'Forward'].map((name) => () => control(name) as HTMLButtonElement);
    expect([back().disabled, forward().disabled]).toEqual([true, true]);
    // An address that only gets more exact is no other view.
    await router.replace('/settings?tab=models&ws=one');
    expect(back().disabled).toBe(true);
    await router.push('/schedule?event=e1');
    await nextTick();
    expect(back().disabled).toBe(false);
    await press('Back');
    await comes('/settings?tab=models&ws=one');
    expect([back().disabled, forward().disabled]).toEqual([true, false]);
    await press('Forward');
    await comes('/schedule?event=e1');
    expect([back().disabled, forward().disabled]).toEqual([false, true]);
  });

  it('are not in the folded one', async () => {
    await show({ components: { AppRail }, template: '<AppRail :collapsed="true" />' }, { pinia, at: '/board', history });
    expect(() => control('Back')).toThrow();
    expect(() => control('Forward')).toThrow();
  });
});

describe('the arrows in the bar', () => {
  it('are there where no sidebar has them, once there is a view before or after', async () => {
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
    expect(arrows()[0].disabled).toBe(true);
    await press('Forward');
    await comes('/board');
  });

  it('are one on a phone, whose browser has its own way for the other', async () => {
    windowIs(390);
    const { router } = await show({ components: { Topbar }, template: '<Topbar leads-back />' }, { pinia, at: '/settings', history });
    await router.push('/board');
    await nextTick();
    expect(document.querySelectorAll('header.topbar .icon-btn[aria-label="Forward"]')).toHaveLength(0);
    arrows()[0].click();
    await comes('/settings');
    expect(arrows()).toEqual([]);
  });

  it('give way to the way back that the page has', async () => {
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

  it('give way to one that stands after the name of the page too', async () => {
    const Page = { components: { Topbar }, setup() { useOneThing(() => ({ label: 'All notes', to: '/notes', over: true, afterName: true })); }, template: '<Topbar leads-back />' };
    const { router } = await show(Page, { pinia, at: '/board', history });
    await router.push('/notes/n1');
    await nextTick();
    expect(control('All notes')).toBeTruthy();
    expect(arrows()).toEqual([]);
  });
});
