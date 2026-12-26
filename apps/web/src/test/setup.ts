import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterEach, vi } from "vitest";

const SLOW_MACHINE_TEST_MS = 60_000;
const SLOW_MACHINE_WAIT_MS = 10_000;

vi.setConfig({ testTimeout: SLOW_MACHINE_TEST_MS, hookTimeout: SLOW_MACHINE_TEST_MS });
configure({ asyncUtilTimeout: SLOW_MACHINE_WAIT_MS });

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

afterEach(() => {
  cleanup();
});
