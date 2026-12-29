import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { projectPath } from "@/entities/project/path";
import { findingPath } from "@/entities/finding/path";

const SRC = resolve(__dirname, "..");

function sourcesUnder(dir: string): string[] {
  return readdirSync(dir).flatMap((entry) => {
    const path = join(dir, entry);
    if (statSync(path).isDirectory()) return sourcesUnder(path);
    const isSource = path.endsWith(".tsx") || path.endsWith(".ts");
    const isTest = /\.test\.tsx?$/.test(path) || path.includes("/test/");
    const isGenerated = path.endsWith(".gen.ts");
    return isSource && !isTest && !isGenerated && !path.includes("design-system") ? [path] : [];
  });
}

function routePatterns(): RegExp[] {
  const router = readFileSync(join(SRC, "app", "router.tsx"), "utf-8");
  const patterns: string[] = [];
  for (const match of router.matchAll(/<Route\s+(?:path="([^"]*)"|index)/g)) {
    const path = match[1];
    if (path === undefined) patterns.push("/gavelspaces/:name");
    else if (path.startsWith("/")) patterns.push(path);
    else patterns.push(`/gavelspaces/:name/${path}`);
  }
  return patterns.map((pattern) => {
    const source = pattern
      .replace(/[.+?^$()|[\]\\]/g, "\\$&")
      .replace(/\*/g, ".*")
      .replace(/:[A-Za-z]+/g, "[^/]+");
    return new RegExp(`^${source}$`);
  });
}

function pathsLinkedFrom(file: string): string[] {
  const code = readFileSync(file, "utf-8");
  const targets: string[] = [];
  const literal = /\b(?:to|navigate\()\s*=?\s*\{?\s*(?:"(\/[^"]*)"|`(\/[^`]*)`)/g;
  for (const match of code.matchAll(literal)) {
    targets.push((match[1] ?? match[2]).replace(/\$\{[^}]*\}/g, "x"));
  }
  return targets;
}

function withoutQuery(path: string): string {
  return path.split(/[?#]/)[0];
}

describe("every link of the code leads to a page that exists", () => {
  const patterns = routePatterns();
  const exists = (path: string) => patterns.some((pattern) => pattern.test(withoutQuery(path)));

  it("knows the routes of the router", () => {
    expect(exists("/gavelspaces/shop/findings/fp")).toBe(true);
    expect(exists("/casefiles/cf-1")).toBe(true);
    expect(exists("/casefiles")).toBe(false);
  });

  for (const file of sourcesUnder(SRC)) {
    const targets = pathsLinkedFrom(file);
    if (targets.length === 0) continue;
    it(`${file.slice(SRC.length + 1)}`, () => {
      for (const target of targets) {
        expect(exists(target), `${target} has no route`).toBe(true);
      }
    });
  }

  it("the links built by helpers", () => {
    expect(exists(projectPath("//services/payment/..."))).toBe(true);
    expect(exists(findingPath("shop", { fingerprint: "fp", projectKey: "core" }))).toBe(true);
  });
});
