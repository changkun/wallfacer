// Serves the built demo as the website does: in a folder, and not from the computer itself, which
// is why the address has a name in front of localhost.
import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import { extname, join, normalize } from 'node:path';

const TYPES = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.png': 'image/png', '.svg': 'image/svg+xml', '.woff2': 'font/woff2', '.json': 'application/json', '.mjs': 'text/javascript' };
/** A page around the demo, as the website has one. */
const AROUND = '/tools/wallfacer/';
const PAGE = `<!doctype html><title>Around the demo</title><body style="margin:0"><iframe src="demo/?story=ask&theme=light" style="border:0;width:100vw;height:100vh;display:block"></iframe>
<script>window.heard = []; addEventListener('message', ({ data }) => heard.push(data)); window.say = (message) => document.querySelector('iframe').contentWindow.postMessage(message, location.origin);</script>`;
const PREFIX = `${AROUND}demo/`;

export async function serve(folder) {
  const server = createServer(async (request, response) => {
    const path = decodeURIComponent(new URL(request.url, 'http://localhost').pathname);
    if (path === AROUND) return response.writeHead(200, { 'Content-Type': TYPES['.html'] }).end(PAGE);
    const file = join(folder, normalize(path.slice(PREFIX.length) || 'index.html'));
    try {
      if (!path.startsWith(PREFIX) || !file.startsWith(folder)) throw new Error('not there');
      const body = await readFile(file);
      return response.writeHead(200, { 'Content-Type': TYPES[extname(file)] ?? 'application/octet-stream' }).end(body);
    } catch { return response.writeHead(404).end(); }
  });
  await new Promise((listening) => { server.listen(0, '127.0.0.1', listening); });
  const website = `http://website.localhost:${server.address().port}`;
  return { around: website + AROUND, address: website + PREFIX, close: () => server.close() };
}
