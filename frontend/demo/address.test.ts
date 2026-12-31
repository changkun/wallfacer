import { expect, it } from 'vitest';
import { nameOf, partOf, pictureFile } from './address';

const named = (address: string) => { const { pathname, searchParams } = new URL(address, 'http://console'); return nameOf(pathname, searchParams); };

it('names an answer without the workspace, the key, or the order of what was asked', () => {
  expect(named('/api/o/local/w/w1/explorer/file?workspace=%2Fhome%2Fmara%2Fagentlog&path=a%20b.go&token=x')).toBe('/explorer/file?path=a b.go&workspace=/home/mara/agentlog');
  expect(named('/api/o/local/w/w1')).toBe('/');
  expect(named('/api/config')).toBe('/api/config');
});

it('finds the file of the recording that has an answer', () => {
  expect(['/', '/tasks', '/tasks/t1/diff', '/explorer/tree?path=x', '/api/agents', '/api/config', '/shipping', '/graph'].map(partOf))
    .toEqual(['workspace', 'workspace', 'tasks', 'files', 'agents', 'computer', 'shipping', 'workspace']);
});

it('names the file of a picture', () => {
  expect(pictureFile('/tasks/t1/evidence/running.png')).toBe('tasks-t1-evidence-running.png');
});
