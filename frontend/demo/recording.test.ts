import { readdirSync, readFileSync } from 'node:fs';
import { hostname } from 'node:os';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { cleaner, leaksIn } from '../scripts/ui-shots/clean.mjs';
import { PERSON } from './computer';

const folder = join(import.meta.dirname, 'recording');
const files = readdirSync(folder, { recursive: true, encoding: 'utf8' }).filter((name) => /\.\w+$/.test(name));

describe('the recording', () => {
  it.each(files)('%s has nothing of the computer that made it', (name) => {
    // A picture is read as well: some programs write into it who has made it.
    expect(leaksIn(readFileSync(join(folder, name), 'latin1'), hostname())).toEqual([]);
  });

  it('would be refused with a home folder, a temporary one or a key in it', () => {
    for (const text of ['/Users/somebody/agentlog', '/private/var/x', '/var/folders/ab/T', 'sk-ant-0123456789', 'ghp_0123456789abcdefghijABCDEFGHIJ']) expect(leaksIn(`"${text}"`, 'studio')).not.toEqual([]);
  });
});

describe('the name of the computer', () => {
  const recorded = (computer: string) => cleaner({ folder: '/tmp/x/agentlog', workspace: 'w1', kept: 'k1', port: '8080', computer })({ computer, project: 'app, iPhone' });

  it('is refused and replaced where it says whose it is', () => {
    for (const text of ['Somebodys-iPhone.local', 'somebodys-iphone']) expect(leaksIn(`"${text}"`, 'Somebodys-iPhone.local')).not.toEqual([]);
    expect(recorded('Somebodys-iPhone.local')).toEqual({ computer: 'studio.local', project: 'app, iPhone' });
  });

  it.each(['iPhone', 'Mac.lan', 'MacBook-Pro-2.local'])('is a word like others where it is that of a kind of device: %s', (name) => {
    expect(leaksIn('{"mac":true,"project":"app, iPhone"}', name)).toEqual([]);
    expect(recorded(name)).toEqual({ computer: name, project: 'app, iPhone' });
  });
});

it('has the address of its person in no file, where a program that collects addresses would find it', () => {
  const all = readdirSync(import.meta.dirname, { recursive: true, encoding: 'utf8' }).filter((name) => /\.\w+$/.test(name));
  expect(PERSON.email).toMatch(/^\w+@\w+\.\w+$/);
  expect(all.filter((name) => readFileSync(join(import.meta.dirname, name), 'latin1').includes(PERSON.email))).toEqual([]);
});
