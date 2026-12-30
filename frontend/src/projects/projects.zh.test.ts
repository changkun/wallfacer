import { expect, it } from 'vitest';
import { speak } from '../i18n';
import { projectsOn } from '../team/board';
import { UNNAMED, named } from './projects';

it('names the first project in the language, until a person has named it', async () => {
  await speak('zh');
  expect([{ id: '', name: UNNAMED }, { id: '', name: 'Tools' }, { id: 'a1', name: UNNAMED }].map((p) => named(p).name)).toEqual(['常规', 'Tools', UNNAMED]);
  expect(projectsOn({ projects: [{ id: 'a1', name: 'Tools' }] } as Parameters<typeof projectsOn>[0]).map((p) => p.name)).toEqual(['常规', 'Tools']);
});
