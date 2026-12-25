import { onMounted } from 'vue';

// What fades in when it is scrolled into view.
const REVEALED = '.hero-title, .hero-sub, .section-label, .product-hero-text, .tour-item';

export function useReveal() {
  onMounted(() => {
    if (typeof IntersectionObserver === 'undefined') return;
    const observer = new IntersectionObserver((entries) => {
      for (const { isIntersecting, target } of entries) {
        if (!isIntersecting) continue;
        target.classList.add('revealed');
        observer.unobserve(target);
      }
    }, { threshold: 0.15, rootMargin: '0px 0px -40px 0px' });
    for (const el of document.querySelectorAll(REVEALED)) {
      el.classList.add('reveal');
      observer.observe(el);
    }
  });
}
