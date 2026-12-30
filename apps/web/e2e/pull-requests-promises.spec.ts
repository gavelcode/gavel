import { execFileSync } from "child_process";
import path from "path";
import { fileURLToPath } from "url";
import type { Locator, Page } from "@playwright/test";
import { test, expect } from "./fixtures";
import {
  adminContext,
  breakApi,
  coverageOf,
  createGavelspace,
  createPleading,
  createProject,
  finding,
  get,
  hex,
  hoursAgo,
  post,
  problem,
  put,
  recordRun,
  removeGavelspace,
  signInAsAdmin,
  storedBeforeAsIncomplete,
  unique,
  RULES,
} from "./support";

const SPACE = unique("prs-space");
const PASSING = unique("prs-pass");
const FAILING = unique("prs-fail");
const UNGATED = unique("prs-nogate");
const INCOMPLETE = unique("prs-incomplete");
const COVERAGE = unique("prs-coverage");
const SHARED_SHA = hex(51001);
const COVERED_RULES = [
  RULES[0],
  { subtype: "coverage", strategy: { type: "min_percentage", min_percentage: { min: 80 } }, min_delta: 0 },
];

const pleadings: Record<string, string> = {};
const runs: Record<string, string> = {};

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const passing = await createProject(admin, PASSING);
  const failing = await createProject(admin, FAILING);
  const ungated = await createProject(admin, UNGATED, { rules: null });
  const incomplete = await createProject(admin, INCOMPLETE);
  const coverage = await createProject(admin, COVERAGE, { rules: null });
  await put(admin, `/projects/${COVERAGE}/quality-gate`, { rules: COVERED_RULES });
  await createGavelspace(admin, SPACE, [PASSING, FAILING, UNGATED, INCOMPLETE, COVERAGE]);

  runs.passing = await recordRun(admin, passing, { sha: SHARED_SHA, branch: "feat/one", at: hoursAgo(3), findings: [], coverage: coverageOf(90, 100) });
  runs.failing = await recordRun(admin, failing, { sha: SHARED_SHA, branch: "feat/one", at: hoursAgo(3), findings: [finding(FAILING, 1)], coverage: coverageOf(90, 100) });
  await recordRun(admin, ungated, { sha: SHARED_SHA, branch: "feat/one", at: hoursAgo(3), findings: [], coverage: coverageOf(90, 100) });
  const incompleteRun = await recordRun(admin, incomplete, {
    sha: hex(51002),
    branch: "feat/inc",
    at: hoursAgo(3),
    findings: [],
    coverage: coverageOf(95, 100),
    failures: [{ tool: "semgrep", reason: "exit status 2: out of memory", degraded: true }],
  });
  storedBeforeAsIncomplete(incompleteRun, "incomplete analysis — semgrep: exit status 2: out of memory");
  await recordRun(admin, coverage, { sha: hex(51003), branch: "main", at: hoursAgo(5), findings: [], coverage: coverageOf(85, 100) });
  await recordRun(admin, coverage, { sha: hex(51004), branch: "feat/cov", at: hoursAgo(3), findings: [], coverage: coverageOf(88, 100) });

  pleadings.passing = (await createPleading(admin, PASSING, 1, "Pull of the passing one", SHARED_SHA, "feat/one")).pleading_id as string;
  pleadings.failing = (await createPleading(admin, FAILING, 1, "Pull of the failing one", SHARED_SHA, "feat/one")).pleading_id as string;
  pleadings.ungated = (await createPleading(admin, UNGATED, 1, "Pull of the ungated one", SHARED_SHA, "feat/one")).pleading_id as string;
  pleadings.incomplete = (await createPleading(admin, INCOMPLETE, 1, "Pull of the incomplete one", hex(51002), "feat/inc")).pleading_id as string;
  pleadings.coverage = (await createPleading(admin, COVERAGE, 1, "Pull of the coverage one", hex(51004), "feat/cov")).pleading_id as string;
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  await removeGavelspace(playwright, baseURL, SPACE);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

const listRow = (page: Page, title: string) => page.locator('main a[href^="/pr-checks/"]').filter({ hasText: title });

async function answerChanged(page: Page, change: (pleading: Record<string, any>) => void) {
  await page.route(/\/api\/v1\/pleadings(\/|\?|$)/, async (route) => {
    const real = await route.fetch();
    const body = await real.json();
    if (body.items) body.items.forEach(change);
    else change(body);
    await route.fulfill({ response: real, json: body });
  });
}

test("pull-requests-01 a pull request shows the verdict of its own project and not of another judged on the same commit", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/pr-checks`);

  await expect(listRow(page, "Pull of the passing one")).toContainText(PASSING);
  await expect(listRow(page, "Pull of the passing one")).toContainText(/^Passed/);
  await expect(listRow(page, "Pull of the failing one")).toContainText(/^Failed/);

  await page.goto(`/pr-checks/${pleadings.passing}`);
  await expect(page.getByText("Quality gate passed")).toBeVisible();
  await expect(page.getByText("Quality gate failed")).toHaveCount(0);

  await page.goto(`/pr-checks/${pleadings.failing}`);
  await expect(page.getByText("Quality gate failed")).toBeVisible();
  await expect(page.getByText("Quality gate passed")).toHaveCount(0);
});

test("pull-requests-02 a pull request without a verdict says Pending and not Passed nor Failed", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/pr-checks`);
  await expect(listRow(page, "Pull of the passing one")).toContainText(/^Passed/);

  await answerChanged(page, (pleading) => {
    pleading.gate_result = null;
    pleading.case_file_id = null;
  });
  await page.goto(`/gavelspaces/${SPACE}/pr-checks`);

  for (const title of ["Pull of the passing one", "Pull of the failing one", "Pull of the ungated one"]) {
    await expect(listRow(page, title)).toContainText(/^Pending/);
    await expect(listRow(page, title)).not.toContainText(/Passed|Failed/);
  }

  await page.goto(`/pr-checks/${pleadings.passing}`);
  await expect(page.getByText("Pending", { exact: true })).toBeVisible();
  await expect(page.getByText("The quality gate has no verdict for this pull request yet.")).toBeVisible();
  await expect(page.getByText(/Quality gate (passed|failed)/)).toHaveCount(0);
});

test("pull-requests-03 a pull request that no gate judged says No quality gate and nothing is green", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/pr-checks`);
  await expect(listRow(page, "Pull of the passing one")).toContainText(/^Passed/);
  const row = listRow(page, "Pull of the ungated one");
  await expect(row).toContainText(/^No quality gate/);
  await expect(row).not.toContainText(/Passed/);

  await page.goto(`/pr-checks/${pleadings.ungated}`);

  await expect(page.getByText("No quality gate", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("No quality gate judged this pull request, so nothing was demanded of it.")).toBeVisible();
  await expect(page.getByText(/Quality gate passed/)).toHaveCount(0);
  await expect(page.getByText(/conditions met/)).toHaveCount(0);
});

test("pull-requests-04 a condition that was not evaluated is not counted as met", async ({ page }) => {
  await page.goto(`/pr-checks/${pleadings.passing}`);
  await expect(page.getByText("6 of 6 conditions met.")).toBeVisible();

  await answerChanged(page, (pleading) => {
    pleading.gate_result.passed = true;
    pleading.gate_result.conditions = [
      { label: "Code quality errors", operator: "<=", value: "0", threshold: "0", state: "passed" },
      { label: "Coverage", operator: ">=", value: "90.0%", threshold: "80.0%", state: "passed" },
      { label: "New code coverage", operator: "", value: "", threshold: "", state: "not_evaluated" },
    ];
  });
  await page.goto(`/pr-checks/${pleadings.passing}`);

  await expect(page.getByText("Quality gate passed")).toBeVisible();
  await expect(page.getByText("2 of 3 conditions met, 1 not evaluated.")).toBeVisible();
  await expect(page.getByText(/3 of 3/)).toHaveCount(0);
});

test("pull-requests-05 a condition that passed over an incomplete analysis is not counted as met", async ({ page }) => {
  await page.goto(`/pr-checks/${pleadings.incomplete}`);

  await expect(page.getByText(/Quality gate passed, incomplete/)).toBeVisible();
  await expect(page.getByText("5 of 6 conditions met, 1 incomplete.")).toBeVisible();
  await expect(page.getByText(/6 of 6/)).toHaveCount(0);
});

test("pull-requests-09 the page says which commit was judged and not that it is the last one", async ({ page, playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const newerSha = hex(51099);
  const status = (await admin.post(`/api/v1/projects/${PASSING}/pleadings`, {
    data: { number: 1, title: "Pull of the passing one", petitioner: "ana", source_branch: "feat/one", target_branch: "main", commit_sha: newerSha, run_branch: "feat/one" },
  })).status();
  await admin.dispose();
  expect(status).toBe(409);

  await page.goto(`/pr-checks/${pleadings.passing}`);

  await expect(page.getByText(`Commit ${SHARED_SHA.slice(0, 7)} · last amended`)).toBeVisible();
  await expect(page.getByText(newerSha.slice(0, 7))).toHaveCount(0);
  await expect(page.getByText(/latest|newest|up to date|newer/i)).toHaveCount(0);
});

test("pull-requests-14 a pull request of another organization cannot be seen", async ({ page, playwright, baseURL }) => {
  const slug = `other-${unique("org")}`.toLowerCase().slice(0, 30);
  const email = `owner@${slug}.example`;
  const password = "Other-org-pass-1!";
  const server = process.env.E2E_SERVER_BINARY ?? path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../../bazel-bin/apps/server/cmd/gavel-server/gavel-server_/gavel-server");
  execFileSync(server, ["tenant", "provision", "--slug", slug, "--display-name", slug, "--admin-email", email, "--admin-password", password], {
    env: { ...process.env, GAVEL_DATABASE_URL: `postgres://gavel:gavel@localhost:${process.env.E2E_PG_PORT ?? "5433"}/gaveltest?sslmode=disable` },
    stdio: "pipe",
    timeout: 60_000,
  });
  const stranger = await playwright.request.newContext({ baseURL });
  const login = await stranger.post("/api/v1/sessions", { data: { email, password, tenant: slug } });
  expect(login.status()).toBe(200);
  await post(stranger, "/me/password", { current_password: password, new_password: `${password}x` }, [204]);
  expect((await stranger.post("/api/v1/sessions", { data: { email, password: `${password}x`, tenant: slug } })).status()).toBe(200);
  const key = unique("prs-secret");
  const sha = hex(51020);
  const projectId = await createProject(stranger, key);
  await recordRun(stranger, projectId, { sha, branch: "feat/s", at: hoursAgo(1), findings: [], coverage: coverageOf(90, 100) });
  const secret = (await createPleading(stranger, key, 1, "The other organization secret pull", sha, "feat/s")).pleading_id as string;
  expect((await get(stranger, `/pleadings/${secret}`)).title).toBe("The other organization secret pull");
  await stranger.dispose();

  await page.goto(`/pr-checks/${secret}`);
  await expect(page.getByText("This pull request does not exist.")).toBeVisible();
  await expect(page.getByText("The other organization secret pull")).toHaveCount(0);
  await expect(page.getByText(key)).toHaveCount(0);

  const mine = await adminContext(playwright, baseURL);
  const listed = JSON.stringify(await get(mine, "/pleadings?limit=200"));
  await mine.dispose();
  expect(listed).toContain("Pull of the passing one");
  expect(listed).not.toContain(secret);
});

test("pull-requests-15 when the pull requests cannot be loaded the page does not say there are none", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/pr-checks`);
  await expect(listRow(page, "Pull of the passing one")).toBeVisible();

  const breakage = await breakApi(page, /^\/pleadings/, problem(500, "the pull requests database is away"));
  await page.goto(`/gavelspaces/${SPACE}/pr-checks`);

  const alert = page.getByRole("alert").filter({ hasText: "Could not load the pull requests." });
  await expect(alert).toBeVisible();
  await expect(alert).toContainText("the pull requests database is away");
  await expect(page.getByText(/No pull requests/i)).toHaveCount(0);
  await expect(page.locator('main a[href^="/pr-checks/"]')).toHaveCount(0);

  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();
  await expect(listRow(page, "Pull of the passing one")).toBeVisible();
  await expect(alert).toHaveCount(0);
});

test("pull-requests-17 and pull-requests-22 the same number in two projects is two pull requests, each with its project", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/pr-checks`);

  const numberOne = page.locator('main a[href^="/pr-checks/"]').filter({ hasText: "#1" });
  await expect(numberOne).toHaveCount(5);
  for (const [title, key] of [
    ["Pull of the passing one", PASSING],
    ["Pull of the failing one", FAILING],
    ["Pull of the ungated one", UNGATED],
    ["Pull of the incomplete one", INCOMPLETE],
    ["Pull of the coverage one", COVERAGE],
  ]) {
    const row = listRow(page, title);
    await expect(row).toHaveCount(1);
    await expect(row).toContainText(`#1`);
    await expect(row).toContainText(key);
  }
  const hrefs = await numberOne.evaluateAll((all) => all.map((link) => link.getAttribute("href")));
  expect(new Set(hrefs).size).toBe(5);
});

test("pull-requests-18 the page never says that a pull request is open, merged or closed", async ({ page }) => {
  const words = /\b(open|opened|merged|closed)\b/i;
  await page.goto(`/gavelspaces/${SPACE}/pr-checks`);
  await expect(page.locator('main a[href^="/pr-checks/"]')).toHaveCount(5);
  expect(await page.locator("main").innerText()).not.toMatch(words);

  for (const id of Object.values(pleadings)) {
    await page.goto(`/pr-checks/${id}`);
    await expect(page.getByText("Quality gate conditions")).toBeVisible();
    expect(await page.locator("main").innerText()).not.toMatch(words);
  }
});

test("pull-requests-23 a list longer than one page can be read to the end", async ({ page, playwright, baseURL }) => {
  const key = unique("prs-sixty");
  const space = unique("prs-sixty-space");
  const admin = await adminContext(playwright, baseURL);
  const project = await createProject(admin, key);
  await createGavelspace(admin, space, [key]);
  const sha = hex(51030);
  await recordRun(admin, project, { sha, branch: "feat/v", at: hoursAgo(1), findings: [], coverage: coverageOf(90, 100) });
  for (let n = 1; n <= 60; n++) await createPleading(admin, key, n, `Sixty ${n}`, sha, "feat/v");
  await admin.dispose();
  try {
    await page.goto(`/gavelspaces/${space}/pr-checks`);
    const rows = page.locator('main a[href^="/pr-checks/"]');
    await expect(rows).toHaveCount(50);
    await expect(page.getByText("Showing the first 50")).toBeVisible();

    await page.getByRole("button", { name: /load more/i }).click();

    await expect(rows).toHaveCount(60);
    await expect(page.getByRole("button", { name: /load more/i })).toHaveCount(0);
    const hrefs = await rows.evaluateAll((all) => all.map((link) => link.getAttribute("href")));
    expect(new Set(hrefs).size).toBe(60);
    await expect(page.getByText(/Showing the first/)).toHaveCount(0);
  } finally {
    await removeGavelspace(playwright, baseURL, space);
  }
});

test("pull-requests-24 the link of the page opens the run that judged the pull request", async ({ page }) => {
  for (const [id, key, verdict] of [
    [pleadings.passing, PASSING, "Passed"],
    [pleadings.failing, FAILING, "Failed"],
  ]) {
    await page.goto(`/pr-checks/${id}`);

    await page.getByRole("link", { name: "See the run and its findings" }).click();

    await expect(page).toHaveURL(new RegExp(`/casefiles/${runs[key === PASSING ? "passing" : "failing"]}$`));
    await expect(page.getByText(key, { exact: true }).first()).toBeVisible();
    await expect(page.getByText(SHARED_SHA.slice(0, 8))).toBeVisible();
    await expect(page.getByText("feat/one", { exact: true })).toBeVisible();
    await expect(page.getByText(verdict, { exact: true }).first()).toBeVisible();
  }
});

test("pull-requests-25 each condition shows what was measured, the sign and the limit", async ({ page }) => {
  await page.goto(`/pr-checks/${pleadings.coverage}`);

  await expect(page.getByText("88.0% >= 80.0%")).toHaveCount(1);
  await expect(page.getByText("3.0% >= 0.0%")).toHaveCount(1);
  await expect(page.getByText("Coverage change", { exact: true })).toHaveCount(1);
  await expect(page.getByText("Coverage", { exact: true })).toHaveCount(1);
});

test("pull-requests-27 a pull request judged before Gavel kept the figures shows the text of each condition without numbers", async ({ page }) => {
  await page.goto(`/pr-checks/${pleadings.passing}`);
  await expect(page.getByText("90.0% >= 80.0%")).toBeVisible();

  await answerChanged(page, (pleading) => {
    pleading.gate_result.conditions = [
      { label: "Coverage", operator: "", value: "88.0% coverage (min 80.0%)", threshold: "", state: "passed" },
      { label: "Code quality", operator: "", value: "", threshold: "", state: "passed" },
    ];
  });
  await page.goto(`/pr-checks/${pleadings.passing}`);

  await expect(page.getByText("88.0% coverage (min 80.0%)")).toBeVisible();
  await expect(page.getByText("Code quality", { exact: true })).toBeVisible();
  const text = await page.locator("main").innerText();
  expect(text).not.toMatch(/[<>]=/);
  expect(text).not.toMatch(/\s(>=|<=)\s*$/m);
});

test("pull-requests-20 a pull request without a known author never shows a made-up one", async ({ page, playwright, baseURL }) => {
  const key = unique("prs-author");
  const space = unique("prs-author-space");
  const admin = await adminContext(playwright, baseURL);
  const projectId = await createProject(admin, key);
  const sha = hex(52001);
  await recordRun(admin, projectId, { sha, branch: "feat/author", at: hoursAgo(2), findings: [], coverage: coverageOf(90, 100) });
  const filed = async (number: number, title: string, petitioner: string) =>
    (await post(admin, `/projects/${key}/pleadings`, { number, title, petitioner, source_branch: "feat/author", target_branch: "main", commit_sha: sha, run_branch: "feat/author" }, [200, 201])).pleading_id as string;
  const known = await filed(1, "Pull with an author", "ana");
  const unknown = await filed(2, "Pull without an author", "");
  await createGavelspace(admin, space, [key]);
  await admin.dispose();
  const lines = async (locator: Locator) => (await locator.innerText()).split("\n").map((line) => line.trim()).filter(Boolean);
  const asTheOtherOne = (shown: string[]) => shown.map((line) => line.replace("#1", "#2").replace("Pull with an author", "Pull without an author"));
  try {
    await page.goto(`/gavelspaces/${space}/pr-checks`);
    const withAuthor = await lines(listRow(page, "Pull with an author"));
    expect(withAuthor).toContain("ana");
    const withoutAuthor = await lines(listRow(page, "Pull without an author"));
    expect(withoutAuthor).toEqual(asTheOtherOne(withAuthor).filter((line) => line !== "ana"));

    await page.goto(`/pr-checks/${known}`);
    await expect(page.getByText("Pull with an author").first()).toBeVisible();
    const pageWithAuthor = await lines(page.locator("main"));
    expect(pageWithAuthor).toContain("ana");
    await page.goto(`/pr-checks/${unknown}`);
    await expect(page.getByText("Pull without an author").first()).toBeVisible();
    const pageWithoutAuthor = await lines(page.locator("main"));
    expect(pageWithoutAuthor).toEqual(asTheOtherOne(pageWithAuthor).filter((line, at, all) => line !== "ana" && !(line === "A" && all[at + 1] === "ana")));
  } finally {
    await removeGavelspace(playwright, baseURL, space);
  }
});
