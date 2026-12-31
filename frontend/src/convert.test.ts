import { beforeEach, describe, expect, it, vi } from 'vitest';
import { openWorkspace, stores } from '../tests/page';
import { useBoardStore } from './board/board';
import { STANDARD } from './board/view';
import { readKept } from './chat/kept';
import { convertKept } from './convert';
import { getStored, setStored, storedKeys } from './lib/storage';
import { deserialize, dockPanel, isPanelPresent } from './terminal/layout';
import { DOCK_LAYOUT_KEY } from './terminal/types';
import { draftsOf } from './whiteboard/drafts';
import { addressOf } from './whiteboard/drawings';

const layout = () => deserialize(getStored(DOCK_LAYOUT_KEY));

describe('what an earlier version has kept in the browser', () => {
  beforeEach(() => {
    localStorage.clear();
    stores();
  });

  it('has messages that waited, which are in the text of their chat now', () => {
    const old = (text: string, at: number) => ({ id: text, text, harness: 'claude', spec: '', at });
    setStored('wallfacer-chat:a', JSON.stringify({ text: 'half', undone: [2], waiting: [old('two', 2), old('one', 1)] }));
    setStored('wallfacer-chat:b', JSON.stringify({ waiting: [old('three', 3)] }));
    setStored('wallfacer-chat:c', JSON.stringify({ text: 'mine' }));
    convertKept();
    expect(readKept('a')).toMatchObject({ text: 'one\n\ntwo\n\nhalf', undone: [2] });
    expect([readKept('b').text, readKept('c').text]).toEqual(['three', 'mine']);
    expect(getStored('wallfacer-chat:a')).not.toContain('waiting');
  });

  it('has one choice for the tools of all texts, which is that of the notes now', () => {
    setStored('wallfacer-text-tools', 'off');
    setStored('wallfacer-text-tools-quiet', 'on');
    convertKept();
    expect([getStored('wallfacer-text-tools-note'), ...storedKeys('wallfacer-text-tools')]).toEqual(['off', 'wallfacer-text-tools-note']);
  });

  it('has the height of the terminal, which stays closed', () => {
    setStored('wallfacer-panel-height', '340');
    convertKept();
    expect(isPanelPresent(layout()!, 'terminal')).toBe(false);
    expect(dockPanel(layout()!, 'terminal', 'bottom').sizes.bottom).toBe(340);
    expect(getStored('wallfacer-panel-height')).toBeNull();
  });

  it.each([
    [{ 'wallfacer-spec-filter': 'incomplete' }, { status: 'open' }],
    [{ 'wallfacer-spec-filter': 'archived', 'wallfacer-plan-view': 'map' }, { layout: 'map', status: 'archived' }],
    [{ 'wallfacer-spec-filter': 'all', 'wallfacer-plan-view': 'list' }, null],
  ])('has the choices of the plan in one place: %j', (before, after) => {
    Object.entries(before).forEach(([key, value]) => setStored(key, value));
    convertKept();
    expect(JSON.parse(getStored('wallfacer-display:plan') ?? 'null')).toEqual(after);
    expect(Object.keys(before).map(getStored)).toEqual(Object.keys(before).map(() => null));
  });

  it.each([
    [{ rows: 'person', order: 'newest', empty: true }, { layout: 'lanes', lanes: 'person', order: 'newest' }],
    [{ group: 'tag', rows: 'status', shown: ['tags', 'text'] }, { layout: 'lanes', group: 'tag', lanes: 'tag', cards: 'large' }],
    [{ group: 'project', rows: 'model' }, { layout: 'lanes', group: 'project', lanes: 'model' }],
    [{ layout: 'list', rows: 'project', finished: 'week' }, { layout: 'list', finished: 'week' }],
    [{ rows: 'none', shown: ['tags'] }, {}],
  ])('has the rows of the board, which are lanes now: %j', async (before, after) => {
    setStored('wallfacer-display:board', JSON.stringify(before));
    convertKept();
    stores();
    expect(useBoardStore().view).toEqual({ ...STANDARD, ...after });
    // What is chosen after that is kept without what has no place any more.
    useBoardStore().change({ order: 'changed' });
    expect(JSON.parse(getStored('wallfacer-display:board')!)).toEqual({ ...after, order: 'changed' });
  });

  it('has a board whose choices cannot be read as they are', () => {
    for (const kept of ['{', 'null', '7', '{"rows":["project"],"shown":7}', '{"rows":"size"}']) {
      localStorage.clear();
      setStored('wallfacer-display:board', kept);
      expect(convertKept).not.toThrow();
      stores();
      expect(useBoardStore().view.layout).toBe('columns');
    }
  });

  it('has what was not saved of the only drawing, which is the first one now', () => {
    const draft = { drawing: '{}', common: { a: 1 } };
    setStored('wallfacer-whiteboard-draft:w1:abc', JSON.stringify(draft));
    openWorkspace('w1', ['/w1']);
    convertKept();
    expect(draftsOf(addressOf('first')).drafts).toEqual([draft]);
    expect(getStored('wallfacer-whiteboard-draft:w1:abc')).toBeNull();
  });

  it('is converted once', () => {
    convertKept();
    expect(layout()).toBeNull();
    setStored('wallfacer-panel-height', '340');
    convertKept();
    expect(getStored('wallfacer-panel-height')).toBe('340');
  });

  it('keeps nobody out whose browser refuses to store', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('denied'); });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('denied'); });
    expect(convertKept).not.toThrow();
    vi.restoreAllMocks();
  });
});
