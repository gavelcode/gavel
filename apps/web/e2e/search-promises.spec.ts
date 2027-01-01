import type { Page } from "@playwright/test";
import { test, expect } from "./fixtures";
import { adminContext, breakApi, createProject, finding, hex, hoursAgo, problem, recordRun, signInAsAdmin, unique } from "./support";

const TAG = unique("srch").replace(/-/g, "");
const ALPHA = `${TAG}alpha`;
const API = `${TAG}api`;
const SHARED_RULE = `${TAG}sharedrule`;
const GOMOD_RULE = `${TAG}gomodrule`;
const SEARCH_URL = /\/api\/v1\/search\?/;

const TRIO = `${TAG}trio`;
const TRIO_BRANCH = `feature/${TRIO}`;

const runs: Record<string, string> = {};

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const alpha = await createProject(admin, ALPHA);
  const api = await createProject(admin, API);
  runs.alpha = await recordRun(admin, alpha, {
    sha: hex(31001),
    at: hoursAgo(2),
    findings: [
      finding(ALPHA, 1, { rule_id: SHARED_RULE, message: `shared rule broken in ${ALPHA}`, file_path: "alpha/one.go" }),
      finding(ALPHA, 2, { rule_id: GOMOD_RULE, file_path: "app/go.mod", line: 0 }),
      finding(ALPHA, 3, { rule_id: `${TAG}lined`, file_path: "app/main.go", line: 12 }),
    ],
  });
  runs.api = await recordRun(admin, api, {
    sha: hex(31002),
    at: hoursAgo(1),
    findings: [finding(API, 1, { rule_id: SHARED_RULE, message: `shared rule broken in ${API}`, file_path: "api/two.go" })],
  });
  const trio = await createProject(admin, TRIO);
  runs.trioBranch = await recordRun(admin, trio, { sha: hex(31003), branch: TRIO_BRANCH, at: hoursAgo(3) });
  runs.trioFinding = await recordRun(admin, trio, { sha: hex(31004), at: hoursAgo(1), findings: [finding(TRIO, 1, { rule_id: TRIO })] });
  await admin.dispose();
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

async function openSearch(page: Page) {
  await page.goto("/tokens");
  await page.getByRole("button", { name: /^Search/ }).click();
  const box = page.getByRole("dialog");
  await expect(box).toBeVisible();
  return { box, input: box.locator("input").first() };
}

test("search-04 when the search fails it says it could not search and never No results", async ({ page }) => {
  const { box, input } = await openSearch(page);
  await input.fill(ALPHA);
  await expect(box.getByText(ALPHA).first()).toBeVisible();

  const breakage = await breakApi(page, /^\/search/, problem(500, "something went wrong on our side"));
  await input.fill(API);

  await expect(box.getByText("Could not search, try again.")).toBeVisible();
  await expect(box.getByText(/No results/)).toHaveCount(0);
  expect(breakage.calls()).toBeGreaterThan(0);

  await breakage.fix();
  await input.fill(SHARED_RULE);
  await expect(box.getByText(SHARED_RULE).first()).toBeVisible();
  await expect(box.getByText("Could not search, try again.")).toHaveCount(0);
});

test("search-05 the answer to an older text never replaces the answer to the last one", async ({ page }) => {
  const { box, input } = await openSearch(page);
  const older = `${TAG}a`;
  const last = API;
  let olderAnswer = "";
  let seenOlder!: () => void;
  const olderArrived = new Promise<void>((resolve) => (seenOlder = resolve));
  let release!: () => void;
  const released = new Promise<void>((resolve) => (release = resolve));
  await page.route(SEARCH_URL, async (route) => {
    const asked = new URL(route.request().url()).searchParams.get("q");
    if (asked !== older) return route.continue();
    seenOlder();
    const real = await route.fetch();
    olderAnswer = await real.text();
    await released;
    await route.fulfill({ response: real, body: olderAnswer });
  });

  await input.fill(older);
  await olderArrived;
  await input.fill(last);
  await expect(box.getByText(API).first()).toBeVisible();
  await expect(box.getByText(ALPHA)).toHaveCount(0);

  release();
  await expect.poll(() => olderAnswer).toContain(ALPHA);
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));

  await expect(box.getByText(ALPHA)).toHaveCount(0);
  await expect(box.getByText(API).first()).toBeVisible();
});

test("search-06 when nothing is found it says No results with the text that was searched", async ({ page }) => {
  const { box, input } = await openSearch(page);
  await input.fill(ALPHA);
  await expect(box.getByText(ALPHA).first()).toBeVisible();
  await expect(box.getByText(/No results/)).toHaveCount(0);

  const nothing = `${TAG}nothing-has-this`;
  await input.fill(nothing);

  await expect(box).toHaveText(`No results for “${nothing}”`);
});

test("search-07 while it waits for the answer it says Searching and not No results", async ({ page }) => {
  const { box, input } = await openSearch(page);
  let release!: () => void;
  const released = new Promise<void>((resolve) => (release = resolve));
  let asked = 0;
  await page.route(SEARCH_URL, async (route) => {
    asked++;
    await released;
    await route.continue();
  });

  await input.fill(ALPHA);

  await expect(box.getByText(/Searching/)).toBeVisible();
  await expect.poll(() => asked).toBe(1);
  await expect(box.getByText(/No results/)).toHaveCount(0);
  await expect(box.getByText(ALPHA)).toHaveCount(0);

  release();
  await expect(box.getByText(ALPHA).first()).toBeVisible();
  await expect(box.getByText(/Searching/)).toHaveCount(0);
});

test("search-15 a finding that was found opens in its own project and its own run", async ({ page }) => {
  for (const [key, run] of [
    [API, runs.api],
    [ALPHA, runs.alpha],
  ]) {
    const { box, input } = await openSearch(page);
    await input.fill(SHARED_RULE);
    const result = box.getByText(key, { exact: true });
    await expect(result).toHaveCount(1);
    await expect(box.getByText(SHARED_RULE)).toHaveCount(2);

    await result.click();

    await expect(page).toHaveURL(new RegExp(`/casefiles/${run}$`));
    await expect(page.getByText(`shared rule broken in ${key}`)).toBeVisible();
    const other = key === API ? ALPHA : API;
    await expect(page.getByText(`shared rule broken in ${other}`)).toHaveCount(0);
  }
});

test("search-20 a finding without a line is shown with its path only and one with a line shows it", async ({ page }) => {
  const { box, input } = await openSearch(page);

  await input.fill(`${TAG}lined`);
  await expect(box).toContainText("app/main.go:12");

  await input.fill(GOMOD_RULE);
  await expect(box).toContainText("app/go.mod");
  await expect(box).not.toContainText(/go\.mod:\d/);
});

test("search-08 the results come in groups: projects, then runs, then findings, and the arrow keys follow what is seen", async ({ page }) => {
  const { box, input } = await openSearch(page);

  await input.fill(TRIO);

  const rows = box.locator('[data-testid="search-result"], .uppercase');
  await expect(rows).toHaveCount(6);
  const texts = await rows.allTextContents();
  const headings = ["Projects", "Case Files", "Findings"];
  expect(texts.filter((text) => headings.includes(text)), "the headings, in the order of the line").toEqual(headings);
  expect(texts[0]).toBe("Projects");
  expect(texts[1]).toContain(TRIO);
  expect(texts[2]).toBe("Case Files");
  expect(texts[3]).toContain(TRIO_BRANCH);
  expect(texts[4]).toBe("Findings");
  expect(texts[5]).toContain(TRIO);

  const results = box.getByTestId("search-result");
  const selected = async () => results.evaluateAll((all) => all.map((element) => element.className.includes("bg-primary/10")));
  expect(await selected(), "the first thing seen is the first selected").toEqual([true, false, false]);
  await input.press("ArrowDown");
  expect(await selected(), "one down is the run").toEqual([false, true, false]);
  await input.press("ArrowDown");
  expect(await selected(), "two down is the finding").toEqual([false, false, true]);
  await input.press("ArrowUp");
  await input.press("Enter");
  await expect(page).toHaveURL(new RegExp(`/casefiles/${runs.trioBranch}$`));

  const second = await openSearch(page);
  await second.input.fill(TRIO);
  await expect(second.box.getByTestId("search-result")).toHaveCount(3);
  await second.input.press("ArrowDown");
  await second.input.press("ArrowDown");
  await second.input.press("Enter");
  await expect(page).toHaveURL(new RegExp(`/casefiles/${runs.trioFinding}$`));

  const third = await openSearch(page);
  await third.input.fill(TRIO);
  await expect(third.box.getByTestId("search-result")).toHaveCount(3);
  await third.input.press("Enter");
  await expect(page).toHaveURL(new RegExp(`/projects/${TRIO}$`));
});
