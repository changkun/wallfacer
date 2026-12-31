// Builds the demo of the website: the console with a stand-in for its server, see demo/README.md.
import vue from '@vitejs/plugin-vue';
import { readdir, readFile } from 'node:fs/promises';
import { dirname, extname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig, type Plugin } from 'vite';
import { hoverForPointers } from './scripts/hover.ts';
import { textsInLanguage } from './scripts/i18n/plugin.ts';
import { withinPolicy } from './vite.config.ts';

const at = (path: string) => fileURLToPath(new URL(path, import.meta.url));

/** The parts that need the program: a drawing has 17 MB of fonts, and an app that is tried out runs on a computer. */
const LEFT_OUT: Record<string, string> = {
  './whiteboard/WhiteboardPage.vue': at('demo/WhiteboardPage.vue'), './AppPage.vue': at('demo/AppPage.vue'),
};
const leftOut: Plugin = {
  name: 'left-out',
  enforce: 'pre',
  resolveId: (source, importer) => (importer?.includes('/src/') ? LEFT_OUT[source] : undefined),
};

/** The console names its few pictures from the root of its server, and the demo stands in a folder. */
const ownPictures: Plugin = {
  name: 'own-pictures',
  async transform(code, id) {
    if (!id.includes('/src/')) return null;
    let next = code;
    for (const [address, name] of code.matchAll(/\/static\/([\w-]+\.png)/g)) next = next.replaceAll(address, `data:image/png;base64,${await readFile(at(`public/static/${name}`), 'base64')}`);
    return next === code ? null : { code: next, map: null };
  },
};

/** A diagram stands in a frame, which gets the styles of the letters as a text. */
const FONT = at('../site/public/inter.woff2');
const lettersInFrames: Plugin = {
  name: 'letters-in-frames',
  enforce: 'post',
  transform: (code, id) => (id.endsWith('/fonts.css?raw')
    ? { code: `import font from ${JSON.stringify(`${FONT}?url`)};\n${code.replace('export default ', 'const faces = ')}\nexport default faces.replace('/fonts/inter.woff2', font);`, map: null }
    : null),
};

/** What agents of the demo data have made to be looked at, in the folder that the recording names. */
async function alone(path: string): Promise<string | Uint8Array> {
  // The frame around such a page has no origin, so without a word of the server it gets no module and no font.
  const beside = (name: string) => readFile(join(dirname(path), name));
  const text = async (with_: RegExp, by: (name: string) => Promise<string>) => {
    let said = await readFile(path, 'utf8');
    for (const [all, name] of said.matchAll(with_)) { const put = await by(name); said = said.replace(all, () => put); }
    return said;
  };
  if (path.endsWith('.html')) return text(/<script type="module" src="([^"]+)"><\/script>/g, async (name) => `<script type="module">${await inlined(await beside(name).then(String), beside)}</script>`);
  if (path.endsWith('.css')) return text(/url\(([\w.-]+\.woff2)\)/g, async (name) => `url(data:font/woff2;base64,${(await beside(name)).toString('base64')})`);
  return readFile(path);
}
/** A script that reads a file beside it, with that file in it. */
async function inlined(script: string, beside: (name: string) => Promise<Buffer>): Promise<string> {
  const name = /await \(await fetch\('([^']+\.json)'\)\)\.json\(\)/.exec(script);
  return name ? script.replace(name[0], String(await beside(name[1])).trim()) : script;
}
const PAGES = at('scripts/ui-shots/seed/pages/');
const madePages: Plugin = {
  name: 'made-pages',
  configureServer(server) {
    server.middlewares.use('/page/agentlog/', (request, response, next) => {
      const path = join(PAGES, decodeURIComponent(new URL(request.url ?? '/', 'http://demo').pathname));
      const type = { '.html': 'text/html; charset=utf-8', '.css': 'text/css', '.svg': 'image/svg+xml', '.mjs': 'text/javascript' }[extname(path)];
      alone(path).then((body) => { if (type) response.setHeader('Content-Type', type); response.end(body); }, next);
    });
  },
  async generateBundle() {
    for (const file of await readdir(PAGES, { recursive: true, withFileTypes: true })) {
      const path = `${file.parentPath}/${file.name}`.replace(/\/+/g, '/');
      if (file.isFile()) this.emitFile({ type: 'asset', fileName: `page/agentlog/${path.slice(PAGES.length)}`, source: await alone(path) });
    }
  },
};

export default defineConfig({
  root: at('demo'),
  base: './',
  publicDir: false,
  css: { postcss: { plugins: [hoverForPointers] } },
  plugins: [leftOut, textsInLanguage, vue(), withinPolicy, ownPictures, lettersInFrames, madePages],
  // The website has the letters that its texts need, a fifth of the whole file.
  resolve: { alias: { '/fonts/inter.woff2': FONT } },
  optimizeDeps: { include: ['vue', 'pinia'], exclude: ['vue-router'] },
  server: { port: 5174, fs: { allow: [at('..')] } },
  worker: { format: 'es' },
  build: { outDir: at('../site/dist/demo'), assetsDir: 'a', emptyOutDir: true, target: 'es2022', chunkSizeWarningLimit: 2000 },
});
