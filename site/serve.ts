// Serves the site at http://localhost:8480/tools/wallfacer/ and builds it again
// when a file of it changes. PORT chooses the port.
import { watch } from 'node:fs';
import { join, resolve } from 'node:path';

const here = import.meta.dir;
const prefix = '/tools/wallfacer/';
// A process of its own for each build, because a changed module is not loaded twice.
const build = () => Bun.spawnSync(['bun', join(here, 'build.ts')], { stdout: 'inherit', stderr: 'inherit' });
build();

let waiting: Timer | undefined;
for (const folder of ['src', 'public', '../docs', '../CHANGELOG.md', '../frontend/src/styles']) {
  watch(resolve(here, folder), { recursive: true }, () => {
    clearTimeout(waiting);
    waiting = setTimeout(build, 100);
  });
}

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
