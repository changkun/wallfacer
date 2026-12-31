import { createApp } from 'vue';
import { createPinia } from 'pinia';
import { createHead } from '@unhead/vue/client';
import { createRouter, type RouterHistory } from 'vue-router';
import { convertKept } from './convert';
import { rememberRoute } from './shell/home';
import './styles/tokens.css';
import './styles/palettes.css';
import './styles/base.css';
import './styles/motion.css';
import './styles/rail.css';
import './styles/topbar.css';
import './styles/side-list.css';
import './styles/cover.css';
import './styles/dock.css';
import './styles/primitives.css';
import './styles/sheet.css';
import './styles/modal.css';
import './styles/mermaid.css';
import './styles/search.css';
import './styles/prose.css';
import './styles/goes-on.css';
import './styles/markdown-field.css';
import './styles/docs.css';
import './styles/syntax.css';
import './styles/scroll-fade.css';
import './styles/glass.css';
import { vScrollFade } from './lib/scrollFade';
import { ringForKeys } from './ui/focusRing';
import { keepFocus } from './ui/keptFocus';

/** Puts the console on the page. history says where its addresses are kept. */
export async function start(history: RouterHistory) {
  const onServer = window.__WALLFACER__?.server;
  if (!onServer) convertKept();
  const { default: App, routes } = onServer ? await import('./server') : await import('./edge');
  const router = createRouter({ history, routes });
  if (!onServer) router.afterEach(rememberRoute);
  const app = createApp(App).use(createPinia()).use(router).use(createHead()).directive('scrollfade', vScrollFade);
  // Until the first page is loaded the address reads as "/", and the frame would
  // go on from there to the board.
  await router.isReady();
  app.mount('#app');
  keepFocus();
  ringForKeys();
}
