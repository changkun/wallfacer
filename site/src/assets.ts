// The files beside the pages. Each is published under a name that holds a hash
// of its content, because the browser and the cache in front of the server keep
// such a file for hours: a changed file has to have another address.
import { mkdir } from 'node:fs/promises';
import { basename, extname, join, resolve } from 'node:path';

const FOLDER = 'a';

export interface Film {
  width: number;
  height: number;
  seconds: number;
  /** When each part begins, in seconds. Only the long film has parts. */
  parts: number[];
}

export class Assets {
  private readonly names = new Map<string, string>();
  private readonly films: Record<string, Film> = {};

  private constructor(private readonly out: string) {}

  static async collect(repo: string, out: string): Promise<Assets> {
    const assets = new Assets(out);
    await mkdir(join(out, FOLDER), { recursive: true });
    const site = join(repo, 'site');

    for (const icon of ['app-icon.png', 'tab-light.png', 'tab-dark.png']) {
      await assets.add(icon, join(repo, 'frontend/public/static', icon));
    }
    await assets.addFolder('images', join(repo, 'docs/guide/images'));
    await assets.addFolder('', join(site, 'public'));
    for await (const file of new Bun.Glob('*.json').scan(join(site, 'public/film'))) {
      const film = await Bun.file(join(site, 'public/film', file)).json() as Omit<Film, 'parts'> & { parts: Record<string, number> };
      assets.films[basename(file, '.json')] = { ...film, parts: Object.values(film.parts).sort((a, b) => a - b) };
    }

    const look = ['frontend/src/styles/tokens.css', 'frontend/src/styles/syntax.css', 'site/src/style.css'];
    // The console imports its fonts from another place than the site.
    const css = (await Promise.all(look.map((file) => Bun.file(join(repo, file)).text()))).join('\n').replace(/^@import .*$/gm, '');
    await assets.addText('style.css', css.replace(/url\("([^"]+)"\)/g, (_, name) => `url("${basename(assets.url(name, ''))}")`));
    await assets.bundle(resolve(site, 'src/client/main.ts'), resolve(site, 'src/client/diagrams.ts'));
    return assets;
  }

  /** The address of a file, seen from a page whose way to the start is root. */
  url(name: string, root: string): string {
    const published = this.names.get(name);
    if (!published) throw new Error(`the site has no file ${name}`);
    return `${root}${published}`;
  }
  has(name: string): boolean {
    return this.names.has(name);
  }
  film(name: string): Film {
    const film = this.films[name];
    if (!film) throw new Error(`the film ${name} is not recorded; run site/film/record.sh ${name}`);
    return film;
  }
  published(): Set<string> {
    return new Set(this.names.values());
  }

  private async addFolder(prefix: string, folder: string): Promise<void> {
    for await (const file of new Bun.Glob('**/*').scan(folder)) {
      if (!file.endsWith('.json')) await this.add(prefix ? `${prefix}/${file}` : file, join(folder, file));
    }
  }
  private async add(name: string, file: string): Promise<void> {
    await this.publish(name, new Uint8Array(await Bun.file(file).arrayBuffer()));
  }
  private async addText(name: string, text: string): Promise<void> {
    await this.publish(name, new TextEncoder().encode(text));
  }
  private async publish(name: string, content: Uint8Array): Promise<void> {
    const ending = extname(name);
    const flat = name.slice(0, -ending.length).replaceAll('/', '-');
    const hash = new Bun.CryptoHasher('sha256').update(content).digest('hex').slice(0, 10);
    const published = `${FOLDER}/${flat}.${hash}${ending}`;
    this.names.set(name, published);
    await Bun.write(join(this.out, published), content);
  }

  private async bundle(...entries: string[]): Promise<void> {
    const built = await Bun.build({
      entrypoints: entries, outdir: join(this.out, FOLDER), target: 'browser', format: 'esm', minify: true, splitting: true,
      naming: { entry: '[name].[hash].[ext]', chunk: 'part.[hash].[ext]' },
    });
    if (!built.success) throw new AggregateError(built.logs, 'the scripts do not build');
    for (const file of built.outputs) {
      const published = `${FOLDER}/${basename(file.path)}`;
      this.names.set(file.kind === 'entry-point' ? `${basename(file.path).split('.')[0]}.js` : published, published);
    }
  }
}
