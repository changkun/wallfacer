// The text of a page of the plan is read on where it was left, also after Back.
import { nextTick, onMounted, type Ref } from 'vue';
import { useRoute } from 'vue-router';
import { useKeptScroll } from '../ui/keptScroll';

/** For the text of a page, once it is there: goes to where it was left, or to the heading in the address. */
export function useReadOn(text: Ref<HTMLElement | null>) {
  const route = useRoute();
  const kept = useKeptScroll('planScroll');

  onMounted(async () => {
    const pane = text.value?.closest<HTMLElement>('[data-plan-pane]');
    if (!pane) return;
    await nextTick();
    const heading = kept.before === undefined && route.hash ? document.getElementById(decodeURIComponent(route.hash.slice(1))) : null;
    if (heading && text.value?.contains(heading)) heading.scrollIntoView();
    else pane.scrollTop = kept.before ?? 0;
    kept.follow(pane);
  });
}
