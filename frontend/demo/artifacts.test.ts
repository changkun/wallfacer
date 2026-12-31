import { expect, it } from 'vitest';
import { answerTo } from './answers';
import { sourceOfArtifact } from './artifacts';

it('has the source of every artifact of the list, and of nothing else', async () => {
  const { pages } = await answerTo('GET /pages', '/pages');
  const own = pages.filter((page) => !page.part);
  expect(own.length).toBeGreaterThan(0);
  for (const { folder, path } of own) expect((await sourceOfArtifact(`${folder}/${path}`))?.body, path).toMatch(/<(svg|!doctype html|html)/i);
  expect(await sourceOfArtifact('/home/me/agentlog/README.md')).toBeUndefined();
});
