import { execFileSync } from "child_process";
import { fileURLToPath } from "url";
import type { APIRequestContext, Page, PlaywrightWorkerArgs } from "@playwright/test";
import { test, expect } from "./fixtures";
import {
  adminContext,
  breakApi,
  problem,
  coverageOf,
  createGavelspace,
  createPleading,
  createProject,
  finding,
  get,
  hex,
  hoursAgo,
  post,
  put,
  recordRun,
  signIn,
  signInAsAdmin,
  unique,
} from "./support";

const PASSING = { coverage: coverageOf(90, 100), findings: [] };
const FAILING = (key: string, n = 1) => ({ coverage: coverageOf(90, 100), findings: [finding(key, n)] });

const name = {
  failing: unique("ov-failing"),
  pending: unique("ov-pending"),
  ungated: unique("ov-ungated"),
  big: unique("ov-big"),
  empty: unique("ov-empty"),
  slow: unique("ov-slow"),
  pullRequest: unique("ov-pr"),
  absolute: unique("ov-absolute"),
  moved: unique("ov-moved"),
  today: unique("ov-today"),
  days: unique("ov-days"),
  names: unique("ov-names"),
  branches: unique("ov-branches"),
  first: unique("ov-first"),
  other: unique("ov-other"),
  unmeasured: unique("ov-unmeasured"),
  manyBlind: unique("ov-manyblind"),
  allBlind: unique("ov-allblind"),
  movedFailing: unique("ov-movedfail"),
};

const blindKey = (label: string) => unique(`ov-blind-${label}`);
const measuredKey = unique("ov-measured");
const neverKey = unique("ov-never-judged");

const projectId = async (admin: APIRequestContext, key: string) => (await get(admin, `/projects/${key}`)).id as string;

const pill = (page: Page) => page.getByTestId("overview-verdict-pill");
const banner = (page: Page) => page.getByTestId("overview-red-banner");
const strip = (page: Page, key: string) => page.getByTestId("project-strip-card").filter({ hasText: key });

async function openOverview(page: Page, space: string) {
  await page.goto(`/gavelspaces/${space}`);
  await expect(pill(page)).toBeVisible();
}

function databaseUrl(): string {
  const port = process.env.E2E_PG_PORT ?? "5433";
  return `postgres://gavel:gavel@localhost:${port}/gaveltest?sslmode=disable`;
}

function serverBinary(): string {
  return (
    process.env.E2E_SERVER_BINARY ??
    fileURLToPath(new URL("../../../bazel-bin/apps/server/cmd/gavel-server/gavel-server_/gavel-server", import.meta.url))
  );
}

const FIRST_PASSWORD = "First-Org-Pass1!";
const OTHER_PASSWORD = "Another-Org-Pass1!";

async function provisionOrganization(playwright: PlaywrightWorkerArgs["playwright"], baseURL: string | undefined, slug: string, email: string) {
  execFileSync(
    serverBinary(),
    ["tenant", "provision", "--slug", slug, "--display-name", slug, "--admin-email", email, "--admin-password", FIRST_PASSWORD],
    { env: { ...process.env, GAVEL_DATABASE_URL: databaseUrl() }, stdio: "pipe", timeout: 60_000 },
  );
  const own = await playwright.request.newContext({ baseURL });
  try {
    await post(own, "/sessions", { email, password: FIRST_PASSWORD, tenant: slug });
    await post(own, "/me/password", { current_password: FIRST_PASSWORD, new_password: OTHER_PASSWORD }, [204]);
  } finally {
    await own.dispose();
  }
}

async function signInToOrganization(page: Page, slug: string, email: string) {
  const answer = await page.request.post("/api/v1/sessions", { data: { email, password: OTHER_PASSWORD, tenant: slug } });
  expect(answer.status(), await answer.text()).toBe(200);
}

test.beforeAll(async ({ playwright, baseURL }) => {
  test.setTimeout(240_000);
  const admin = await adminContext(playwright, baseURL);
  let sha = 100;
  const next = () => hex(sha++);

  const passA = unique("ov-pass-a");
  const passB = unique("ov-pass-b");
  const failed = unique("ov-fail");
  for (const key of [passA, passB, failed]) await createProject(admin, key);
  await recordRun(admin, await projectId(admin, passA), { sha: next(), at: hoursAgo(3), ...PASSING });
  await recordRun(admin, await projectId(admin, passB), { sha: next(), at: hoursAgo(3), ...PASSING });
  await recordRun(admin, await projectId(admin, failed), { sha: next(), at: hoursAgo(3), ...FAILING(failed) });
  await createGavelspace(admin, name.failing, [passA, passB, failed]);

  const okOne = unique("ov-ok");
  const never = unique("ov-never");
  await createProject(admin, okOne);
  await createProject(admin, never);
  await recordRun(admin, await projectId(admin, okOne), { sha: next(), at: hoursAgo(3), ...PASSING });
  await createGavelspace(admin, name.pending, [okOne, never]);

  const ungated = unique("ov-nogate");
  await createProject(admin, ungated, { rules: null });
  await recordRun(admin, await projectId(admin, ungated), { sha: next(), at: hoursAgo(3), findings: [finding(ungated, 1)], gap: "no_data" });
  await createGavelspace(admin, name.ungated, [ungated]);

  await post(admin, "/gavelspaces", { name: name.empty }, [201]);

  const passed = unique("ov-passed");
  await createProject(admin, passed);
  await recordRun(admin, await projectId(admin, passed), { sha: next(), at: hoursAgo(3), ...PASSING });
  await createGavelspace(admin, name.slow, [passed]);

  const withPull = unique("ov-withpr");
  await createProject(admin, withPull);
  const pullProject = await projectId(admin, withPull);
  const mainSha = next();
  await recordRun(admin, pullProject, { sha: mainSha, at: hoursAgo(4), ...PASSING });
  const pullSha = next();
  await recordRun(admin, pullProject, { sha: pullSha, branch: "feature/x", at: hoursAgo(1), ...FAILING(withPull) });
  await createPleading(admin, withPull, 5, "Break it", pullSha, "feature/x");
  await createGavelspace(admin, name.pullRequest, [withPull]);

  const withAbsolute = unique("ov-withabs");
  await createProject(admin, withAbsolute);
  const absoluteProject = await projectId(admin, withAbsolute);
  await recordRun(admin, absoluteProject, { sha: next(), at: hoursAgo(6), ...PASSING });
  await recordRun(admin, absoluteProject, { sha: next(), at: hoursAgo(5), ...PASSING });
  await createGavelspace(admin, name.absolute, [withAbsolute]);

  const moved = unique("ov-mv");
  await createProject(admin, moved);
  await recordRun(admin, await projectId(admin, moved), { sha: next(), at: hoursAgo(3), ...PASSING });
  await put(admin, `/projects/${moved}/default-branch`, { default_branch: "develop" });
  await createGavelspace(admin, name.moved, [moved]);

  const today = unique("ov-td");
  await createProject(admin, today);
  await recordRun(admin, await projectId(admin, today), { sha: next(), at: new Date().toISOString(), ...FAILING(today) });
  await createGavelspace(admin, name.today, [today]);

  const daily = unique("ov-daily");
  await createProject(admin, daily);
  const dailyProject = await projectId(admin, daily);
  await recordRun(admin, dailyProject, { sha: next(), at: hoursAgo(50), coverage: coverageOf(90, 100), findings: Array.from({ length: 40 }, (_, n) => finding(daily, n)) });
  for (const hours of [5, 4, 3]) {
    await recordRun(admin, dailyProject, { sha: next(), at: hoursAgo(hours), coverage: coverageOf(90, 100), findings: Array.from({ length: 100 }, (_, n) => finding(daily, n)) });
  }
  await createGavelspace(admin, name.days, [daily]);

  const five = Array.from({ length: 5 }, (_, n) => unique(`ov-five-${n}`));
  for (const key of five) await createProject(admin, key, { name: `Five ${key}` });
  for (const key of five.slice(0, 3)) await recordRun(admin, await projectId(admin, key), { sha: next(), at: hoursAgo(3), ...PASSING });
  await createGavelspace(admin, name.names, five);

  const onMain = unique("ov-onmain");
  const onDevelop = unique("ov-ondev");
  await createProject(admin, onMain);
  await createProject(admin, onDevelop);
  await put(admin, `/projects/${onDevelop}/default-branch`, { default_branch: "develop" });
  await recordRun(admin, await projectId(admin, onMain), { sha: next(), at: hoursAgo(3), ...PASSING });
  await recordRun(admin, await projectId(admin, onDevelop), { sha: next(), branch: "develop", at: hoursAgo(3), ...PASSING });
  await createGavelspace(admin, name.branches, [onMain, onDevelop]);

  const firstRun = unique("ov-fr");
  await createProject(admin, firstRun);
  await recordRun(admin, await projectId(admin, firstRun), { sha: next(), at: hoursAgo(3), ...FAILING(firstRun) });
  await createGavelspace(admin, name.first, [firstRun]);

  const other = unique("ov-other-p");
  await createProject(admin, other);
  await recordRun(admin, await projectId(admin, other), { sha: next(), at: hoursAgo(3), ...PASSING });
  await createGavelspace(admin, name.other, [other]);

  const blindRun = async (key: string) => {
    await createProject(admin, key);
    await recordRun(admin, await projectId(admin, key), { sha: next(), at: hoursAgo(3), coverage: coverageOf(90, 100), failures: null });
  };
  await createProject(admin, measuredKey);
  await recordRun(admin, await projectId(admin, measuredKey), {
    sha: next(),
    at: hoursAgo(3),
    coverage: coverageOf(90, 100),
    findings: Array.from({ length: 10 }, (_, n) => finding(measuredKey, n)),
  });
  await blindRun(blindKey("one"));
  await createProject(admin, neverKey);
  await createGavelspace(admin, name.unmeasured, [measuredKey, blindKey("one"), neverKey]);

  const measuredToo = unique("ov-measured-too");
  await createProject(admin, measuredToo);
  await recordRun(admin, await projectId(admin, measuredToo), {
    sha: next(),
    at: hoursAgo(3),
    coverage: coverageOf(90, 100),
    findings: Array.from({ length: 10 }, (_, n) => finding(measuredToo, n)),
  });
  const many = ["a", "b", "c", "d"].map(blindKey);
  for (const key of many) await blindRun(key);
  await createGavelspace(admin, name.manyBlind, [measuredToo, ...many]);

  const onlyBlind = blindKey("only");
  await blindRun(onlyBlind);
  await createGavelspace(admin, name.allBlind, [onlyBlind]);

  const movedFailing = unique("ov-mvfail");
  await createProject(admin, movedFailing);
  await recordRun(admin, await projectId(admin, movedFailing), { sha: next(), at: hoursAgo(3), ...FAILING(movedFailing) });
  await put(admin, `/projects/${movedFailing}/default-branch`, { default_branch: "develop" });
  await createGavelspace(admin, name.movedFailing, [movedFailing]);

  await admin.dispose();
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

test("overview-01 a gavelspace with a failed project is shown as failed, never as passed", async ({ page }) => {
  await page.goto("/gavelspaces");
  const listed = page.locator("a", { hasText: name.failing });
  await expect(listed).toContainText("3 projects");
  await expect(listed).not.toContainText("Passed");

  await openOverview(page, name.failing);
  await expect(pill(page)).toHaveText("Failed");
  await expect(banner(page)).toContainText("1 project failing:");
  await expect(strip(page, "ov-pass-a")).toContainText("Passed");
  await expect(pill(page)).not.toContainText("Passed");
});

test("overview-02 a gavelspace with a project without a verdict says Pending and not Passed", async ({ page }) => {
  await openOverview(page, name.pending);
  await expect(pill(page)).toHaveText("Pending");
  await expect(page.getByTestId("gs-tab-overview")).toContainText("1 project without a verdict:");
  await expect(page.getByTestId("gs-tab-overview")).toContainText("ov-never");
  await expect(strip(page, "ov-ok")).toContainText("Passed");
});

test("overview-03 a project that no gate judged says No quality gate and its gavelspace does not say Passed", async ({ page }) => {
  await openOverview(page, name.ungated);
  await expect(strip(page, "ov-nogate")).toContainText("No quality gate");
  await expect(pill(page)).toHaveText("No quality gate");
  await expect(page.getByTestId("gs-tab-overview")).not.toContainText("Passed");
});

test("overview-04 the verdict of a gavelspace counts all its projects, not only the first ones", async ({ page, playwright, baseURL }) => {
  test.setTimeout(240_000);
  const admin = await adminContext(playwright, baseURL);
  const keys = Array.from({ length: 60 }, (_, n) => `${name.big}-${String(n).padStart(2, "0")}`);
  for (const key of keys) await createProject(admin, key);
  for (const [n, key] of keys.entries()) {
    const id = await projectId(admin, key);
    await recordRun(admin, id, { sha: hex(5000 + n), at: hoursAgo(3), ...(n === 59 ? FAILING(key) : PASSING) });
  }
  await createGavelspace(admin, name.big, keys);
  await admin.dispose();

  await page.goto(`/gavelspaces/${name.big}`);
  await expect(page.getByText("60 projects", { exact: true })).toBeVisible();
  await expect(pill(page)).toHaveText("Failed");
  await expect(banner(page)).toContainText("1 project failing:");
  await expect(banner(page)).toContainText(keys[59]);
});

test("overview-05 a gavelspace without projects is not shown as passed", async ({ page }) => {
  await page.goto("/gavelspaces");
  const listed = page.locator("a", { hasText: name.empty });
  await expect(listed).toContainText("0 projects");
  await expect(listed).not.toContainText("Passed");

  await page.goto(`/gavelspaces/${name.empty}`);
  await expect(page.getByText("0 projects")).toBeVisible();
  await expect(page.getByTestId("gs-tab-overview")).not.toContainText("Passed");
  await expect(page.getByTestId("gs-tab-overview")).not.toContainText("Failed");
  await expect(pill(page)).toHaveCount(0);
});

test("overview-06 while the projects are arriving the page shows no verdict", async ({ page }) => {
  let release: () => void = () => {};
  const gate = new Promise<void>((resolve) => (release = resolve));
  await page.route(new RegExp(`/api/v1/gavelspaces/${name.failing}$`), async (route) => {
    await gate;
    await route.continue();
  });
  await page.goto(`/gavelspaces/${name.failing}`);
  await expect(page.getByText("Loading...").first()).toBeVisible();
  await expect(pill(page)).toHaveCount(0);
  await expect(banner(page)).toHaveCount(0);
  for (const word of ["Passed", "Failed", "Pending", "nothing failed", "No quality gate"]) {
    await expect(page.locator("main")).not.toContainText(word);
  }

  release();
  await expect(pill(page)).toHaveText("Failed");
  await expect(page.getByText("Loading...")).toHaveCount(0);
});

test("overview-08 the card of failed projects does not count the runs of pull requests", async ({ page }) => {
  const listed = (await get(page.request, "/pleadings?limit=100")) as { items: { title: string; gate_result?: { passed?: boolean } | null }[] };
  expect(listed.items.some((item) => item.title === "Break it")).toBe(true);
  await page.goto(`/gavelspaces/${name.pullRequest}/pr-checks`);
  await expect(page.getByText("Break it")).toBeVisible();
  await expect(page.getByText("Failed").first()).toBeVisible();

  await openOverview(page, name.pullRequest);
  await expect(pill(page)).toHaveText("Passed");
  await expect(banner(page)).toHaveCount(0);
  await expect(page.getByTestId("gs-tab-overview")).not.toContainText("project failing");
  await expect(page.getByTestId("gs-tab-overview")).not.toContainText("projects failing");
});

test("overview-09 an absolute run that fails does not name the project nor move the trend", async ({ page }) => {
  const request = page.request;
  const key = (await page.request.get("/api/v1/gavelspaces/" + name.absolute).then((r) => r.json())) as { projects: { key?: string; project_key?: string }[] };
  const project = key.projects[0].key ?? key.projects[0].project_key!;
  const trend = async () => {
    await page.goto(`/projects/${project}`);
    await expect(page.getByText("Coverage trend")).toBeVisible();
    return page.locator("main .recharts-area-curve").evaluateAll((all) => all.map((node) => node.getAttribute("d")).join("|"));
  };
  const before = await trend();
  expect(before).toBe("M65,19L973,19");

  const id = await projectId(request, project);
  await recordRun(request, id, { sha: hex(9001), at: hoursAgo(1), absolute: true, coverage: coverageOf(10, 100), findings: [finding(project, 1)] });

  const absolutes = (await get(request, `/casefiles?project_id=${id}&limit=10`)) as { items: Record<string, unknown>[] };
  expect(absolutes.items.length).toBe(3);

  await openOverview(page, name.absolute);
  await expect(pill(page)).toHaveText("Passed");
  await expect(banner(page)).toHaveCount(0);
  await expect(page.getByTestId("gs-tab-overview")).not.toContainText("project failing");
  expect(await trend()).toBe(before);
});

test("overview-10 a project whose default branch changed says the branch of its verdict", async ({ page }) => {
  await openOverview(page, name.moved);
  await expect(strip(page, "ov-mv")).toContainText("from main: develop has no run yet");
  await page.goto(`/gavelspaces/${name.moved}/projects`);
  await expect(page.locator("tr", { hasText: "ov-mv" })).toContainText("from main: develop has no run yet");
  await page.getByRole("link", { name: /ov-mv/ }).click();
  await expect(page.getByText("from main: develop has no run yet").first()).toBeVisible();
});

test("overview-12 the 7 days chart does not draw as 0 a day that nobody measured", async ({ page }) => {
  const history = (await get(page.request, `/findings/history?gavelspace=${name.today}&days=7`)) as unknown as { items: { total_findings: number | null }[] };
  expect(history.items.map((day) => day.total_findings)).toEqual([null, null, null, null, null, null, 1]);

  await openOverview(page, name.today);
  const points = page.getByLabel("7-day findings sparkline").locator("polyline");
  await expect(points).toHaveCount(1);
  const drawn = (await points.getAttribute("points"))!.trim().split(/\s+/);
  expect(drawn).toHaveLength(1);
});

test("overview-13 the first page shows no gavelspace, project or run of another organization", async ({ page, playwright, baseURL }) => {
  const slug = `other${unique("o").replace(/[^a-z0-9]/g, "")}`.slice(0, 30);
  const email = `owner@${slug}.example`;
  await provisionOrganization(playwright, baseURL, slug, email);

  const foreign = `org2-${slug}`;
  await page.context().clearCookies();
  await signInToOrganization(page, slug, email);
  await createProject(page.request, foreign);
  await recordRun(page.request, await projectId(page.request, foreign), { sha: hex(7001), at: hoursAgo(2), ...FAILING(foreign) });
  await createGavelspace(page.request, foreign, [foreign]);

  await page.goto("/gavelspaces");
  await expect(page.locator("a", { hasText: foreign })).toContainText("1 project");
  const own = await page.locator("body").innerText();
  for (const mine of Object.values(name)) expect(own).not.toContain(mine);
  await page.goto(`/gavelspaces/${name.other}`);
  await expect(page.getByText("Gavelspace not found.")).toBeVisible();
  await expect(page.locator("body")).not.toContainText("ov-other-p");

  await page.context().clearCookies();
  await signInAsAdmin(page);
  await page.goto("/gavelspaces");
  await expect(page.locator("a", { hasText: name.other })).toBeVisible();
  expect(await page.locator("body").innerText()).not.toContain(foreign);
  await page.goto(`/gavelspaces/${foreign}`);
  await expect(page.getByText("Gavelspace not found.")).toBeVisible();
  await expect(page.locator("body")).not.toContainText(foreign + "-");
});

test("overview-14 after signing out nothing of what was seen stays in the tab", async ({ page, playwright, baseURL }) => {
  const slug = `back${unique("o").replace(/[^a-z0-9]/g, "")}`.slice(0, 30);
  const email = `owner@${slug}.example`;
  await provisionOrganization(playwright, baseURL, slug, email);

  await page.context().clearCookies();
  await signIn(page, { email: "admin@gavel.local", password: "E2eTestPass1!", name: "Administrator" });
  await page.goto(`/gavelspaces/${name.failing}`);
  await expect(pill(page)).toHaveText("Failed");
  await page.getByRole("button", { name: /log ?out|sign ?out/i }).first().click();
  await expect(page).toHaveURL(/\/login/);

  await page.route(/\/api\/v1\/sessions$/, async (route) => {
    const body = JSON.parse(route.request().postData() ?? "{}");
    await route.continue({ postData: JSON.stringify({ ...body, tenant: slug }) });
  });
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(OTHER_PASSWORD);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await expect(page.getByText("No gavelspaces yet")).toBeVisible();

  const mine = [name.failing, "ov-fail", "ov-pass-a", "Failed"];
  for (let step = 0; step < 4; step++) {
    await page.goBack().catch(() => undefined);
    await expect(page.locator("body")).toBeVisible();
    const text = await page.locator("body").innerText();
    for (const word of mine) expect(text).not.toContain(word);
  }
});

test("overview-15 a pending gavelspace names the projects without a verdict", async ({ page }) => {
  await openOverview(page, name.names);
  await expect(pill(page)).toHaveText("Pending");
  const text = await page.getByTestId("gs-tab-overview").innerText();
  expect(text).toContain("2 projects without a verdict:");
  const last = /2 projects without a verdict:([^\n]*)/.exec(text)![1];
  expect(last).toContain("Five " + name.names.replace("ov-names", "ov-five-3"));
  expect(last).toContain("Five " + name.names.replace("ov-names", "ov-five-4"));
  expect(last).not.toContain("ov-five-0");
});

test("overview-16 the 7 days chart shows the state at the end of each day, not the sum of the runs", async ({ page }) => {
  const history = (await get(page.request, `/findings/history?gavelspace=${name.days}&days=7`)) as unknown as { items: { total_findings: number | null }[] };
  const days = history.items.map((day) => day.total_findings);
  expect(days.slice(-1)).toEqual([100]);
  expect(days.filter((value) => value !== null)).toEqual([40, 40, 100]);

  await openOverview(page, name.days);
  const drawn = (await page.getByLabel("7-day findings sparkline").locator("polyline").getAttribute("points"))!
    .trim()
    .split(/\s+/)
    .map((pair) => Number(pair.split(",")[1]));
  expect(drawn.length).toBe(3);
  expect(drawn[0]).toBeCloseTo(drawn[1], 5);
  const lowest = Math.max(...drawn);
  const highest = Math.min(...drawn);
  expect(highest).toBeLessThan(lowest);
  expect((38 - lowest) / (38 - highest)).toBeCloseTo(0.4, 1);
});

test("overview-17 with only one run the card shows its figures without a change", async ({ page }) => {
  const request = page.request;
  await openOverview(page, name.first);
  const diff = page.getByTestId("overview-before-after-diff");
  await expect(diff).toHaveText("after: 1");
  await expect(diff).not.toContainText("before");
  await expect(diff).not.toContainText("→");
  await expect(page.getByTestId("gs-tab-overview")).not.toContainText("%");

  const key = (await get(request, `/gavelspaces/${name.first}`)) as unknown as { projects: { key?: string; project_key?: string }[] };
  const project = key.projects[0].key ?? key.projects[0].project_key!;
  await recordRun(request, await projectId(request, project), { sha: hex(9101), at: hoursAgo(1), coverage: coverageOf(90, 100), findings: [finding(project, 1), finding(project, 2), finding(project, 3)] });
  await page.reload();
  await expect(page.getByTestId("overview-before-after-diff")).toHaveText(/before: 1\s*→\s*after: 3/);
});

test("overview-19 each project of a gavelspace says its default branch", async ({ page }) => {
  await page.goto(`/gavelspaces/${name.branches}/projects`);
  const onMain = page.locator("tr", { hasText: "ov-onmain" });
  const onDevelop = page.locator("tr", { hasText: "ov-ondev" });
  await expect(onMain.locator("td").nth(3)).toHaveText("main");
  await expect(onDevelop.locator("td").nth(3)).toHaveText("develop");
});

test("overview-20 a gavelspace that exists and cannot be loaded is not said to be not found", async ({ page }) => {
  await page.goto(`/gavelspaces/${unique("made-up")}`);
  await expect(page.getByText("Gavelspace not found.")).toBeVisible();

  const down = await breakApi(page, new RegExp(`^/gavelspaces/${name.failing}(\\?.*)?$`), "down");
  await page.goto(`/gavelspaces/${name.failing}`);
  await expect(page.getByText("Could not load the gavelspace.")).toBeVisible();
  await expect(page.getByText("Gavelspace not found.")).toHaveCount(0);
  expect(down.calls()).toBeGreaterThan(0);
});

test("overview-21 when the session has ended the page takes the person to sign in", async ({ page }) => {
  await page.goto(`/gavelspaces/${name.failing}`);
  await expect(pill(page)).toHaveText("Failed");
  const closed = await page.request.delete("/api/v1/sessions/current");
  expect(closed.status()).toBe(204);

  await page.getByRole("link", { name: "Case Files", exact: true }).last().click();
  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByText("Your session has ended. Sign in again.")).toBeVisible();
});

test("overview-22 the card of a gavelspace is a link that opens in another tab", async ({ page, context }) => {
  await page.goto("/gavelspaces");
  const card = page.locator(`main a[href="/gavelspaces/${name.failing}"]`);
  await expect(card).toHaveCount(1);

  const [opened] = await Promise.all([context.waitForEvent("page"), card.click({ button: "middle" })]);
  await opened.waitForLoadState();
  expect(new URL(opened.url()).pathname).toBe(`/gavelspaces/${name.failing}`);
  await expect(opened.getByTestId("overview-verdict-pill")).toHaveText("Failed");
  await opened.close();

  await card.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(new RegExp(`/gavelspaces/${name.failing}$`));
});

test("overview-18 a project with one run shows no change while another with two shows its change", async ({ page, playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const space = unique("ov-trend");
  const single = unique("ov-trend-one");
  const double = unique("ov-trend-two");
  await createProject(admin, single);
  await createProject(admin, double);
  const singleId = await projectId(admin, single);
  const doubleId = await projectId(admin, double);
  await recordRun(admin, singleId, { sha: hex(9301), at: hoursAgo(3), ...FAILING(single) });
  await recordRun(admin, doubleId, { sha: hex(9302), at: hoursAgo(5), ...FAILING(double) });
  await recordRun(admin, doubleId, { sha: hex(9303), at: hoursAgo(2), coverage: coverageOf(90, 100), findings: [finding(double, 1), finding(double, 2), finding(double, 3)] });
  await createGavelspace(admin, space, [single, double]);
  await admin.dispose();

  await openOverview(page, space);
  const diffs = page.getByTestId("overview-before-after-diff");
  await expect(diffs).toHaveCount(2);
  const ofProject = (key: string) => page.locator("div").filter({ has: diffs, hasText: key }).last().getByTestId("overview-before-after-diff");
  await expect(ofProject(double)).toHaveText(/before: 1\s*→\s*after: 3/);
  await expect(ofProject(single)).toHaveText("after: 1");
  await expect(ofProject(single)).not.toContainText(/before|→|\b0\b|%/);
});

const gone = problem(500, "database is away");
const overviewPart = (page: Page) => page.getByTestId("gs-tab-overview");

test("overview-07 when only the runs cannot be loaded their part says that it failed with Try again, not nothing and not zero", async ({ page }) => {
  const breakage = await breakApi(page, /^\/casefiles\?.*gavelspace=/, gone);
  await page.goto(`/gavelspaces/${name.failing}`);
  const alert = page.getByRole("alert").filter({ hasText: "Could not load the case files." });
  await expect(alert).toBeVisible();
  await expect(alert.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(page.getByText("No case files yet")).toHaveCount(0);
  await expect(page.getByTestId("activity-feed-row")).toHaveCount(0);
  await expect(page.getByTestId("overview-last-activity")).toHaveCount(0);
  await expect(page.getByTestId("project-strip-card")).toHaveCount(3);
  await expect(banner(page)).toBeVisible();
  await expect(page.getByTestId("failing-project-card")).toHaveCount(1);
  await expect(pill(page)).toHaveText("Failed");

  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByTestId("activity-feed-row")).toHaveCount(3);
  await expect(alert).toHaveCount(0);
});

test("overview-07 when only the history cannot be loaded the chart says that it failed with Try again", async ({ page }) => {
  const breakage = await breakApi(page, /^\/findings\/history/, gone);
  await page.goto(`/gavelspaces/${name.failing}`);
  const alert = page.getByRole("alert").filter({ hasText: "Could not load the findings history." });
  await expect(alert.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(page.getByLabel("7-day findings sparkline")).toHaveCount(0);
  await expect(page.getByLabel("No activity yet")).toHaveCount(0);
  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByLabel("7-day findings sparkline")).toBeVisible();
});

test("overview-07 when the figures of the projects cannot be loaded the findings say that they failed with Try again, not 0", async ({ page }) => {
  const breakage = await breakApi(page, /^\/projects\?/, gone);
  await page.goto(`/gavelspaces/${name.unmeasured}`);
  const part = page.getByTestId("overview-findings");
  await expect(part.getByRole("alert")).toContainText("Could not load the findings of the projects.");
  await expect(part.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(part).not.toContainText(/\b0\b/);
  await expect(page.getByTestId("overview-findings-total")).toHaveCount(0);

  await breakage.fix();
  await part.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByTestId("overview-findings-total")).toContainText("10 findings");
});

test("overview-07 when the reasons of a failing project cannot be loaded its card says that they failed with Try again", async ({ page }) => {
  await page.goto(`/gavelspaces/${name.failing}`);
  await expect(page.getByTestId("failing-project-card")).toHaveCount(1);
  await expect(page.getByTestId("failing-project-card")).toContainText("code_quality");

  const breakage = await breakApi(page, /^\/casefiles\/[0-9a-f-]{36}$/, gone);
  await page.goto(`/gavelspaces/${name.failing}`);
  const card = page.getByTestId("failing-project-card");
  await expect(card).toHaveCount(1);
  await expect(card.getByRole("alert")).toContainText("Could not load the reasons it failed.");
  await expect(card.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(card).not.toContainText("code_quality");

  await breakage.fix();
  await card.getByRole("button", { name: "Try again" }).click();
  await expect(card).toContainText("code_quality");
  await expect(card.getByRole("alert")).toHaveCount(0);
});

test("overview-07 when the runs of a failing project cannot be loaded its card says that they failed with Try again", async ({ page }) => {
  const breakage = await breakApi(page, /^\/casefiles\?.*project_id=/, gone);
  await page.goto(`/gavelspaces/${name.failing}`);
  const alert = page.getByRole("alert").filter({ hasText: /Could not load the case files of/ });
  await expect(alert.getByRole("button", { name: "Try again" })).toBeVisible();
  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByTestId("failing-project-card")).toHaveCount(1);
});

test("overview-07 a failing project whose followed branch changed still shows its card, from the branch of its verdict", async ({ page }) => {
  await openOverview(page, name.movedFailing);
  await expect(pill(page)).toHaveText("Failed");
  const card = page.getByTestId("failing-project-card");
  await expect(card).toHaveCount(1);
  await expect(card).toContainText("main");
  await expect(card).toContainText("code_quality");
});

test("overview-11 next to the findings it says which projects were not measured, and which were never analysed", async ({ page }) => {
  await openOverview(page, name.unmeasured);
  const part = page.getByTestId("overview-findings");
  await expect(page.getByTestId("overview-findings-total")).toContainText("10 findings");
  await expect(part.getByTestId("overview-findings-unseen")).toContainText(`1 project not measured: ${blindKey("one")}`);
  await expect(part.getByTestId("overview-findings-unseen")).toContainText(`1 project not analysed yet: ${neverKey}`);
  await expect(part.getByLabel("7-day findings sparkline")).toBeVisible();
  await expect(part.getByTestId("overview-findings-unseen")).not.toContainText(`not measured: ${neverKey}`);

  await openOverview(page, name.manyBlind);
  await expect(page.getByTestId("overview-findings-total")).toContainText("10 findings");
  await expect(page.getByTestId("overview-findings-unseen")).toContainText(
    `4 projects not measured: ${blindKey("a")}, ${blindKey("b")}, ${blindKey("c")} and 1 more`,
  );
});

test("overview-11 when no project was measured the total is not 0 and a gavelspace where all were measured says nothing", async ({ page }) => {
  await openOverview(page, name.allBlind);
  await expect(page.getByTestId("overview-findings-total")).toContainText("Findings not measured");
  await expect(page.getByTestId("overview-findings")).not.toContainText(/\b0 findings/);
  await expect(page.getByTestId("overview-findings-unseen")).toContainText("1 project not measured");

  await openOverview(page, name.days);
  await expect(page.getByTestId("overview-findings-total")).toContainText("100 findings");
  await expect(page.getByTestId("overview-findings-unseen")).toHaveCount(0);
  await expect(overviewPart(page)).not.toContainText("not measured");
});
