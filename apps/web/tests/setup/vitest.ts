import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterAll, afterEach, beforeAll } from "vitest";
import { server } from "../support/server.ts";

configure({ asyncUtilTimeout: 3000 });

beforeAll(() => {
  if (typeof window !== "undefined" && !window.matchMedia) {
    Object.defineProperty(window, "matchMedia", {
      writable: true,
      value: (query: string) => ({
        matches: false,
        media: query,
        onchange: null,
        addListener: () => {},
        removeListener: () => {},
        addEventListener: () => {},
        removeEventListener: () => {},
        dispatchEvent: () => false,
      }),
    });
  }
  if (typeof window !== "undefined") {
    // jsdom lacks the pointer and layout APIs that Radix popper layers use.
    const proto = window.HTMLElement.prototype;
    proto.hasPointerCapture ??= () => false;
    proto.setPointerCapture ??= () => {};
    proto.releasePointerCapture ??= () => {};
    proto.scrollIntoView ??= () => {};
    window.ResizeObserver ??= class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  }
  server.listen({ onUnhandledFrame: "error" });
});
afterEach(() => {
  cleanup();
  if (typeof window !== "undefined") window.sessionStorage.clear();
  server.resetHandlers();
});
afterAll(() => server.close());
