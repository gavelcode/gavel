import path from "node:path";
import { defineConfig } from "vitest/config";

const bazelReport = process.env.COVERAGE_OUTPUT_FILE;

export default defineConfig({
  test: {
    environment: "jsdom",
    coverage: {
      provider: "v8",
      include: ["src/**/*.{ts,tsx}"],
      ...(bazelReport && {
        enabled: true,
        clean: false,
        reporter: [["lcovonly", { file: path.basename(bazelReport) }]],
        reportsDirectory: path.dirname(bazelReport),
      }),
    },
  },
  esbuild: {
    jsx: "automatic",
  },
});
