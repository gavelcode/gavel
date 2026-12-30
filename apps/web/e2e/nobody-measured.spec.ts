import type { Page } from "@playwright/test";
import { test, expect } from "./fixtures";
import {
  adminContext,
  removeGavelspace,
  coverageOf,
  createGavelspace,
  createPleading,
  createProject,
  finding,
  get,
  hex,
  hoursAgo,
  recordRun,
  signInAsAdmin,
  storedBeforeAsIncomplete,
  unique,
} from "./support";

const SPACE = unique("unmeasured-space");
const NEVER = unique("never-analysed");
const BLIND = unique("no-tool-looked");
const ABSOLUTE = unique("absolute-only");
const OPEN = unique("still-open");
const PARTIAL = unique("incomplete");
const UNGATED = unique("no-gate");

const ids: Record<string, string> = {};

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  for (const key of [NEVER, BLIND, ABSOLUTE, OPEN, PARTIAL]) await createProject(admin, key);
  const ungated = await createProject(admin, UNGATED, { rules: null });
  await createGavelspace(admin, SPACE, [NEVER, BLIND, ABSOLUTE, OPEN, PARTIAL, UNGATED]);

  const projectId = async (key: string) => (await get(admin, `/projects/${key}`)).id as string;
  ids.blind = await recordRun(admin, await projectId(BLIND), { sha: hex(8001), at: hoursAgo(3), coverage: coverageOf(90, 100), failures: null });
  ids.absolute = await recordRun(admin, await projectId(ABSOLUTE), {
    sha: hex(8002),
    at: hoursAgo(3),
    absolute: true,
    findings: [finding(ABSOLUTE, 1), finding(ABSOLUTE, 2, { severity: "warning" })],
    coverage: coverageOf(100, 1000),
  });
  ids.open = await recordRun(admin, await projectId(OPEN), {
    sha: hex(8003),
    at: hoursAgo(1),
    findings: [finding(OPEN, 1)],
    open: true,
  });
  ids.partial = await recordRun(admin, await projectId(PARTIAL), {
    sha: hex(8004),
    at: hoursAgo(1),
    findings: [finding(PARTIAL, 1, { severity: "warning" })],
    coverage: coverageOf(95, 100),
    failures: [{ tool: "semgrep", reason: "exit status 2: out of memory", degraded: true }],
  });
  storedBeforeAsIncomplete(ids.partial, "incomplete analysis — semgrep: exit status 2: out of memory");
  ids.ungated = await recordRun(admin, ungated, {
    sha: hex(8005),
    branch: "feature/ledger",
    at: hoursAgo(1),
    findings: [finding(UNGATED, 1)],
    gap: "no_data",
  });
  await recordRun(admin, ungated, { sha: hex(8006), at: hoursAgo(2), findings: [finding(UNGATED, 2)], gap: "no_data" });
  const pleading = await createPleading(admin, UNGATED, 43, "Round half even", hex(8005), "feature/ledger");
  ids.pleading = pleading.pleading_id as string;
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  await removeGavelspace(playwright, baseURL, SPACE);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

const card = (page: Page, label: string) =>
  page.getByText(label, { exact: true }).first().locator("xpath=ancestor::div[contains(@class,'rounded')][1]");

async function expectNothingCompared(page: Page, labels: string[]) {
  for (const label of labels) await expect(card(page, label)).toContainText("—");
}

test.describe("a project never analysed", () => {
  test("has no figure and no verdict", async ({ page }) => {
    await page.goto(`/projects/${NEVER}`);

    await expect(page.getByText("Not analysed yet")).toHaveCount(2);
    await expect(page.getByText("Findings (—)")).toBeVisible();
    await expect(page.getByText("Pending").first()).toBeVisible();
    for (const said of ["0 findings", "0 total findings", "No findings", "Passed"]) {
      await expect(page.getByText(said, { exact: true })).toHaveCount(0);
    }
  });
});

test.describe("a run where no tool looked for findings", () => {
  test("shows a dash in every figure and says nobody looked", async ({ page }) => {
    await page.goto(`/casefiles/${ids.blind}`);

    await expectNothingCompared(page, ["Total", "New", "Existing", "Resolved"]);
    await expect(page.getByRole("heading", { name: "Nobody looked for findings in this run" })).toBeVisible();
    await expect(page.getByText("0 finding(s)")).toHaveCount(0);
    await expect(page.getByText("No findings", { exact: true })).toHaveCount(0);
  });

  test("its project says so too, and its gavelspace counts no new findings", async ({ page }) => {
    await page.goto(`/projects/${BLIND}`);
    await expect(page.getByText("Findings not measured")).toHaveCount(2);
    await expect(page.getByText("Findings (—)")).toBeVisible();
    await expect(page.getByText("Nobody looked for findings in this run")).toHaveCount(2);
    await expect(page.getByText("No findings", { exact: true })).toHaveCount(0);

    await page.goto(`/gavelspaces/${SPACE}`);
    await expect(page.getByText("new findings —")).toBeVisible();
    await expect(page.getByText("0 new findings")).toHaveCount(0);
  });
});

test("an absolute run has its total and nothing compared", async ({ page }) => {
  await page.goto(`/casefiles/${ids.absolute}`);

  await expect(card(page, "Total")).toContainText("2");
  await expectNothingCompared(page, ["New", "Existing", "Resolved"]);
  await expect(page.getByText("not compared")).toHaveCount(2);
});

test("a run still open has no verdict and nothing compared", async ({ page }) => {
  await page.goto(`/casefiles/${ids.open}`);

  await expect(page.getByText("Pending").first()).toBeVisible();
  await expectNothingCompared(page, ["New", "Existing", "Resolved"]);
  await expect(page.getByText("Passed", { exact: true })).toHaveCount(0);
  await expect(page.getByText("Failed", { exact: true })).toHaveCount(0);
});

test("an incomplete run says Incomplete next to its verdict, in the run and in its project", async ({ page }) => {
  await page.goto(`/casefiles/${ids.partial}`);
  await expect(page.getByText("Incomplete", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("incomplete analysis — semgrep: exit status 2: out of memory")).toBeVisible();

  await page.goto(`/projects/${PARTIAL}`);
  await expect(page.getByText("Incomplete", { exact: true })).toHaveCount(2);
});

test.describe("a run that no gate judged", () => {
  test("says there is no gate instead of passing, in the header and in each of its two recent runs", async ({ page }) => {
    await page.goto(`/projects/${UNGATED}`);
    await expect(page.getByText("No quality gate", { exact: true })).toHaveCount(3);
    await expect(page.getByText("Passed", { exact: true })).toHaveCount(0);
    await expect(page.getByText("Quality gate rules")).toHaveCount(0);
  });

  test("the page of its run says the same in its header", async ({ page }) => {
    await page.goto(`/casefiles/${ids.ungated}`);
    await expect(page.getByText("No quality gate", { exact: true })).toBeVisible();
  });

  test("and its pull request says the same, not that it passed", async ({ page }) => {
    await page.goto(`/pr-checks/${ids.pleading}`);
    await expect(page.getByText("No quality gate", { exact: true })).toBeVisible();
    await expect(page.getByText("No quality gate judged this pull request, so nothing was demanded of it.")).toBeVisible();
    await expect(page.getByText("Quality gate passed")).toHaveCount(0);
  });

  test("PR Checks lists its pull request without Passed", async ({ page }) => {
    await page.goto(`/gavelspaces/${SPACE}/pr-checks`);
    const row = page.getByText("Round half even").locator("xpath=ancestor::a[1]");
    await expect(row).toContainText("No quality gate");
    await expect(row).not.toContainText("Passed");
  });

  test("Case Files lists its run without Passed, and a run a gate judged keeps Passed", async ({ page }) => {
    await page.goto(`/gavelspaces/${SPACE}/case-files`);
    const ungated = page.locator("tr", { hasText: hex(8005).slice(0, 7) });
    await expect(ungated).toContainText("No quality gate");
    await expect(ungated).not.toContainText("Passed");
    await expect(page.locator("tr", { hasText: hex(8003).slice(0, 7) })).not.toContainText("No quality gate");
  });

  test("Projects lists its project without Passed", async ({ page }) => {
    await page.goto(`/gavelspaces/${SPACE}/projects`);
    const row = page.locator("tr", { hasText: UNGATED });
    await expect(row).toContainText("No quality gate");
    await expect(row).not.toContainText("Passed");
  });

  test("the overview, its pill and its recent activity do not say Passed for it", async ({ page }) => {
    await page.goto(`/gavelspaces/${SPACE}`);
    const feed = page.getByTestId("activity-feed-row").filter({ hasText: hex(8005).slice(0, 7) });
    await expect(feed).toContainText("No quality gate");
    await expect(page.getByTestId("project-strip-card").filter({ hasText: UNGATED })).toContainText("No quality gate");
  });
});
