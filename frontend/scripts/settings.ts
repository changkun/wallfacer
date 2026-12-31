// The server gives its key only with its own page, and the page of the dev server is another one.
export const settingsOf = (server: string) => ({
  name: 'settings-of-the-server',
  apply: 'serve' as const,
  async transformIndexHtml() {
    const [settings] = /window\.__WALLFACER__=.*?;(?=<\/script>)/.exec(await (await fetch(server)).text()) ?? [];
    if (!settings) throw new Error(`${server} is no Wallfacer.`);
    return [{ tag: 'script', children: settings }];
  },
});
