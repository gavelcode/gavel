import { test, expect } from "./fixtures";
import {
  adminContext,
  removeGavelspace,
  consoleErrors,
  coverageOf,
  createGavelspace,
  createPleading,
  createProject,
  finding,
  hex,
  hoursAgo,
  recordRun,
  signInAsAdmin,
  unique,
} from "./support";

const SPACE = unique("links-space");
const KEY = unique("links-api");
const SAMPLES_PER_ROUTE = 2;

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const projectId = await createProject(admin, KEY);
  await createGavelspace(admin, SPACE, [KEY]);
  await recordRun(admin, projectId, {
    sha: hex(9201),
    at: hoursAgo(5),
    findings: [finding(KEY, 1, { severity: "warning" })],
    coverage: coverageOf(90, 100),
  });
  await recordRun(admin, projectId, {
    sha: hex(9202),
    at: hoursAgo(3),
    findings: [finding(KEY, 1, { severity: "warning" }), finding(KEY, 2)],
    coverage: coverageOf(85, 100),
  });
  await recordRun(admin, projectId, {
    sha: hex(9203),
    branch: "feature/links",
    at: hoursAgo(1),
    findings: [finding(KEY, 3)],
    coverage: coverageOf(95, 100),
  });
  await createPleading(admin, KEY, 7, "Follow every link", hex(9203), "feature/links");
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  await removeGavelspace(playwright, baseURL, SPACE);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

const COLLECTIONS = new Set(["projects", "casefiles", "gavelspaces", "findings", "pr-checks", "diff"]);

function routeOf(pathname: string): string {
  const parts = pathname.split("/");
  return parts.map((part, index) => (COLLECTIONS.has(parts[index - 1] ?? "") ? ":x" : part)).join("/");
}

const NOT_THERE = /Page not found|Gavelspace not found|Project not found|Finding not found|no longer there|does not exist|Could not load/;

interface Step {
  href: string;
  own: boolean;
}

test("every internal link of every page leads somewhere", async ({ page }) => {
  test.setTimeout(120_000);
  const errors = consoleErrors(page);
  const provoked = (message: string) =>
    message.includes("Failed to load resource") && message.includes("404") && /\/casefiles\/[^/]+\/source\?path=/.test(message);
  const queue: Step[] = [{ href: "/", own: true }];
  const queued = new Set(["/"]);
  const perRoute = new Map<string, number>();
  const visited: string[] = [];
  const dead: string[] = [];
  const enqueue = (href: string, own: boolean) => {
    if (queued.has(href)) return;
    queued.add(href);
    queue.push({ href, own: own || href.includes(SPACE) || href.includes(KEY) });
  };

  while (queue.length > 0) {
    const index = Math.max(0, queue.findIndex((step) => step.own));
    const [{ href: target, own }] = queue.splice(index, 1);
    const route = routeOf(new URL(target, "http://gavel.invalid").pathname);
    const count = perRoute.get(route) ?? 0;
    if (count >= SAMPLES_PER_ROUTE) continue;
    perRoute.set(route, count + 1);

    await page.goto(target);
    await expect(page.locator("main")).toBeVisible();
    await page.waitForLoadState("networkidle");
    visited.push(target);

    const text = await page.locator("main").innerText();
    if (NOT_THERE.test(text)) dead.push(`${target}: ${text.match(NOT_THERE)![0]}`);

    const hrefs = await page
      .locator("a[href^='/']:not([href^='//'])")
      .evaluateAll((anchors) => anchors.map((anchor) => anchor.getAttribute("href")!));
    for (const href of hrefs) enqueue(href, own && !href.startsWith("/gavelspaces/"));

    const cards = page.locator("main [role='link']:not(a)");
    for (let card = 0; card < (await cards.count()); card++) {
      const label = await cards.nth(card).innerText();
      await cards.nth(card).click();
      await page.waitForLoadState("networkidle");
      enqueue(`${new URL(page.url()).pathname}`, label.includes(SPACE));
      await page.goBack();
      await expect(page.locator("main")).toBeVisible();
      await page.waitForLoadState("networkidle");
    }
  }

  const expected = [
    "/",
    "/gavelspaces",
    "/gavelspaces/:x",
    "/gavelspaces/:x/findings",
    "/gavelspaces/:x/pr-checks",
    "/gavelspaces/:x/case-files",
    "/gavelspaces/:x/projects",
    "/casefiles/:x",
    "/projects/:x",
    "/pr-checks/:x",
    "/tokens",
    "/admin/users",
    "/profile",
  ];
  expect(dead).toEqual([]);
  expect(errors.filter((message) => !provoked(message))).toEqual([]);
  expect(expected.filter((route) => !perRoute.has(route)), `reached: ${[...perRoute.keys()].join(" ")}`).toEqual([]);
});
