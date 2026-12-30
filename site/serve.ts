// Serves the site at http://localhost:8480/tools/wallfacer/ and builds it again
// when a file of it changes, and the demo in it when one of the console does. PORT chooses
// the port.
import { watch } from 'node:fs';
import { join, resolve } from 'node:path';
import type { Subprocess } from 'bun';

const here = import.meta.dir;
const prefix = '/tools/wallfacer/';
// A process of its own for each build, because a changed module is not loaded twice.
const build = () => Bun.spawnSync(['bun', join(here, 'build.ts')], { stdout: 'inherit', stderr: 'inherit' });
build();
let building: Subprocess | undefined;
/** Takes some seconds, so the pages are there before it. */
function buildDemo() {
  building?.kill();
  building = Bun.spawn(['bun', 'run', 'build:demo', '--logLevel', 'error'], { cwd: resolve(here, '../frontend'), stdout: 'inherit', stderr: 'inherit' });
}
buildDemo();

function whenChanged(folders: string[], then: () => void) {
  let waiting: Timer | undefined;
  for (const folder of folders) {
    watch(resolve(here, folder), { recursive: true }, () => {
      clearTimeout(waiting);
      waiting = setTimeout(then, 100);
    });
  }
}
whenChanged(['src', 'public', '../docs', '../CHANGELOG.md', '../frontend/src/styles'], build);
whenChanged(['../frontend/src', '../frontend/demo'], buildDemo);

const server = Bun.serve({
  port: Number(process.env.PORT ?? 8480),
  async fetch(request) {
    const { pathname } = new URL(request.url);
    if (!pathname.startsWith(prefix)) return Response.redirect(prefix, 302);
    const path = decodeURIComponent(pathname.slice(prefix.length));
    const file = Bun.file(join(here, 'dist', path.endsWith('/') || path === '' ? `${path}index.html` : path));
    if (await file.exists()) return new Response(file, { headers: { 'Cache-Control': 'no-store' } });
    return path.includes('.') ? new Response('Not found', { status: 404 }) : Response.redirect(`${pathname}/`, 301);
  },
});
console.log(`http://localhost:${server.port}${prefix}`);
