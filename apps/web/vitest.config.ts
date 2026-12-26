import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import path from "path";

const bazelReport = process.env.COVERAGE_OUTPUT_FILE;

export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.tsx", "src/**/*.test.ts"],
    coverage: {
      provider: "v8",
      ...(bazelReport && {
        enabled: true,
        clean: false,
        reporter: [["lcovonly", { file: path.basename(bazelReport) }]],
        reportsDirectory: path.dirname(bazelReport),
      }),
      include: ["src/**/*.{ts,tsx}"],
      exclude: [
        "src/**/*.test.{ts,tsx}",
        "src/test/**",
        "src/shared/api/v1.gen.ts",
        "src/main.tsx",
      ],
    },
  },
  resolve: {
    preserveSymlinks: true,
    alias: {
      "@": path.resolve(process.cwd(), "src"),
    },
  },
});
