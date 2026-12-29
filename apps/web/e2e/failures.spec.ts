import { test, expect } from "./fixtures";
import {
  adminContext,
  removeGavelspace,
  breakApi,
  createGavelspace,
  createProject,
  finding,
  hex,
  hoursAgo,
  problem,
  recordRun,
  signInAsAdmin,
  type Failure,
  unique,
} from "./support";

const SPACE = unique("failing-space");
const KEY = unique("failing-api");
const MISSING = "00000000-0000-4000-8000-000000000000";

let runId = "";

test.beforeAll(async ({ playwright, baseURL }) => {
  const request = await adminContext(playwright, baseURL);
  const projectId = await createProject(request, KEY);
  await createGavelspace(request, SPACE, [KEY]);
  runId = await recordRun(request, projectId, {
    sha: hex(7001),
    at: hoursAgo(2),
    findings: [finding(KEY, 1, { severity: "warning" }), finding(KEY, 2)],
    coverage: { total_lines: 100, covered_lines: 90 },
  });
  await request.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  await removeGavelspace(playwright, baseURL, SPACE);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

const FAILURES: { name: string; failure: Failure; reason: string }[] = [
  { name: "a 500", failure: problem(500, "something went wrong on our side"), reason: "something went wrong on our side" },
  { name: "no connection", failure: "down", reason: "Connection error" },
];

const PAGES: { name: string; path: () => string; matches: RegExp; what: string; content: RegExp }[] = [
  { name: "a gavelspace", path: () => `/gavelspaces/${SPACE}`, matches: new RegExp(`^/gavelspaces/${SPACE}$`), what: "gavelspace", content: new RegExp(KEY) },
  { name: "a project", path: () => `/projects/${KEY}`, matches: new RegExp(`^/projects/${KEY}$`), what: "project", content: /Recent Case Files/ },
  { name: "the runs of a project", path: () => `/projects/${KEY}`, matches: /^\/casefiles/, what: "recent case files", content: /Recent Case Files/ },
  { name: "the findings of a project", path: () => `/projects/${KEY}`, matches: /^\/findings/, what: "findings", content: /tx\.Commit is not checked/ },
  { name: "a run", path: () => `/casefiles/${runId}`, matches: /^\/casefiles\/[0-9a-f-]{36}$/, what: "case file", content: /Findings|Total/ },
  { name: "the findings of a run", path: () => `/casefiles/${runId}`, matches: /^\/findings/, what: "findings", content: /tx\.Commit is not checked/ },
];

for (const { name: failureName, failure, reason } of FAILURES) {
  for (const target of PAGES) {
    test(`${target.name} that fails with ${failureName} says why and recovers with Try again`, async ({ page }) => {
      const breakage = await breakApi(page, target.matches, failure);

      await page.goto(target.path());

      const alert = page.getByRole("alert").filter({ hasText: `Could not load the ${target.what}.` });
      await expect(alert).toBeVisible();
      await expect(alert).toContainText(reason);
      await expect(page.getByText(/not found/i)).toHaveCount(0);

      await breakage.fix();
      await alert.getByRole("button", { name: "Try again" }).click();

      await expect(page.getByText(target.content).first()).toBeVisible();
      await expect(alert).toHaveCount(0);
    });
  }
}

test.describe("not found is said only for a 404", () => {
  test("a gavelspace that does not exist", async ({ page }) => {
    await page.goto("/gavelspaces/nobody-made-this");
    await expect(page.getByText("Gavelspace not found.")).toBeVisible();
    await expect(page.getByText("Could not load")).toHaveCount(0);
  });

  test("a project that does not exist", async ({ page }) => {
    await page.goto("/projects/nobody-made-this");
    await expect(page.getByText("Project not found.")).toBeVisible();
    await expect(page.getByText("Could not load")).toHaveCount(0);
  });

  test("a run that does not exist", async ({ page }) => {
    await page.goto(`/casefiles/${MISSING}`);
    await expect(page.getByText("This run is no longer there.")).toBeVisible();
    await expect(page.getByText("Could not load")).toHaveCount(0);
  });
});

test("a list that could not be refreshed says it is what was loaded earlier", async ({ page }) => {
  const row = page.getByRole("link", { name: `tx.Commit is not checked (${KEY} 1)` });
  await page.goto(`/gavelspaces/${SPACE}/findings`);
  await expect(row).toBeVisible();

  const breakage = await breakApi(page, /^\/findings/, problem(500, "something went wrong on our side"));
  await page.getByRole("link", { name: "Projects", exact: true }).click();
  await page.getByRole("link", { name: "Findings", exact: true }).click();

  const alert = page.getByRole("alert").filter({ hasText: "could not be refreshed" });
  await expect(alert).toContainText("this is what was loaded earlier");
  await expect(row).toBeVisible();

  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();
  await expect(alert).toHaveCount(0);
  await expect(row).toBeVisible();
});
