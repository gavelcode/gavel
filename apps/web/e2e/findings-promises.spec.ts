import type { APIRequestContext, Page } from "@playwright/test";
import { test, expect } from "./fixtures";
import {
  adminContext,
  breakApi,
  coverageOf,
  createGavelspace,
  createProject,
  finding,
  get,
  hex,
  hoursAgo,
  post,
  problem,
  recordRun,
  removeGavelspace,
  signInAsAdmin,
  unique,
  type RunOptions,
} from "./support";

const FILES = [
  { path: "src/a.go", content: "line1\nline2\nline3\nline4\nline5\n" },
  { path: "app/go.mod", content: "module x\n" },
];

async function recordRunWithSource(admin: APIRequestContext, projectId: string, options: RunOptions, files = FILES) {
  const id = await recordRun(admin, projectId, { ...options, open: true });
  await post(admin, `/casefiles/${id}/source`, { files }, [204]);
  await post(admin, `/casefiles/${id}/finalize`, { tests: "passed" });
  return id;
}

const SCENE_SPACE = unique("fnd-scene");
const WITH_COVERAGE = unique("fnd-covered");
const WITHOUT_COVERAGE = unique("fnd-uncovered");
const ids: Record<string, string> = {};
const MIXED_SPACE = unique("fnd-mixed");
const BLIND_SPACE = unique("fnd-blind");
const NEVER_SPACE = unique("fnd-never");
const CLEAN_SPACE = unique("fnd-clean");
const mixed = { measured: unique("fnd-m"), blind: unique("fnd-b"), blindToo: unique("fnd-b2"), never: unique("fnd-n") };
const alone = { blind: unique("fnd-alone-blind"), never: unique("fnd-alone-never"), clean: unique("fnd-alone-clean") };

const lineOf = (key: string, n: number) => `Error return value of tx.Commit is not checked (${key} ${n})`;

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const covered = await createProject(admin, WITH_COVERAGE);
  const uncovered = await createProject(admin, WITHOUT_COVERAGE);
  await createGavelspace(admin, SCENE_SPACE, [WITH_COVERAGE, WITHOUT_COVERAGE]);
  ids.covered = await recordRunWithSource(admin, covered, {
    sha: hex(41001),
    at: hoursAgo(3),
    findings: [
      finding(WITH_COVERAGE, 1, { file_path: "src/a.go", line: 3 }),
      finding(WITH_COVERAGE, 2, { file_path: "app/go.mod", line: 0 }),
      finding(WITH_COVERAGE, 3, { file_path: "src/missing.go", line: 2 }),
    ],
    coverage: {
      total_lines: 10,
      covered_lines: 5,
      by_file: [{ file_path: "src/a.go", covered_lines: [1, 2], uncovered_lines: [3, 4] }],
    },
  });
  ids.uncovered = await recordRunWithSource(admin, uncovered, {
    sha: hex(41002),
    at: hoursAgo(2),
    findings: [finding(WITHOUT_COVERAGE, 1, { file_path: "src/a.go", line: 3 })],
  });

  const blindRun = async (key: string, sha: number) =>
    recordRun(admin, await createProject(admin, key), { sha: hex(sha), at: hoursAgo(3), coverage: coverageOf(90, 100), failures: null });
  const measured = await createProject(admin, mixed.measured);
  await recordRun(admin, measured, {
    sha: hex(41010),
    at: hoursAgo(3),
    coverage: coverageOf(90, 100),
    findings: [finding(mixed.measured, 1), finding(mixed.measured, 2, { severity: "warning" })],
  });
  await blindRun(mixed.blind, 41011);
  await blindRun(mixed.blindToo, 41012);
  await createProject(admin, mixed.never);
  await createGavelspace(admin, MIXED_SPACE, [mixed.measured, mixed.blind, mixed.blindToo, mixed.never]);

  await blindRun(alone.blind, 41013);
  await createGavelspace(admin, BLIND_SPACE, [alone.blind]);
  await createProject(admin, alone.never);
  await createGavelspace(admin, NEVER_SPACE, [alone.never]);
  const clean = await createProject(admin, alone.clean);
  await recordRun(admin, clean, { sha: hex(41014), at: hoursAgo(3), coverage: coverageOf(90, 100), findings: [] });
  await createGavelspace(admin, CLEAN_SPACE, [alone.clean]);
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  for (const space of [SCENE_SPACE, MIXED_SPACE, BLIND_SPACE, NEVER_SPACE, CLEAN_SPACE]) await removeGavelspace(playwright, baseURL, space);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

const findingUrl = (space: string, key: string, n: number) => `/gavelspaces/${space}/findings/fp-${key}-${n}?project=${key}`;

async function gutters(page: Page) {
  await expect(page.getByTestId("code-viewer")).toBeVisible();
  return page.getByTestId("coverage-gutter").evaluateAll((all) => all.map((gutter) => gutter.getAttribute("data-coverage")));
}

test("findings-21 each finding says its project", async ({ page }) => {
  await page.goto(`/gavelspaces/${SCENE_SPACE}/findings`);

  await expect(page.getByTestId("finding-count")).toHaveText("4 findings");
  for (const [key, n] of [
    [WITH_COVERAGE, 1],
    [WITH_COVERAGE, 3],
    [WITHOUT_COVERAGE, 1],
  ] as const) {
    const row = page.getByRole("link", { name: lineOf(key, n) });
    await expect(row).toHaveCount(1);
    await expect(row).toContainText(key);
    await expect(row).not.toContainText(key === WITH_COVERAGE ? WITHOUT_COVERAGE : WITH_COVERAGE);
  }
});

test("findings-30 a finding without a line is shown with its path only", async ({ page }) => {
  await page.goto(`/gavelspaces/${SCENE_SPACE}/findings`);
  const withLine = page.getByRole("link", { name: lineOf(WITH_COVERAGE, 1) });
  const withoutLine = page.getByRole("link", { name: lineOf(WITH_COVERAGE, 2) });
  await expect(withLine).toContainText("src/a.go:3");

  await expect(withoutLine).toContainText("app/go.mod");
  await expect(withoutLine).not.toContainText("app/go.mod:0");
  await expect(withoutLine).not.toContainText(":0");

  await page.goto(findingUrl(SCENE_SPACE, WITH_COVERAGE, 1));
  await expect(page.getByText("src/a.go · line 3")).toBeVisible();

  await page.goto(findingUrl(SCENE_SPACE, WITH_COVERAGE, 2));
  await expect(page.getByRole("heading", { name: lineOf(WITH_COVERAGE, 2) })).toBeVisible();
  await expect(page.getByText("app/go.mod", { exact: true }).first()).toBeVisible();
  await expect(page.getByText(/app\/go\.mod · line/)).toHaveCount(0);
  await expect(page.getByText(/line 0|:0/)).toHaveCount(0);
});

test("findings-24 when the run did not keep the file, the page says there is no code to show", async ({ page }) => {
  await page.goto(findingUrl(SCENE_SPACE, WITH_COVERAGE, 1));
  await expect(page.getByTestId("code-line")).toHaveCount(6);

  await page.goto(findingUrl(SCENE_SPACE, WITH_COVERAGE, 3));

  await expect(page.getByRole("heading", { name: lineOf(WITH_COVERAGE, 3) })).toBeVisible();
  await expect(page.getByText("errcheck", { exact: true })).toBeVisible();
  await expect(page.getByText("src/missing.go · line 2")).toBeVisible();
  await expect(page.getByText("Source not available for this run")).toBeVisible();
  await expect(page.getByText("did not store this file")).toBeVisible();
  await expect(page.getByTestId("code-line")).toHaveCount(0);
});

test("findings-25 a file whose coverage was not measured has no line painted as uncovered", async ({ page }) => {
  await page.goto(findingUrl(SCENE_SPACE, WITH_COVERAGE, 1));
  expect(await gutters(page)).toEqual(["covered", "covered", "uncovered", "uncovered", "none", "none"]);

  await page.goto(findingUrl(SCENE_SPACE, WITH_COVERAGE, 2));
  expect(await gutters(page)).toEqual(["none", "none"]);

  await page.goto(findingUrl(SCENE_SPACE, WITHOUT_COVERAGE, 1));
  expect(await gutters(page)).toEqual(["none", "none", "none", "none", "none", "none"]);
});

test("findings-04 when the findings cannot be loaded the page does not say no findings", async ({ page }) => {
  await page.goto(`/gavelspaces/${SCENE_SPACE}/findings`);
  await expect(page.getByTestId("finding-count")).toHaveText("4 findings");

  const breakage = await breakApi(page, /^\/findings/, problem(500, "the findings database is away"));
  await page.goto(`/gavelspaces/${SCENE_SPACE}/findings`);

  const alert = page.getByRole("alert").filter({ hasText: "Could not load the findings." });
  await expect(alert).toBeVisible();
  await expect(alert).toContainText("the findings database is away");
  await expect(page.getByText("No findings", { exact: true })).toHaveCount(0);
  await expect(page.getByText("0 findings")).toHaveCount(0);
  await expect(page.getByTestId("finding-count")).not.toHaveText(/^0 findings$/);

  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByTestId("finding-count")).toHaveText("4 findings");
  await expect(alert).toHaveCount(0);
});

test("findings-05 the filters look among all the findings, not only the ones loaded", async ({ page, playwright, baseURL }) => {
  const key = unique("fnd-filter");
  const space = unique("fnd-filter-space");
  const admin = await adminContext(playwright, baseURL);
  const project = await createProject(admin, key);
  await createGavelspace(admin, space, [key]);
  const all = Array.from({ length: 300 }, (_, i) => finding(key, i + 1, { severity: i === 299 ? "error" : "warning" }));
  await recordRun(admin, project, { sha: hex(41010), at: hoursAgo(1), findings: all });
  await admin.dispose();
  try {
    const theError = page.getByRole("link", { name: lineOf(key, 300) });
    await page.goto(`/gavelspaces/${space}/findings`);
    await expect(page.getByRole("link", { name: lineOf(key, 1) })).toBeVisible();
    await expect(theError).toHaveCount(0);
    await expect(page.getByRole("button", { name: /load more/i })).toBeVisible();

    await page.getByRole("button", { name: "error", exact: true }).click();

    await expect(theError).toBeVisible();
    await expect(page.getByRole("link", { name: lineOf(key, 1) })).toHaveCount(0);
    await expect(page.getByTestId("finding-count")).toHaveText("1 findings");
    await expect(page.getByRole("button", { name: /load more/i })).toHaveCount(0);
  } finally {
    await removeGavelspace(playwright, baseURL, space);
  }
});

test("findings-19 a list longer than one page can be read to the end", async ({ page, playwright, baseURL }) => {
  const key = unique("fnd-long");
  const space = unique("fnd-long-space");
  const admin = await adminContext(playwright, baseURL);
  const project = await createProject(admin, key);
  await createGavelspace(admin, space, [key]);
  await recordRun(admin, project, { sha: hex(41011), at: hoursAgo(1), findings: Array.from({ length: 120 }, (_, i) => finding(key, i + 1)) });
  await admin.dispose();
  try {
    await page.goto(`/gavelspaces/${space}/findings`);
    const links = page.locator('main a[href*="/findings/fp-"]');
    await expect(links).toHaveCount(50);
    await expect(page.getByText("Showing the first 50")).toBeVisible();
    const more = page.getByRole("button", { name: /load more/i });

    let presses = 0;
    while ((await more.count()) > 0) {
      const before = await links.count();
      await more.click();
      await expect(links).not.toHaveCount(before);
      presses++;
      expect(presses).toBeLessThan(10);
    }

    expect(presses).toBe(2);
    await expect(links).toHaveCount(120);
    const hrefs = await links.evaluateAll((all) => all.map((link) => link.getAttribute("href")));
    expect(new Set(hrefs).size).toBe(120);
    await expect(page.getByTestId("finding-count")).toHaveText("120 findings");
    await expect(page.getByText(/Showing the first/)).toHaveCount(0);
  } finally {
    await removeGavelspace(playwright, baseURL, space);
  }
});

test("findings-23 a finding opens with a link that still works after the next run that has it", async ({ page, playwright, baseURL }) => {
  const key = unique("fnd-link");
  const space = unique("fnd-link-space");
  const admin = await adminContext(playwright, baseURL);
  const project = await createProject(admin, key);
  await createGavelspace(admin, space, [key]);
  const first = finding(key, 1, { line: 7 });
  await recordRun(admin, project, { sha: hex(41012), at: hoursAgo(3), findings: [first] });
  try {
    await page.goto(`/gavelspaces/${space}/findings`);
    await page.getByRole("link", { name: lineOf(key, 1) }).click();
    await expect(page.getByText(`${first.file_path} · line 7`)).toBeVisible();
    const link = page.url();

    await recordRun(admin, project, { sha: hex(41013), at: hoursAgo(1), findings: [{ ...first, line: 21 }] });
    await page.goto(link);

    await expect(page).toHaveURL(link);
    await expect(page.getByRole("heading", { name: lineOf(key, 1) })).toBeVisible();
    await expect(page.getByText(`${first.file_path} · line 21`)).toBeVisible();
    await expect(page.getByText("Finding not found")).toHaveCount(0);
  } finally {
    await admin.dispose();
    await removeGavelspace(playwright, baseURL, space);
  }
});

test("findings-11 the code shown with a finding is the one its run looked at", async ({ page, playwright, baseURL }) => {
  const key = unique("fnd-code");
  const space = unique("fnd-code-space");
  const admin = await adminContext(playwright, baseURL);
  const project = await createProject(admin, key);
  await createGavelspace(admin, space, [key]);
  const mine = finding(key, 1, { file_path: "src/changing.go", line: 2 });
  const before = [{ path: "src/changing.go", content: "alpha\nbeta\ngamma\n" }];
  const after = [{ path: "src/changing.go", content: "alpha\nBETA CHANGED\ngamma\nadded\n" }];
  const firstRun = await recordRunWithSource(admin, project, { sha: hex(41014), at: hoursAgo(3), findings: [mine] }, before);
  const secondRun = await recordRunWithSource(admin, project, { sha: hex(41015), at: hoursAgo(1), findings: [mine] }, after);
  try {
    const sourceOf = async (run: string) => (await get(admin, `/casefiles/${run}/source?path=src/changing.go`)).content;
    expect(await sourceOf(firstRun)).toBe(before[0].content);
    expect(await sourceOf(secondRun)).toBe(after[0].content);

    await page.goto(findingUrl(space, key, 1));

    await expect(page.getByTestId("code-line-text")).toHaveText(["alpha", "BETA CHANGED", "gamma", "added", ""]);
  } finally {
    await admin.dispose();
    await removeGavelspace(playwright, baseURL, space);
  }
});

test("findings-12 a finding of a run that was not compared says not compared and never new", async ({ page, playwright, baseURL }) => {
  const key = unique("fnd-abs");
  const admin = await adminContext(playwright, baseURL);
  const project = await createProject(admin, key);
  const compared = await recordRun(admin, project, { sha: hex(41016), at: hoursAgo(3), findings: [finding(key, 1)] });
  const absolute = await recordRun(admin, project, { sha: hex(41017), at: hoursAgo(2), absolute: true, findings: [finding(key, 2)] });
  await admin.dispose();
  const statusOf = (row: ReturnType<Page["locator"]>) => row.locator("td").first();

  await page.goto(`/casefiles/${compared}`);
  await expect(statusOf(page.locator("tbody tr").filter({ hasText: lineOf(key, 1) }))).toHaveText("new");

  await page.goto(`/casefiles/${absolute}`);
  const row = page.locator("tbody tr").filter({ hasText: lineOf(key, 2) });
  await expect(row).toHaveCount(1);
  await expect(statusOf(row)).toHaveText("not compared");
  await expect(page.locator("tbody").getByText("new", { exact: true })).toHaveCount(0);
});

const unseen = (page: Page) => page.getByTestId("findings-unseen");

test("findings-03 a gavelspace whose last run looked for no findings says that they were not measured, not that there are none", async ({ page }) => {
  await page.goto(`/gavelspaces/${BLIND_SPACE}/findings`);
  await expect(page.getByText("Findings not measured").first()).toBeVisible();
  await expect(unseen(page)).toContainText(`1 project not measured: ${alone.blind}`);
  for (const said of ["No findings", "0 findings", "No finding matches this filter"]) {
    await expect(page.getByText(said, { exact: true })).toHaveCount(0);
  }
  await expect(page.getByTestId("finding-count")).not.toContainText(/\b0\b/);

  await page.goto(`/gavelspaces/${CLEAN_SPACE}/findings`);
  await expect(page.getByText("No findings", { exact: true })).toBeVisible();
  await expect(unseen(page)).toHaveCount(0);
  await expect(page.getByText("not measured")).toHaveCount(0);
});

test("findings-03 with several projects it names the ones not measured next to the count and the list, and the one never analysed apart", async ({ page }) => {
  await page.goto(`/gavelspaces/${MIXED_SPACE}/findings`);
  await expect(page.getByText(finding(mixed.measured, 1).message).first()).toBeVisible();
  await expect(page.getByTestId("finding-count")).toContainText("2 findings");
  const note = unseen(page);
  await expect(note).toContainText(`2 projects not measured: ${[mixed.blind, mixed.blindToo].sort().join(", ")}`);
  await expect(note).toContainText(`1 project not analysed yet: ${mixed.never}`);
  await expect(note).not.toContainText(mixed.measured);
  await expect(note).not.toContainText(`not measured: ${mixed.never}`);
  await expect(page.getByTestId("finding-count")).toContainText("not measured");
});

test("findings-03 a filter that matches nothing does not hide that some projects were not measured", async ({ page }) => {
  await page.goto(`/gavelspaces/${MIXED_SPACE}/findings?severity=note`);
  await expect(page.getByText("No finding matches this filter")).toBeVisible();
  await expect(unseen(page)).toContainText(`not measured: ${[mixed.blind, mixed.blindToo].sort().join(", ")}`);
  await expect(unseen(page)).toContainText(`not analysed yet: ${mixed.never}`);
});

test("findings-03 a gavelspace never analysed does not say that nothing was found nor that it was measured", async ({ page }) => {
  await page.goto(`/gavelspaces/${NEVER_SPACE}/findings`);
  await expect(page.getByText("Not analysed yet", { exact: true })).toBeVisible();
  await expect(unseen(page)).toContainText(`1 project not analysed yet: ${alone.never}`);
  await expect(page.getByText("No findings", { exact: true })).toHaveCount(0);
  await expect(page.getByText("not measured")).toHaveCount(0);
});

test("findings-03 when the figures of the projects cannot be loaded the page says it with Try again, not that all was measured", async ({ page }) => {
  const breakage = await breakApi(page, /^\/projects\?/, problem(500, "database is away"));
  await page.goto(`/gavelspaces/${MIXED_SPACE}/findings`);
  const alert = page.getByRole("alert").filter({ hasText: "Could not load the figures of the projects." });
  await expect(alert.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(page.getByText(finding(mixed.measured, 1).message).first()).toBeVisible();
  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();
  await expect(unseen(page)).toContainText("not measured");
});
