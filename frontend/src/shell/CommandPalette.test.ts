import { describe, expect, it, vi } from 'vitest';
import { useUiStore } from '../stores/ui';
import { useDockStore } from '../terminal/dock';
import { control, fill, key, press, settle } from '../../tests/page';
import { field, groups, isOpen, menu, openSearch, rowOf, selected, type } from '../../tests/search';

const focused = () => document.activeElement as HTMLElement;
const caret = (from: number, to = from) => field().setSelectionRange(from, to);
const footer = () => [...document.querySelectorAll('.palette-foot > span')].map((s) => s.textContent!.trim());
/** Presses with the mouse, which takes the focus unless the page prevents it. */
async function pressWithMouse(el: HTMLElement) {
  const down = new MouseEvent('mousedown', { bubbles: true, cancelable: true });
  el.dispatchEvent(down);
  if (!down.defaultPrevented) el.focus();
  el.click();
  await settle();
}

describe('the search panel', () => {
  it('has the focus in its field, and gives it back when it closes', async () => {
    await openSearch();
    expect(focused()).toBe(field());
    expect(document.getElementById(field().getAttribute('aria-activedescendant')!)).toBe(rowOf('Fix the rail'));
    await key(field(), 'Escape');
    expect(isOpen()).toBe(false);
    expect(focused().id).toBe('behind');
  });

  it('closes with its button', async () => {
    await openSearch();
    await press('Close');
    expect(isOpen()).toBe(false);
  });

  it('ends above the keyboard of a phone', async () => {
    vi.stubGlobal('visualViewport', Object.assign(new EventTarget(), { height: 500, offsetTop: 0, scale: 1 }));
    vi.spyOn(document.documentElement, 'clientHeight', 'get').mockReturnValue(844);
    await openSearch();
    expect(document.querySelector<HTMLElement>('.palette-body')!.style.marginBottom).toBe('344px');
  });

  it('starts with the text another screen hands it, once', async () => {
    await openSearch({ seed: 'alpha' });
    expect(field().value).toBe('alpha');
    expect(groups()).toEqual({ Specs: ['Alpha'] });
    await key(field(), 'Escape');
    useUiStore().showPalette = true;
    await settle();
    expect(field().value).toBe('');
  });
});

describe('the rows', () => {
  it('are gone through with the arrows, round the ends', async () => {
    await openSearch();
    await key(field(), 'ArrowDown');
    expect(selected()).toBe('Ship the sheet');
    await key(field(), 'ArrowUp');
    await key(field(), 'ArrowUp');
    expect(selected()).toBe('Open folder…');
    await key(field(), 'ArrowDown');
    expect(selected()).toBe('Fix the rail');
  });

  it.each([
    ['Enter', () => key(field(), 'Enter')],
    ['a press', () => pressWithMouse(rowOf('Fix the rail'))],
    ['their button', () => press('Open “Fix the rail”')],
  ])('open with %s, once', async (_, open) => {
    const { router } = await openSearch();
    const pushed = vi.spyOn(router, 'push');
    await open();
    expect(router.currentRoute.value.fullPath).toBe('/board?task=bbbbbbbb');
    expect(pushed).toHaveBeenCalledTimes(1);
    expect(isOpen()).toBe(false);
  });

  it('are selected by the pointer', async () => {
    await openSearch();
    rowOf('New task').dispatchEvent(new MouseEvent('mousemove', { bubbles: true }));
    await settle();
    expect(selected()).toBe('New task');
  });

  it('begin again with the best one when the text changes', async () => {
    await openSearch();
    await key(field(), 'ArrowDown');
    await fill(field(), 'ship');
    await fill(field(), '');
    expect(selected()).toBe('Fix the rail');
  });

  it('do their work after the panel has given the focus back', async () => {
    await openSearch();
    await fill(field(), 'termin');
    expect(selected()).toBe('Open terminal');
    const dock = useDockStore();
    let at = '';
    vi.spyOn(dock, 'toggleTerminal').mockImplementation(() => { at = focused().id; });
    await key(field(), 'Enter');
    expect(at).toBe('behind');
  });
});

describe('the types', () => {
  it('change with ← and → while nothing is typed, round the ends', async () => {
    await openSearch();
    await key(field(), 'ArrowRight');
    expect(type()).toBe('Tasks');
    expect(focused()).toBe(field());
    await key(field(), 'ArrowLeft');
    await key(field(), 'ArrowLeft');
    expect(type()).toBe('Docs');
    await key(field(), 'ArrowRight');
    expect(type()).toBe('All');
  });

  it('leave the arrows to the caret until it is at the end of the text', async () => {
    await openSearch();
    await fill(field(), 'the');
    caret(1);
    await key(field(), 'ArrowRight');
    await key(field(), 'ArrowLeft');
    expect(type()).toBe('All');
    caret(3);
    await key(field(), 'ArrowLeft');
    expect(type()).toBe('All');
    await key(field(), 'ArrowRight');
    expect(type()).toBe('Tasks');
    caret(0);
    await key(field(), 'ArrowRight');
    expect(type()).toBe('Tasks');
    await key(field(), 'ArrowLeft');
    expect(type()).toBe('All');
  });

  it('leave the arrows to a selection and to other keys', async () => {
    await openSearch();
    await fill(field(), 'the');
    caret(0, 3);
    await key(field(), 'ArrowRight');
    expect(type()).toBe('All');
    await key(field(), 'ArrowLeft');
    expect(type()).toBe('All');
    caret(3);
    for (const held of ['shiftKey', 'altKey', 'metaKey', 'ctrlKey']) {
      await key(field(), 'ArrowRight', { [held]: true });
      expect(type()).toBe('All');
    }
  });

  it('leave the focus in the field when one is pressed', async () => {
    await openSearch();
    await pressWithMouse(control('Specs'));
    expect(type()).toBe('Specs');
    expect(groups()).toEqual({ Specs: ['Alpha'] });
    expect(focused()).toBe(field());
  });

  it('are a group that the arrows go through when it has the focus itself', async () => {
    await openSearch();
    const radio = () => document.querySelector<HTMLElement>('[role="radio"][tabindex="0"]')!;
    radio().focus();
    await key(radio(), 'ArrowRight');
    expect(type()).toBe('Tasks');
    expect(focused()).toBe(radio());
    expect(radio().textContent).toBe('Tasks');
  });

  it('are scrolled into sight when they are chosen', async () => {
    await openSearch();
    const shown: string[] = [];
    const scroll = vi.spyOn(HTMLElement.prototype, 'scrollIntoView').mockImplementation(function show(this: HTMLElement) { shown.push(this.textContent!); });
    await key(field(), 'ArrowLeft');
    scroll.mockRestore();
    expect(shown).toEqual(['Docs']);
  });
});

describe('what else can be done', () => {
  it('opens as a menu by a key, and Escape goes back to the field', async () => {
    await openSearch();
    await key(field(), 'Enter', { altKey: true });
    expect(menu()).toEqual(['Merge', 'Review', 'Sync', 'Changes', 'Activity']);
    expect(focused().textContent).toContain('Merge');
    await key(focused(), 'Escape');
    expect(menu()).toEqual([]);
    expect(isOpen()).toBe(true);
    expect(focused()).toBe(field());
    await key(field(), 'Escape');
    expect(isOpen()).toBe(false);
  });

  it('opens by its button, and Escape goes back to the field as well', async () => {
    await openSearch();
    await pressWithMouse(control('More for “Fix the rail”'));
    expect(menu()).toContain('Sync');
    await key(focused(), 'Escape');
    expect(focused()).toBe(field());
    expect(isOpen()).toBe(true);
  });

  it('is chosen with the arrows and Enter', async () => {
    const { server, router } = await openSearch({ answers: { 'POST /tasks/bbbbbbbb/sync': {} } });
    await key(field(), 'Enter', { altKey: true });
    await key(focused(), 'ArrowDown');
    await key(focused(), 'ArrowDown');
    expect(focused().textContent).toContain('Sync');
    focused().click(); // what a browser makes of Enter on a button
    await settle();
    expect(server.calls.map((c) => c.call)).toContain('POST /tasks/bbbbbbbb/sync');
    expect(router.currentRoute.value.fullPath).toBe('/board');
    expect(isOpen()).toBe(false);
  });

  it('leads to the changes and the activity of a task', async () => {
    const { router } = await openSearch();
    await key(field(), 'Enter', { altKey: true });
    await press('Activity');
    expect(router.currentRoute.value.query).toEqual({ task: 'bbbbbbbb', tab: 'activity' });
  });

  it('keeps its row while the pointer crosses others', async () => {
    await openSearch();
    await key(field(), 'Enter', { altKey: true });
    rowOf('New task').dispatchEvent(new MouseEvent('mousemove', { bubbles: true }));
    await settle();
    expect(selected()).toBe('Fix the rail');
  });

  it('is not offered where there is nothing', async () => {
    const { router } = await openSearch();
    expect(footer().at(-1)).toMatch(/^Actions/);
    await key(field(), 'ArrowUp');
    expect(selected()).toBe('Open folder…');
    expect(footer().at(-1)).toMatch(/^Change type/);
    expect(() => control('More for “Open folder…”')).toThrow();
    await key(field(), 'Enter', { altKey: true });
    expect(menu()).toEqual([]);
    expect(isOpen()).toBe(true);
    expect(router.currentRoute.value.fullPath).toBe('/board');
    // The pointer goes on choosing, as no menu holds the row.
    rowOf('New task').dispatchEvent(new MouseEvent('mousemove', { bubbles: true }));
    await settle();
    expect(selected()).toBe('New task');
  });
});

describe('the keys', () => {
  it('belong to the input method while a word is composed', async () => {
    const { router } = await openSearch();
    for (const init of [{ isComposing: true }, { keyCode: 229 }]) {
      for (const name of ['Enter', 'ArrowDown', 'ArrowRight', 'Escape']) await key(field(), name, init);
      await key(field(), 'Enter', { ...init, altKey: true });
      expect([isOpen(), menu(), type(), selected()]).toEqual([true, [], 'All', 'Fix the rail']);
    }
    expect(router.currentRoute.value.fullPath).toBe('/board');
  });

  it.each([['MacIntel', 'Actions ⌥↩'], ['Win32', 'Actions AltEnter']])('are named in the foot as on the keyboard of %s', async (platform, actions) => {
    const system = vi.spyOn(navigator, 'platform', 'get').mockReturnValue(platform);
    await openSearch();
    system.mockRestore();
    expect(footer()).toEqual(['Close Esc', 'Change type ←→', actions]);
  });
});
