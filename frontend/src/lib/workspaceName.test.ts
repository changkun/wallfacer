import { describe, expect, it } from 'vitest';
import { basename, shortPath, workspaceLabel, workspaceNames } from './workspaceName';

describe('basename', () => {
  it('returns the last path segment', () => {
    expect(basename('/Users/changkun/dev/latere.ai/wallfacer')).toBe('wallfacer');
  });
  it('ignores trailing slashes', () => {
    expect(basename('/tmp/wf-playground/')).toBe('wf-playground');
  });
  it('returns the input when there is no separator', () => {
    expect(basename('oblivion')).toBe('oblivion');
  });
});

describe('shortPath', () => {
  it('writes the home directory as ~', () => {
    expect(shortPath('/Users/me/dev/app')).toBe('~/dev/app');
    expect(shortPath('/srv/app')).toBe('/srv/app');
  });
});

describe('workspaceNames', () => {
  it('adds the folders where two workspaces have the same name', () => {
    const names = workspaceNames([
      { id: '1', name: 'app', folders: ['/Users/me/a/app'] },
      { id: '2', name: '', folders: ['/Users/me/b/app'] },
      { id: '3', name: 'docs', folders: ['/srv/docs'] },
    ]);
    expect([...names.values()]).toEqual(['app (~/a/app)', 'app (~/b/app)', 'docs']);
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

describe('basename on Windows paths', () => {
  it('splits on backslashes, which is how host paths arrive on Windows', () => {
    expect(basename('C:\\Users\\dev\\projects\\wallfacer')).toBe('wallfacer');
  });

  it('ignores trailing backslashes', () => {
    expect(basename('C:\\Users\\dev\\wallfacer\\\\')).toBe('wallfacer');
  });

  it('still handles posix paths', () => {
    expect(basename('/Users/dev/wallfacer')).toBe('wallfacer');
  });
});
