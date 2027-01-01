import { execFileSync } from "node:child_process";
import type { Page } from "@playwright/test";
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
  post,
  provisionOrganization,
  recordRun,
  removeGavelspace,
  signInAsAdmin,
  storedBeforeAsIncomplete,
  unique,
  type Body,
} from "./support";

const MISSING = "00000000-0000-4000-8000-000000000000";

const SPACE = unique("runs-space");
const PAIR_SPACE = unique("runs-pair");
const LONG_SPACE = unique("runs-long");
const KEYS = {
  ungated: unique("rn-nogate"),
  open: unique("rn-open"),
  coverageOnly: unique("rn-coverage-only"),
  findingsOnly: unique("rn-findings-only"),
  incomplete: unique("rn-incomplete"),
  absolute: unique("rn-fullscan"),
  replaced: unique("rn-replaced"),
  failing: unique("rn-failing"),
  scoped: unique("rn-scoped"),
  rounding: unique("rn-rounding"),
  passing: unique("rn-passing"),
  pairA: unique("rn-pair-a"),
  pairB: unique("rn-pair-b"),
  long: unique("rn-long"),
  figures: unique("rn-figures"),
};
const SHA = (n: number) => hex(n).slice(0, 7);
const runs: Record<string, string> = {};
const answered: Record<string, Body[]> = {};
const FIGURES_SPACE = unique("runs-figures");

const verdictOfRun = (page: Page) => page.getByRole("link", { name: /^Back to/ }).locator("xpath=following-sibling::span[1]");
const rowOf = (page: Page, sha: string) => page.locator("tr").filter({ hasText: SHA(Number(sha)) });
const card = (page: Page, label: string) =>
  page.getByText(label, { exact: true }).first().locator("xpath=ancestor::div[contains(@class,'rounded')][1]");

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const id: Record<string, string> = {};
  for (const [name, key] of Object.entries(KEYS)) {
    id[name] = await createProject(admin, key, name === "ungated" ? { rules: null } : {});
  }
  await createGavelspace(admin, SPACE, [KEYS.ungated, KEYS.open, KEYS.coverageOnly, KEYS.findingsOnly, KEYS.incomplete, KEYS.absolute, KEYS.replaced, KEYS.failing, KEYS.scoped, KEYS.rounding, KEYS.passing]);
  await createGavelspace(admin, PAIR_SPACE, [KEYS.pairA, KEYS.pairB]);
  await createGavelspace(admin, LONG_SPACE, [KEYS.long]);

  runs.ungated = await recordRun(admin, id.ungated, { sha: hex(2001), findings: [finding(KEYS.ungated, 1)], coverage: coverageOf(10, 100) });
  runs.open = await recordRun(admin, id.open, { sha: hex(2002), findings: [finding(KEYS.open, 1)], open: true });
  runs.coverageOnly = await recordRun(admin, id.coverageOnly, { sha: hex(2003), coverage: coverageOf(90, 100) });
  runs.findingsOnly = await recordRun(admin, id.findingsOnly, { sha: hex(2004), findings: [finding(KEYS.findingsOnly, 1, { severity: "warning" })] });
  runs.measuredZero = await recordRun(admin, id.findingsOnly, { sha: hex(2005), findings: [finding(KEYS.findingsOnly, 2, { severity: "warning" })], coverage: coverageOf(0, 100) });
  runs.incomplete = await recordRun(admin, id.incomplete, {
    sha: hex(2006),
    findings: [finding(KEYS.incomplete, 1, { severity: "warning" })],
    coverage: coverageOf(95, 100),
    failures: [{ tool: "semgrep", reason: "timed out on 3 files", degraded: true }],
  });
  storedBeforeAsIncomplete(runs.incomplete, "incomplete analysis — semgrep: timed out on 3 files");
  runs.normal = await recordRun(admin, id.absolute, { sha: hex(2007), findings: [finding(KEYS.absolute, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  runs.absolute = await recordRun(admin, id.absolute, {
    sha: hex(2008),
    absolute: true,
    findings: [1, 2, 3, 4, 5].map((n) => finding(KEYS.absolute, 10 + n, { severity: "note" })),
    coverage: coverageOf(90, 100),
  });
  runs.replaced = await recordRun(admin, id.replaced, { sha: hex(2009), findings: [finding(KEYS.replaced, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  runs.replacing = await recordRun(admin, id.replaced, { sha: hex(2009), findings: [finding(KEYS.replaced, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  runs.failing = await recordRun(admin, id.failing, { sha: hex(2010), findings: [finding(KEYS.failing, 1, { severity: "warning" })], coverage: coverageOf(50, 100) });
  const scoped = await post(admin, "/casefiles", { project_id: id.scoped, commit_sha: hex(2011), branch: "release/scoped", scope: { pattern: "//app/...", excludes: ["//app/gen/..."] } }, [201]);
  runs.scoped = scoped.case_file_id as string;
  await post(admin, `/casefiles/${runs.scoped}/evidence`, { subtype: "tool_execution", source: "e2e", collected_at: new Date().toISOString(), tool_execution: { failures: [] } });
  await post(admin, `/casefiles/${runs.scoped}/finalize`, { tests: "passed" });
  runs.rounding = await recordRun(admin, id.rounding, { sha: hex(2012), findings: [finding(KEYS.rounding, 1, { severity: "warning" })], coverage: coverageOf(7996, 10000) });
  runs.passing = await recordRun(admin, id.passing, { sha: hex(2013), findings: [finding(KEYS.passing, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  runs.pairA = await recordRun(admin, id.pairA, { sha: hex(2014), findings: [finding(KEYS.pairA, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  runs.pairB = await recordRun(admin, id.pairB, { sha: hex(2015), findings: [finding(KEYS.pairB, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  await createGavelspace(admin, FIGURES_SPACE, [KEYS.figures]);
  const opened = await post(admin, "/casefiles", { project_id: id.figures, commit_sha: hex(2016), branch: "main" }, [201]);
  runs.figures = opened.case_file_id as string;
  const collected = new Date().toISOString();
  await post(admin, `/casefiles/${runs.figures}/evidence`, { subtype: "code_quality", source: "golangci-lint", collected_at: collected, findings: [finding(KEYS.figures, 1, { severity: "warning" })] });
  await post(admin, `/casefiles/${runs.figures}/evidence`, { subtype: "coverage", source: "bazel", collected_at: collected, coverage: coverageOf(812, 1000) });
  await post(admin, `/casefiles/${runs.figures}/evidence`, { subtype: "tool_execution", source: "e2e", collected_at: collected, tool_execution: { failures: [] } });
  answered.figures = ((await post(admin, `/casefiles/${runs.figures}/finalize`, { tests: "passed" })) as { verdict: { rulings: Body[] } }).verdict.rulings;
  for (let n = 0; n < 60; n++) {
    await recordRun(admin, id.long, { sha: hex(3000 + n), at: new Date(Date.UTC(2026, 0, 1, 0, n)).toISOString(), findings: [finding(KEYS.long, n, { severity: "note" })], coverage: coverageOf(90, 100) });
  }
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  for (const name of [SPACE, PAIR_SPACE, LONG_SPACE, FIGURES_SPACE]) await removeGavelspace(playwright, baseURL, name);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

test("runs-01 a run that no gate judged shows No quality gate, never Passed", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/case-files`);
  const judged = rowOf(page, "2013");
  await expect(judged).toContainText("Passed");
  const ungated = rowOf(page, "2001");
  await expect(ungated).toContainText("No quality gate");
  await expect(ungated).not.toContainText("Passed");

  await page.goto(`/projects/${KEYS.ungated}`);
  const recent = page.locator("a").filter({ hasText: SHA(2001) });
  await expect(recent).toContainText("No quality gate");
  await expect(recent).not.toContainText("Passed");

  await page.goto(`/casefiles/${runs.ungated}`);
  await expect(verdictOfRun(page)).toHaveText("No quality gate");
});

test("runs-02 a run that has no verdict yet is not shown as passed", async ({ page, playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  expect(((await get(admin, `/casefiles/${runs.open}`)) as Body).verdict_outcome).toBe("");
  await admin.dispose();

  await page.goto(`/gavelspaces/${SPACE}/case-files`);
  const open = rowOf(page, "2002");
  await expect(open).toContainText("Pending");
  await expect(open).not.toContainText("Passed");
  await expect(open).not.toContainText("Failed");

  await page.goto(`/casefiles/${runs.open}`);
  await expect(verdictOfRun(page)).toHaveText("Pending");
});

test("runs-03 a run where nobody looked for findings does not say 0 findings", async ({ page, playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  expect(((await get(admin, `/casefiles/${runs.coverageOnly}`)) as Body).total_findings).toBeNull();
  await admin.dispose();

  await page.goto(`/gavelspaces/${SPACE}/case-files`);
  await expect(rowOf(page, "2003").locator("td").nth(4)).toHaveText("—");
  await expect(rowOf(page, "2004").locator("td").nth(4)).toContainText("1");

  await page.goto(`/casefiles/${runs.coverageOnly}`);
  await expect(card(page, "Total")).toContainText("—");
  await expect(page.getByRole("heading", { name: "Nobody looked for findings in this run" })).toBeVisible();
  await expect(page.getByText("0 finding(s)")).toHaveCount(0);
  await page.goto(`/casefiles/${runs.findingsOnly}`);
  await expect(card(page, "Total")).toContainText("1");
});

test("runs-04 a run that measured no coverage does not say 0%", async ({ page }) => {
  await page.goto(`/casefiles/${runs.measuredZero}`);
  await expect(page.getByText("0.0% coverage (min 80.0%)")).toBeVisible();

  await page.goto(`/casefiles/${runs.findingsOnly}`);
  await expect(card(page, "Total")).toContainText("1");
  await expect(page.getByText(/\b0(\.0)?% coverage/)).toHaveCount(0);
  await expect(page.getByText("0%", { exact: true })).toHaveCount(0);

  await page.goto(`/gavelspaces/${SPACE}/case-files`);
  await expect(rowOf(page, "2004")).not.toContainText("0%");
});

test("runs-05 a run that passed over an incomplete analysis says that it was incomplete", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/case-files`);
  const incomplete = rowOf(page, "2006");
  await expect(incomplete).toContainText("Passed");
  await expect(incomplete).toContainText("Incomplete");
  await expect(rowOf(page, "2013")).not.toContainText("Incomplete");

  await page.goto(`/casefiles/${runs.incomplete}`);
  await expect(page.getByText("Incomplete", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("incomplete analysis — semgrep: timed out on 3 files")).toBeVisible();
  await expect(verdictOfRun(page)).toContainText("Passed");
  await expect(verdictOfRun(page)).toContainText("Incomplete");
});

test("runs-06 a rule whose evidence was not collected is not shown as passed", async ({ page }) => {
  await page.goto(`/casefiles/${runs.passing}`);
  const rulings = page.getByText("Quality gate rulings").locator("xpath=..");
  await expect(rulings).toContainText(/coverage\s*Passed/);

  await page.route(`**/api/v1/casefiles/${runs.passing}`, async (route) => {
    const response = await route.fetch();
    const body = (await response.json()) as { rulings: { subtype: string; passed: boolean; state: string; detail: string }[] };
    for (const ruling of body.rulings) {
      if (ruling.subtype === "coverage") Object.assign(ruling, { passed: true, state: "not_evaluated", detail: "" });
    }
    await route.fulfill({ response, json: body });
  });
  await page.reload();

  await expect(rulings).toContainText(/coverage\s*Not evaluated/);
  await expect(rulings).not.toContainText(/coverage\s*Passed/);
  await expect(rulings).toContainText(/code_quality\s*Passed/);
});

test("runs-07 an absolute run is marked as absolute in the list and in its page", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/case-files`);
  await expect(rowOf(page, "2008")).toContainText("absolute");
  await expect(rowOf(page, "2007")).not.toContainText("absolute");

  await page.goto(`/casefiles/${runs.absolute}`);
  await expect(page.getByText("absolute", { exact: true })).toBeVisible();
  await page.goto(`/casefiles/${runs.normal}`);
  await expect(card(page, "Total")).toContainText("1");
  await expect(page.getByText("absolute", { exact: true })).toHaveCount(0);
});

test("runs-08 a run that was compared with nothing shows a dash in new, existing and resolved, not 0", async ({ page }) => {
  await page.goto(`/casefiles/${runs.absolute}`);
  await expect(card(page, "Total")).toContainText("5");
  for (const label of ["New", "Existing", "Resolved"]) await expect(card(page, label)).toContainText("—");

  await page.goto(`/casefiles/${runs.normal}`);
  await expect(card(page, "New")).toContainText("1");
  await expect(card(page, "Existing")).toContainText("0");
  await expect(card(page, "Existing")).not.toContainText("—");
});

test("runs-10 the page of a run that is no longer there says so, not 0 findings", async ({ page }) => {
  await page.goto(`/casefiles/${runs.replacing}`);
  await expect(card(page, "Total")).toContainText("1");

  await page.goto(`/casefiles/${runs.replaced}`);

  await expect(page.getByText("This run is no longer there.")).toBeVisible();
  await expect(card(page, "Total")).toHaveCount(0);
  await expect(page.getByText("0 finding(s)")).toHaveCount(0);
});

test("runs-11 a run of another organization answers not found, as one that does not exist", async ({ page, playwright, baseURL }) => {
  const other = await provisionOrganization(playwright, baseURL, "rn11");
  const key = unique("rn11-secret");
  const project = (await post(other, "/projects", { key, name: key, target_pattern: "//..." }, [201])).project_id as string;
  const secret = await recordRun(other, project, { sha: hex(2101), branch: "secret/branch", findings: [finding(key, 1)] });
  expect(((await get(other, `/casefiles/${secret}`)) as Body).branch, "the other organization sees it").toBe("secret/branch");
  await other.dispose();

  await page.goto(`/casefiles/${secret}`);
  await expect(page.getByText("This run is no longer there.")).toBeVisible();
  const secretPage = await page.locator("body").innerText();
  await page.goto(`/casefiles/${MISSING}`);
  await expect(page.getByText("This run is no longer there.")).toBeVisible();

  for (const hidden of [key, SHA(2101), "secret/branch"]) expect(secretPage).not.toContain(hidden);
});

test("runs-15 a failed run without a pull request says why it failed", async ({ page }) => {
  await page.goto(`/casefiles/${runs.failing}`);

  await expect(verdictOfRun(page)).toHaveText("Failed");
  const rulings = page.getByText("Quality gate rulings").locator("xpath=..");
  await expect(rulings).toContainText(/coverage\s*Failed\s*50\.0% coverage \(min 80\.0%\)/);
  await expect(rulings).toContainText(/code_quality\s*Passed/);
});

test("runs-16 the page of a run shows what it looked at, next to the commit and the branch", async ({ page }) => {
  await page.goto(`/casefiles/${runs.scoped}`);

  await expect(page.getByText("//app/...", { exact: true })).toBeVisible();
  await expect(page.getByText("excluding //app/gen/...")).toBeVisible();
  await expect(page.getByText(hex(2011).slice(0, 8))).toBeVisible();
  await expect(page.getByText("release/scoped")).toBeVisible();
});

test("runs-17 each run of a list says its project", async ({ page }) => {
  await page.goto(`/gavelspaces/${PAIR_SPACE}/case-files`);

  const first = rowOf(page, "2014");
  const second = rowOf(page, "2015");
  await expect(first).toContainText(KEYS.pairA);
  await expect(first).not.toContainText(KEYS.pairB);
  await expect(second).toContainText(KEYS.pairB);
  await expect(second).not.toContainText(KEYS.pairA);
});

test("runs-24 when the runs cannot be loaded the page does not say that there are none", async ({ page }) => {
  const breakage = await breakApi(page, /^\/casefiles(\?|$)/, "down");

  await page.goto(`/gavelspaces/${SPACE}/case-files`);

  const alert = page.getByRole("alert").filter({ hasText: "Could not load the case files." });
  await expect(alert).toBeVisible();
  await expect(alert).toContainText("Connection error");
  await expect(page.getByText(/No case files/i)).toHaveCount(0);
  await expect(page.locator("tr").filter({ hasText: SHA(2013) })).toHaveCount(0);

  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();

  await expect(rowOf(page, "2013")).toBeVisible();
  await expect(alert).toHaveCount(0);
});

test("runs-25 a list of runs longer than one page can be read to the end", async ({ page }) => {
  await page.goto(`/gavelspaces/${LONG_SPACE}/case-files`);
  const links = page.locator('main a[href^="/casefiles/"]');
  await expect(links.first()).toBeVisible();
  await expect(page.getByText("Showing the first 50")).toBeVisible();
  const firstPage = await links.count();
  expect(firstPage, "one page does not hold the 60").toBeLessThan(60);
  const more = page.getByRole("button", { name: "Load more" });
  let loaded = firstPage;
  while ((await more.count()) > 0) {
    await more.click();
    await expect.poll(() => links.count()).toBeGreaterThan(loaded);
    loaded = await links.count();
  }

  await expect(page.getByText(/Showing the first/)).toHaveCount(0);
  const shown = await links.evaluateAll((anchors) => anchors.map((anchor) => anchor.getAttribute("href")));
  expect(shown).toHaveLength(60);
  expect(new Set(shown).size).toBe(60);
  const commits = await page.locator("tr").evaluateAll((rows) => rows.map((row) => row.textContent ?? ""));
  for (let n = 0; n < 60; n++) expect(commits.filter((text) => text.includes(SHA(3000 + n)))).toHaveLength(1);
});

test("runs-30 a coverage percentage is rounded down, never up", async ({ page }) => {
  await page.goto(`/casefiles/${runs.rounding}`);

  const rulings = page.getByText("Quality gate rulings").locator("xpath=..");
  await expect(rulings).toContainText("79.9% coverage (min 80.0%)");
  await expect(rulings).not.toContainText("80.0% coverage");
});

test("runs-09 a run without scope says that it is not known what it looked at, in its page, in the list and in its project", async ({ page }) => {
  const run = (await get(page.request, `/casefiles/${runs.passing}`)) as { scope?: unknown };
  expect(run.scope ?? null).toBeNull();
  const NOT_KNOWN = "Not known what it looked at";

  await page.goto(`/casefiles/${runs.passing}`);
  await expect(page.getByTestId("run-scope")).toHaveText(NOT_KNOWN);
  await expect(page.getByTestId("run-scope")).not.toContainText("//");
  await expect(page.getByTestId("run-scope")).not.toContainText(/\ball\b/i);

  await page.goto(`/casefiles/${runs.scoped}`);
  await expect(page.getByTestId("run-scope")).toContainText("//app/...");
  await expect(page.getByTestId("run-scope")).not.toContainText("Not known");

  await page.goto(`/gavelspaces/${SPACE}/case-files`);
  await expect(rowOf(page, "2013")).toContainText(NOT_KNOWN);
  await expect(rowOf(page, "2013")).not.toContainText("//");
  await expect(rowOf(page, "2011")).toContainText("//app/...");
  await expect(rowOf(page, "2011")).toContainText("//app/gen/...");
  await expect(rowOf(page, "2011")).not.toContainText(NOT_KNOWN);

  await page.goto(`/projects/${KEYS.passing}`);
  const info = page.getByText("Project info").locator("xpath=ancestor::div[contains(@class,'rounded')][1]");
  await expect(info.getByTestId("project-scope")).toHaveText(NOT_KNOWN);
  await expect(page.getByTestId("recent-run-scope")).toHaveText(NOT_KNOWN);
});

test("runs-14 the page of a run lists each rule of the gate with its result and its figures, also the rule that passed", async ({ page }) => {
  const stored = (await get(page.request, `/casefiles/${runs.figures}`)) as { rulings: Body[] };
  const conditionsOf = (rulings: Body[], subtype: string) => rulings.find((ruling) => ruling.subtype === subtype)?.conditions;
  expect(conditionsOf(stored.rulings, "coverage"), "the stored run carries the figures").toEqual([
    { name: "coverage", operator: "at_least", measured: 81.2, limit: 80, unit: "percent", passed: true },
  ]);
  expect(conditionsOf(answered.figures, "coverage"), "the answer of the judging says the same as the stored run").toEqual(conditionsOf(stored.rulings, "coverage"));
  expect(conditionsOf(answered.figures, "code_quality")).toEqual(conditionsOf(stored.rulings, "code_quality"));

  await page.goto(`/casefiles/${runs.figures}`);

  const rulings = page.getByText("Quality gate rulings").locator("xpath=..");
  const coverage = rulings.locator("div.border-b").filter({ hasText: /^coverage/ });
  await expect(coverage).toContainText("Passed");
  await expect(coverage).toContainText("81.2%, at least 80%");
  const findings = rulings.locator("div.border-b").filter({ hasText: /^code_quality/ });
  await expect(findings).toContainText("Passed");
  await expect(findings).toContainText("0 errors, at most 0");
  await expect(findings).toContainText("1 warnings, at most 3");
  await expect(findings).toContainText("0 notes, at most 9");
});

test("runs-14 a run that failed shows its figures with the rule that failed, rounded down", async ({ page }) => {
  await page.goto(`/casefiles/${runs.rounding}`);

  const coverage = page.getByText("Quality gate rulings").locator("xpath=..").locator("div.border-b").filter({ hasText: /^coverage/ });
  await expect(coverage).toContainText("Failed");
  await expect(coverage).toContainText("79.9%, at least 80%");
  await expect(coverage).not.toContainText("80.0%, at least");
});

test("runs-14 a run stored without figures says its result and invents none", async ({ page }) => {
  execFileSync("podman", ["exec", process.env.E2E_PG_CONTAINER ?? "gavel-e2e-postgres", "psql", "-U", "gavel", "-d", "gaveltest", "-v", "ON_ERROR_STOP=1", "-c", `UPDATE rulings SET conditions = NULL WHERE casefile_id = '${runs.passing}'`], { stdio: "pipe" });

  const stored = (await get(page.request, `/casefiles/${runs.passing}`)) as { rulings: Body[] };
  expect(stored.rulings.every((ruling) => ruling.conditions === undefined || (ruling.conditions as unknown[]).length === 0)).toBe(true);
  await page.goto(`/casefiles/${runs.passing}`);

  const coverage = page.getByText("Quality gate rulings").locator("xpath=..").locator("div.border-b").filter({ hasText: /^coverage/ });
  await expect(coverage).toContainText("Passed");
  await expect(coverage).not.toContainText(/at least|at most/);
  await expect(coverage).not.toContainText(/\d/);
});

test("runs-14 a rule that was not evaluated or was left incomplete says why", async ({ page }) => {
  await page.route(`**/api/v1/casefiles/${runs.figures}`, async (route) => {
    const response = await route.fetch();
    const body = (await response.json()) as { rulings: { subtype: string; passed: boolean; state: string; detail: string; conditions?: unknown }[] };
    for (const ruling of body.rulings) {
      if (ruling.subtype === "coverage") Object.assign(ruling, { passed: true, state: "not_evaluated", detail: "", conditions: undefined });
      if (ruling.subtype === "code_quality") Object.assign(ruling, { passed: true, state: "incomplete", detail: "" });
    }
    await route.fulfill({ response, json: body });
  });

  await page.goto(`/casefiles/${runs.figures}`);

  const rulings = page.getByText("Quality gate rulings").locator("xpath=..");
  const coverage = rulings.locator("div.border-b").filter({ hasText: /^coverage/ });
  await expect(coverage).toContainText("Not evaluated");
  await expect(coverage).toContainText("this run did not collect what the rule needs");
  const findings = rulings.locator("div.border-b").filter({ hasText: /^code_quality/ });
  await expect(findings).toContainText("Incomplete");
  await expect(findings).toContainText("passed without a comparison or an analysis that it needed");
});
