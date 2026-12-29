// The settings as they are opened by a link to one of their pages, with the questions and the
// messages that they put over the page.
import { useRoute } from 'vue-router';
import { workspaceSettings, type WorkspacePage } from '../src/lib/links';
import SettingsPage from '../src/settings/SettingsPage.vue';
import ConfirmDialog from '../src/ui/ConfirmDialog.vue';
import Toaster from '../src/ui/Toaster.vue';
import { control, show, type stores } from './page';

export const Settings = {
  components: { SettingsPage, ConfirmDialog, Toaster },
  setup: () => ({ route: useRoute() }),
  // Another page takes its place when the person is led away.
  template: '<SettingsPage v-if="route.path === \'/settings\'" /><ConfirmDialog /><Toaster />',
};

/** Opens a page of the settings of a workspace, which need not be the one on screen. */
export function showSettings(pinia: ReturnType<typeof stores>, page: WorkspacePage, of?: string) {
  const { path, query } = workspaceSettings(page, of);
  return show(Settings, { pinia, at: `${path}?${new URLSearchParams(query as Record<string, string>)}` });
}

const list = () => document.querySelector('nav[aria-label="Settings"]')!;
/** The names of the pages in a group of the list, or nothing where there is no such group. */
export const pagesOf = (group: string) => {
  const section = [...list().querySelectorAll('section')].find((s) => s.getAttribute('aria-label') === group);
  return section && [...section.querySelectorAll('a')].map((a) => a.textContent);
};
/** The page that is open: its group in the list, and its name. */
export function openPage() {
  const entry = list().querySelector('[aria-current="page"]');
  return entry && [entry.closest('section')!.getAttribute('aria-label'), entry.textContent];
}
/** Goes to another page of a workspace by the list. */
export const goTo = (group: string, page: string) => {
  const section = [...list().querySelectorAll('section')].find((s) => s.getAttribute('aria-label') === group)!;
  control(page, section).click();
};
