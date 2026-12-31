// Serves the built website with the demo in it, in a folder as it is published, and not from the
// computer itself, which is why the address has a name in front of localhost.
import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import { extname, join, normalize } from 'node:path';

const TYPES = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.png': 'image/png', '.webp': 'image/webp', '.svg': 'image/svg+xml', '.woff2': 'font/woff2', '.json': 'application/json', '.mjs': 'text/javascript' };
const PREFIX = '/tools/wallfacer/';

export async function serve(folder) {
  const server = createServer(async (request, response) => {
    const path = decodeURIComponent(new URL(request.url, 'http://localhost').pathname);
    const file = join(folder, normalize(path.slice(PREFIX.length)), path.endsWith('/') ? 'index.html' : '');
    // A page with nothing on it, into which a test puts a frame.
    if (path === `${PREFIX}empty`) return response.writeHead(200, { 'Content-Type': TYPES['.html'] }).end('<!doctype html><title>empty</title><p>Empty</p>');
    try {
      if (!path.startsWith(PREFIX) || !file.startsWith(folder)) throw new Error('not there');
      const body = await readFile(file);
      return response.writeHead(200, { 'Content-Type': TYPES[extname(file)] ?? 'application/octet-stream' }).end(body);
    } catch { return response.writeHead(404).end(); }
  });
  await new Promise((listening) => { server.listen(0, '127.0.0.1', listening); });
  const website = `http://website.localhost:${server.address().port}${PREFIX}`;
  return { website, demo: `${website}demo/`, close: () => server.close() };
}
