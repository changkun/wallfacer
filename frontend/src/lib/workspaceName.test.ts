import { describe, expect, it } from 'vitest';
import { shortPath, workspaceLabel, workspaceNames } from './workspaceName';

describe('shortPath', () => {
  it('writes the home directory as ~', () => {
    expect(shortPath('/Users/me/dev/app')).toBe('~/dev/app');
    expect(shortPath('/srv/app')).toBe('/srv/app');
  });
});

describe('workspaceNames', () => {
  it('says where a workspace is when two have the same name', () => {
    const names = workspaceNames([
      { id: '1', name: 'app', folders: ['/Users/me/a/app'] },
      { id: '2', name: '', folders: ['/Users/me/b/app'] },
      { id: '3', name: 'docs', folders: ['/srv/docs'] },
      { id: '4', name: 'app', folders: ['/Users/me/a/server'] },
      { id: '5', name: 'app', folders: ['/srv/one', '/srv/two'] },
      { id: '6', name: 'app', folders: [] },
      { id: '7', name: 'app', folders: ['/Users/me/a/app'], team_board: 'b' },
    ]);
    expect([...names.values()]).toEqual([
      { label: 'app', place: '~/a' },
      { label: 'app', place: '~/b' },
      { label: 'docs', place: '' },
      { label: 'app', place: '~/a/server' },
      { label: 'app', place: '/srv/one, /srv/two' },
      { label: 'app', place: '' },
      { label: 'app', place: 'board of the team' },
    ]);
  });
});

describe('workspaceLabel', () => {
  it('prefers the trimmed name', () => {
    expect(workspaceLabel('  Oblivion  ', ['/a/b'])).toBe('Oblivion');
  });
  it('falls back to folder basenames joined with " + " when unnamed', () => {
    // Regression: nameless workspaces used to render blank in the sidebar,
    // picker, settings, and status bar.
    expect(workspaceLabel('', ['/dev/review', '/dev/wallfacer'])).toBe('review + wallfacer');
    expect(workspaceLabel(undefined, ['/dev/wallfacer/'])).toBe('wallfacer');
  });
  it('never renders blank: placeholder when name and folders are empty', () => {
    expect(workspaceLabel('   ', [])).toBe('Untitled workspace');
    expect(workspaceLabel(undefined, [])).toBe('Untitled workspace');
  });
});
