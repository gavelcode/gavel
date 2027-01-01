import { execFileSync } from "child_process";
import path from "path";
import { fileURLToPath } from "url";
import type { APIRequestContext, Page, PlaywrightWorkerArgs } from "@playwright/test";
import { test, expect } from "./fixtures";
import {
  adminContext,
  breakApi,
  coverageOf,
  createProject,
  finding,
  get,
  hex,
  post,
  put,
  recordRun,
  signInAsAdmin,
  unique,
  type Body,
} from "./support";

const SERVER_BINARY = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../../bazel-bin/apps/server/cmd/gavel-server/gavel-server_/gavel-server");
const DATABASE_URL = process.env.E2E_DATABASE_URL ?? "postgres://gavel:gavel@localhost:5433/gaveltest?sslmode=disable";
const FIRST_PASSWORD = "Provisioned1!";
const OWN_PASSWORD = "Provisioned2!";

async function provisionOrganization(
  playwright: PlaywrightWorkerArgs["playwright"],
  baseURL: string | undefined,
  label: string,
): Promise<APIRequestContext> {
  const slug = unique(label);
  const email = `owner@${slug}.example`;
  execFileSync(
    SERVER_BINARY,
    ["tenant", "provision", "--slug", slug, "--display-name", slug, "--admin-email", email, "--admin-password", FIRST_PASSWORD],
    { env: { GAVEL_DATABASE_URL: DATABASE_URL, HOME: process.env.HOME ?? "", PATH: process.env.PATH ?? "" }, stdio: "pipe" },
  );
  const request = await playwright.request.newContext({ baseURL });
  await post(request, "/sessions", { tenant: slug, email, password: FIRST_PASSWORD });
  await post(request, "/me/password", { current_password: FIRST_PASSWORD, new_password: OWN_PASSWORD }, [204]);
  await post(request, "/sessions", { tenant: slug, email, password: OWN_PASSWORD });
  return request;
}

async function judgeEmptyRun(admin: APIRequestContext, projectId: string, sha: string, branch: string, scope: Body) {
  const opened = await post(admin, "/casefiles", { project_id: projectId, commit_sha: sha, branch, scope }, [201]);
  const id = opened.case_file_id as string;
  await post(admin, `/casefiles/${id}/evidence`, {
    subtype: "tool_execution",
    source: "e2e",
    collected_at: new Date().toISOString(),
    tool_execution: { failures: [] },
  });
  await post(admin, `/casefiles/${id}/finalize`, { tests: "passed" });
}

const headlineFindings = (page: Page) => page.locator("h1").locator("xpath=ancestor::div[1]/following-sibling::p[2]");

const verdictOfProject = (page: Page) => page.locator("h1").locator("xpath=following-sibling::span[1]");

const KEYS = {
  branchFails: unique("pp01-branch"),
  ungated: unique("pp02-nogate"),
  never: unique("pp03-never"),
  coverageOnly: unique("pp04-coverage"),
  moved: unique("pp05-moved"),
  absolute: unique("pp06-absolute"),
  scoped: unique("pp22-scoped"),
  reachable: unique("pp30-reachable"),
  limits: unique("pp21-limits"),
  zeros: unique("pp21-zeros"),
};

const ids: Record<string, string> = {};

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);

  ids.branchFails = await createProject(admin, KEYS.branchFails);
  await recordRun(admin, ids.branchFails, { sha: hex(1101), findings: [finding(KEYS.branchFails, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  ids.branchRun = await recordRun(admin, ids.branchFails, {
    sha: hex(1102),
    branch: "feature/breaks",
    findings: [finding(KEYS.branchFails, 2), finding(KEYS.branchFails, 3)],
    coverage: coverageOf(50, 100),
  });

  ids.ungated = await createProject(admin, KEYS.ungated, { rules: null });
  ids.ungatedRun = await recordRun(admin, ids.ungated, { sha: hex(1201), findings: [finding(KEYS.ungated, 1)], coverage: coverageOf(10, 100) });

  await createProject(admin, KEYS.never);

  ids.coverageOnly = await createProject(admin, KEYS.coverageOnly);
  await recordRun(admin, ids.coverageOnly, { sha: hex(1401), coverage: coverageOf(90, 100) });

  ids.moved = await createProject(admin, KEYS.moved);
  await recordRun(admin, ids.moved, { sha: hex(1501), findings: [finding(KEYS.moved, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  await put(admin, `/projects/${KEYS.moved}/default-branch`, { default_branch: "develop" });

  ids.absolute = await createProject(admin, KEYS.absolute);
  await recordRun(admin, ids.absolute, { sha: hex(1601), findings: [finding(KEYS.absolute, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  ids.absoluteRun = await recordRun(admin, ids.absolute, {
    sha: hex(1602),
    absolute: true,
    findings: [finding(KEYS.absolute, 2), finding(KEYS.absolute, 3)],
    coverage: coverageOf(50, 100),
  });

  ids.scoped = await createProject(admin, KEYS.scoped);
  await judgeEmptyRun(admin, ids.scoped, hex(1701), "feature/elsewhere", { pattern: "//elsewhere/..." });
  await judgeEmptyRun(admin, ids.scoped, hex(1702), "main", { pattern: "//app/...", excludes: ["//app/gen/..."] });

  ids.reachable = await createProject(admin, KEYS.reachable);
  await recordRun(admin, ids.reachable, { sha: hex(1801), findings: [finding(KEYS.reachable, 1, { severity: "warning" })], coverage: coverageOf(90, 100) });
  await createProject(admin, KEYS.limits, {
    rules: [
      { subtype: "code_quality", strategy: { type: "count_by_severity", count_by_severity: { max_error: 0, max_warning: 5, max_note: 10 } }, min_resolved: 2 },
      { subtype: "sast", strategy: { type: "zero_tolerance" } },
      { subtype: "coverage", strategy: { type: "min_percentage", min_percentage: { min: 80.5 } }, min_delta: 0 },
      { subtype: "license", strategy: { type: "forbidden_list", forbidden_list: { forbidden: ["GPL-3.0", "AGPL-3.0"] } } },
      { subtype: "architecture", strategy: { type: "max_violations", max_violations: { max: 0 } }, min_resolved: 1 },
      { subtype: "new_code_coverage", strategy: { type: "min_new_code_coverage", min_new_code_coverage: { min: 75 } } },
    ],
  });
  await createProject(admin, KEYS.zeros, {
    rules: [
      { subtype: "code_quality", strategy: { type: "count_by_severity", count_by_severity: { max_error: 0, max_warning: 0, max_note: 0 } }, min_resolved: 0 },
      { subtype: "coverage", strategy: { type: "min_percentage", min_percentage: { min: 0 } } },
    ],
  });
  await admin.dispose();
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

test("project-page-01 the verdict of a project is the one of its default branch, never the one of a pull request", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await adminContext(playwright, baseURL);
  const branchRun = (await get(admin, `/casefiles/${ids.branchRun}`)) as Body;
  expect(branchRun.verdict_outcome, "the run of the branch does fail").toBe("fail");
  expect(branchRun.branch).toBe("feature/breaks");
  await admin.dispose();

  await page.goto(`/projects/${KEYS.branchFails}`);

  await expect(verdictOfProject(page)).toHaveText("Passed");
  await expect(headlineFindings(page)).toHaveText("1 findings");
  await expect(page.getByText("2 findings").first()).toBeVisible();
});

test("project-page-02 a project whose last run was judged by no gate shows No quality gate, never Passed", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await adminContext(playwright, baseURL);
  const project = (await get(admin, `/projects/${KEYS.ungated}`)) as Body;
  expect((await get(admin, `/casefiles/${ids.ungatedRun}`)).verdict_outcome, "nothing was demanded and the run did pass").toBe("pass");
  await admin.dispose();
  expect(project.judged_by_gate).toBe(false);

  await page.goto(`/projects/${KEYS.ungated}`);

  await expect(verdictOfProject(page)).toHaveText("No quality gate");
  await expect(verdictOfProject(page)).not.toContainText("Passed");
  await page.goto(`/projects/${KEYS.branchFails}`);
  await expect(verdictOfProject(page)).toHaveText("Passed");
});

test("project-page-03 a project that was never analysed shows no verdict", async ({ page }) => {
  await page.goto(`/projects/${KEYS.never}`);

  await expect(page.getByText("Not analysed yet").first()).toBeVisible();
  await expect(verdictOfProject(page)).toHaveText("Pending");
  await expect(page.getByText("Passed", { exact: true })).toHaveCount(0);
  await expect(page.getByText("Failed", { exact: true })).toHaveCount(0);
  await expect(page.getByText("0 findings")).toHaveCount(0);
});

test("project-page-04 when the last run did not look for findings the page does not say 0 findings", async ({ page, playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const project = (await get(admin, `/projects/${KEYS.coverageOnly}`)) as Body;
  await admin.dispose();
  expect(project.total_findings).toBeNull();

  await page.goto(`/projects/${KEYS.coverageOnly}`);

  await expect(page.getByText("Findings not measured").first()).toBeVisible();
  await expect(page.getByText("0 findings")).toHaveCount(0);
  await expect(page.getByText("No findings", { exact: true })).toHaveCount(0);
  await page.goto(`/projects/${KEYS.branchFails}`);
  await expect(page.getByText("Findings not measured")).toHaveCount(0);
});

test("project-page-05 after a change of default branch the page says which branch the verdict is about", async ({ page, playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const project = (await get(admin, `/projects/${KEYS.moved}`)) as Body;
  await admin.dispose();
  expect(project.default_branch).toBe("develop");
  expect(project.analysed_branch).toBe("main");

  await page.goto(`/projects/${KEYS.moved}`);

  await expect(page.getByText("from main: develop has no run yet")).toBeVisible();
  await expect(verdictOfProject(page)).toHaveText("Passed");
  await page.goto(`/projects/${KEYS.branchFails}`);
  await expect(verdictOfProject(page)).toHaveText("Passed");
  await expect(page.getByText("has no run yet")).toHaveCount(0);
});

test("project-page-06 an absolute run never becomes the state of the project", async ({ page, playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const absolute = (await get(admin, `/casefiles/${ids.absoluteRun}`)) as Body;
  await admin.dispose();
  expect(absolute.absolute).toBe(true);
  expect(absolute.verdict_outcome, "the absolute run does fail").toBe("fail");

  await page.goto(`/projects/${KEYS.absolute}`);

  await expect(verdictOfProject(page)).toHaveText("Passed");
  await expect(headlineFindings(page)).toHaveText("1 findings");
  const row = page.locator("a").filter({ hasText: hex(1602).slice(0, 7) });
  await expect(row).toContainText("absolute");
  await expect(row).toContainText("Failed");
});

test("project-page-18 a project of another organization answers not found, as one that does not exist", async ({
  page,
  playwright,
  baseURL,
}) => {
  const other = await provisionOrganization(playwright, baseURL, "pp18");
  const secretKey = unique("pp18-secret");
  await post(other, "/projects", { key: secretKey, name: `Hidden ${secretKey}`, target_pattern: "//..." }, [201]);
  expect(((await get(other, `/projects/${secretKey}`)) as Body).name, "the other organization has it").toBe(`Hidden ${secretKey}`);
  await other.dispose();

  await page.goto(`/projects/${secretKey}`);

  await expect(page.getByText("Project not found.")).toBeVisible();
  await expect(page.getByText(secretKey)).toHaveCount(0);
  await expect(page.getByText(`Hidden ${secretKey}`)).toHaveCount(0);
  await page.goto(`/projects/${unique("pp18-made-up")}`);
  await expect(page.getByText("Project not found.")).toBeVisible();
});

test("project-page-22 the page shows the pattern and the excludes of the last run of the default branch", async ({ page }) => {
  await page.goto(`/projects/${KEYS.scoped}`);

  const info = page.getByText("Project info").locator("xpath=ancestor::div[contains(@class,'rounded')][1]");
  await expect(info).toContainText("//app/...");
  await expect(info).toContainText("//app/gen/...");
  await expect(info).not.toContainText(`//${KEYS.scoped}/...`);
  await expect(info).not.toContainText("//elsewhere/...");
});

test("project-page-29 the page says not found only when the project does not exist", async ({ page }) => {
  await page.goto(`/projects/${unique("pp29-nobody-made-this")}`);
  await expect(page.getByText("Project not found.")).toBeVisible();
  await expect(page.getByText("Could not load")).toHaveCount(0);

  const breakage = await breakApi(page, new RegExp(`^/projects/${KEYS.reachable}$`), "down");
  await page.goto(`/projects/${KEYS.reachable}`);

  const alert = page.getByRole("alert").filter({ hasText: "Could not load the project." });
  await expect(alert).toContainText("Connection error");
  await expect(page.getByText(/not found/i)).toHaveCount(0);
  await breakage.fix();
});

test("project-page-30 when the page cannot be loaded it says that it failed and why, and recovers with Try again", async ({ page }) => {
  const breakage = await breakApi(page, new RegExp(`^/projects/${KEYS.reachable}$`), "down");

  await page.goto(`/projects/${KEYS.reachable}`);

  const alert = page.getByRole("alert").filter({ hasText: "Could not load the project." });
  await expect(alert).toContainText("Connection error");
  await expect(alert.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(verdictOfProject(page)).toHaveCount(0);

  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();

  await expect(verdictOfProject(page)).toHaveText("Passed");
  await expect(alert).toHaveCount(0);
});

const ruleLine = (page: Page, subtype: string) =>
  page.getByText("Quality gate rules", { exact: true }).locator("xpath=following-sibling::div[1]/div").filter({ hasText: new RegExp(`^${subtype}\\b`) });

test("project-page-21 the page shows each rule of the gate with the same limits the server judges with", async ({ page }) => {
  const served = (await get(page.request, `/projects/${KEYS.limits}`)) as { quality_gate_rules: Array<{ subtype: string; strategy: Body }> };
  expect(served.quality_gate_rules.find((rule) => rule.subtype === "coverage")?.strategy).toMatchObject({ min_percentage: { min: 80.5 } });

  await page.goto(`/projects/${KEYS.limits}`);

  await expect(ruleLine(page, "code_quality")).toHaveText("code_quality: at most 0 errors, 5 warnings and 10 notes, and at least 2 resolved");
  await expect(ruleLine(page, "sast")).toHaveText("sast: at most 0 findings");
  await expect(ruleLine(page, "coverage")).toHaveText("coverage: at least 80.5%, and a change of at least 0%");
  await expect(ruleLine(page, "license")).toHaveText("license: none of GPL-3.0, AGPL-3.0");
  await expect(ruleLine(page, "architecture")).toHaveText("architecture: at most 0 violations, and at least 1 resolved");
  await expect(ruleLine(page, "new_code_coverage")).toHaveText("new_code_coverage: at least 75% on new code");
  await expect(page.getByText(/\(count_by_severity\)|\(min_percentage\)/)).toHaveCount(0);

  await page.goto(`/projects/${KEYS.zeros}`);
  await expect(ruleLine(page, "code_quality")).toHaveText("code_quality: at most 0 errors, 0 warnings and 0 notes, and at least 0 resolved");
  await expect(ruleLine(page, "coverage")).toHaveText("coverage: at least 0%");
});

test("project-page-21 a strategy that the page does not know is named, and its limits are said not to be shown", async ({ page }) => {
  await page.route(`**/api/v1/projects/${KEYS.limits}`, async (route) => {
    const response = await route.fetch();
    const body = (await response.json()) as { quality_gate_rules: Array<{ subtype: string; strategy_type: string; strategy: Body }> };
    for (const rule of body.quality_gate_rules) {
      if (rule.subtype === "sast") Object.assign(rule, { strategy_type: "tomorrow_strategy", strategy: { type: "tomorrow_strategy" } });
    }
    await route.fulfill({ response, json: body });
  });

  await page.goto(`/projects/${KEYS.limits}`);

  await expect(ruleLine(page, "sast")).toHaveText("sast: tomorrow_strategy (its limits are not shown here)");
  await expect(ruleLine(page, "coverage")).toHaveText("coverage: at least 80.5%, and a change of at least 0%");
});
