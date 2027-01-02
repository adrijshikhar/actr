import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { MotionGlobalConfig } from 'motion/react';
import { afterEach, vi } from 'vitest';

// Animations off: nothing may need a timer, and a closed dialog leaves the DOM at once.
MotionGlobalConfig.skipAnimations = true;
vi.mock('@animate-ui/react/primitives/radix-ui/dialog', async () => (await import('radix-ui')).Dialog);
// The rolling digits would put 0 to 9 into textContent. The number is a plain text node, so a
// count sits in the same element as the words around it, as the visible text does.
vi.mock('@animate-ui/react/primitives/texts/sliding-number', () => ({
  SlidingNumber: ({ number }: { number: number }) => String(number),
}));

// jsdom has neither; tests that care stub their own.
window.matchMedia ??= (query: string) =>
  ({ matches: false, media: query, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList;
class NoopObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopObserver as unknown as typeof ResizeObserver;
globalThis.IntersectionObserver ??= NoopObserver as unknown as typeof IntersectionObserver;

afterEach(() => {
  cleanup();
  window.history.replaceState(null, '', '/'); // the open page is in the address
});
