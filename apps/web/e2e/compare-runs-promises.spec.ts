import { createHash } from "crypto";
import type { Page } from "@playwright/test";
import { test, expect } from "./fixtures";
import {
  adminContext,
  coverageOf,
  createProject,
  get,
  hex,
  hoursAgo,
  problem,
  provisionOrganization,
  recordRun,
  signInAsAdmin,
  unique,
} from "./support";

interface Seen {
  file: string;
  line: number;
  message: string;
  rule?: string;
}

const seen = (file: string, line: number, message: string, rule = "errcheck"): Seen => ({ file, line, message, rule });

const asFinding = (s: Seen) => ({
  tool: "golangci-lint",
  rule_id: s.rule ?? "errcheck",
  severity: "error",
  file_path: s.file,
  line: s.line,
  message: s.message,
  fingerprint: createHash("sha1").update(`golangci-lint|${s.rule ?? "errcheck"}|${s.file}|${s.line}`).digest("hex"),
});

const A = seen("pay/alpha.go", 11, "alpha is not checked");
const B = seen("pay/bravo.go", 12, "bravo is not checked");
const C = seen("pay/charlie.go", 13, "charlie is not checked");

const ids: Record<string, string> = {};
const key = {
  scene: unique("cmp-scene"),
  big: unique("cmp-big"),
  cover: unique("cmp-cover"),
  twin: unique("cmp-twin"),
  gone: unique("cmp-gone"),
  blind: unique("cmp-blind"),
  partial: unique("cmp-partial"),
  scopes: unique("cmp-scopes"),
  other: unique("cmp-other"),
};
const UNKNOWN_SCOPE = "Not known what it looked at";

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const scene = await createProject(admin, key.scene);
  ids.base = await recordRun(admin, scene, { sha: hex(1), at: hoursAgo(5), findings: [A, B].map(asFinding) });
  ids.compared = await recordRun(admin, scene, {
    sha: hex(2),
    branch: "feature/other",
    at: hoursAgo(4),
    findings: [B, C].map(asFinding),
  });

  const big = await createProject(admin, key.big);
  const many = Array.from({ length: 250 }, (_, n) => asFinding(seen(`big/file_${n}.go`, n + 1, `big finding ${n}`)));
  ids.bigFirst = await recordRun(admin, big, { sha: hex(3), at: hoursAgo(5), findings: many });
  ids.bigSecond = await recordRun(admin, big, { sha: hex(4), at: hoursAgo(4), findings: many });

  const cover = await createProject(admin, key.cover);
  ids.covered = await recordRun(admin, cover, { sha: hex(5), at: hoursAgo(5), findings: [asFinding(A)], coverage: coverageOf(80, 100) });
  ids.uncovered = await recordRun(admin, cover, { sha: hex(6), at: hoursAgo(4), findings: [asFinding(B)] });

  const twin = await createProject(admin, key.twin);
  ids.twinOne = await recordRun(admin, twin, { sha: hex(7), at: hoursAgo(5), findings: [asFinding(seen("pay/one.go", 5, "same rule"))] });
  ids.twinTwo = await recordRun(admin, twin, { sha: hex(8), at: hoursAgo(4), findings: [asFinding(seen("pay/two.go", 5, "same rule"))] });

  const gone = await createProject(admin, key.gone);
  ids.replaced = await recordRun(admin, gone, { sha: hex(9), at: hoursAgo(6), findings: [asFinding(A)] });
  ids.replacing = await recordRun(admin, gone, { sha: hex(9), at: hoursAgo(5), findings: [asFinding(A)] });

  const blind = await createProject(admin, key.blind);
  ids.blind = await recordRun(admin, blind, { sha: hex(10), at: hoursAgo(4), coverage: coverageOf(90, 100), failures: null });

  const partial = await createProject(admin, key.partial);
  ids.partial = await recordRun(admin, partial, {
    sha: hex(11),
    at: hoursAgo(3),
    findings: [asFinding(B)],
    coverage: coverageOf(95, 100),
    failures: [{ tool: "semgrep", reason: "exit status 2: out of memory", degraded: true }],
  });
  ids.partialOpen = await recordRun(admin, partial, { sha: hex(12), at: hoursAgo(2), findings: [asFinding(B)], open: true });

  const scopes = await createProject(admin, key.scopes);
  ids.wide = await recordRun(admin, scopes, { sha: hex(13), at: hoursAgo(5), findings: [asFinding(A)], scope: { pattern: "//app/..." } });
  ids.narrow = await recordRun(admin, scopes, {
    sha: hex(14),
    at: hoursAgo(4),
    findings: [asFinding(A)],
    scope: { pattern: "//app/api/...", excludes: ["//app/api/gen/..."] },
  });
  ids.narrowTwin = await recordRun(admin, scopes, {
    sha: hex(15),
    at: hoursAgo(3),
    findings: [asFinding(A)],
    scope: { pattern: "//app/api/...", excludes: ["//app/api/gen/..."] },
  });
  ids.unscoped = await recordRun(admin, scopes, { sha: hex(16), at: hoursAgo(2), findings: [asFinding(A)] });

  const other = await createProject(admin, key.other);
  ids.otherProject = await recordRun(admin, other, { sha: hex(17), at: hoursAgo(2), findings: [asFinding(C)] });
  await admin.dispose();
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

const diffUrl = (base: string, compared: string) => `/casefiles/${base}/diff/${compared}`;

const total = (page: Page, label: string) =>
  page
    .locator("div.rounded-xl")
    .filter({ hasText: new RegExp(`^${label}\\s*\\d+$`) })
    .locator("p");

const group = (page: Page, title: string) =>
  page.locator("div.rounded-xl").filter({ hasText: new RegExp(`^${title}`) });

const rowsOf = (page: Page, title: string) => group(page, title).locator("div.divide-y > div");

async function openDiff(page: Page, base: string, compared: string) {
  await page.goto(diffUrl(base, compared));
  await expect(total(page, "In both")).toBeVisible();
}

test("compare-runs-01 a finding only the first run has is alone under Only in the base run", async ({ page }) => {
  const first = (await get(page.request, `/findings?casefile_id=${ids.base}&limit=10`)) as { items: { message: string }[] };
  expect(first.items.map((f) => f.message).sort()).toEqual([A.message, B.message]);
  await openDiff(page, ids.base, ids.compared);
  await expect(total(page, "Only in the base run")).toHaveText("1");
  const rows = rowsOf(page, "Findings only in the base run");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText(A.message);
  await expect(rows.first()).toContainText(`${A.file}:${A.line}`);
  await expect(group(page, "Findings only in the compare run")).not.toContainText(A.message);
  await expect(group(page, "Findings in both runs")).not.toContainText(A.message);
});

test("compare-runs-02 a finding only the second run has is alone under Only in the compare run", async ({ page }) => {
  await openDiff(page, ids.base, ids.compared);
  await expect(total(page, "Only in the compare run")).toHaveText("1");
  const rows = rowsOf(page, "Findings only in the compare run");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText(C.message);
  await expect(rows.first()).toContainText(`${C.file}:${C.line}`);
  await expect(group(page, "Findings only in the base run")).not.toContainText(C.message);
  await expect(group(page, "Findings in both runs")).not.toContainText(C.message);
});

test("compare-runs-03 a finding both runs have is under In both, once", async ({ page }) => {
  await openDiff(page, ids.base, ids.compared);
  await expect(total(page, "In both")).toHaveText("1");
  const rows = rowsOf(page, "Findings in both runs");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText(B.message);
  await expect(page.getByText(B.message)).toHaveCount(1);
  await expect(group(page, "Findings only in the base run")).not.toContainText(B.message);
  await expect(group(page, "Findings only in the compare run")).not.toContainText(B.message);
});

test("compare-runs-04 the comparison of two branches never calls a finding new, added, fixed or resolved", async ({ page }) => {
  const first = (await get(page.request, `/casefiles/${ids.base}`)) as { branch: string };
  const second = (await get(page.request, `/casefiles/${ids.compared}`)) as { branch: string };
  expect([first.branch, second.branch]).toEqual(["main", "feature/other"]);
  await openDiff(page, ids.base, ids.compared);
  await expect(rowsOf(page, "Findings only in the compare run")).toHaveCount(1);
  await expect(rowsOf(page, "Findings only in the base run")).toHaveCount(1);
  const words = /\b(new|newly|added|adds|fixed|fixes|resolved|introduced|removed|gone)\b/i;
  const main = await page.locator("main").innerText();
  expect(main).toContain("Only in the base run");
  expect(main).not.toMatch(words);
});

test("compare-runs-05 two runs with the same 250 findings have 250 in both and nothing in only one", async ({ page }) => {
  const listed = (await get(page.request, `/findings?casefile_id=${ids.bigSecond}&limit=200`)) as { items: unknown[] };
  expect(listed.items).toHaveLength(200);
  await openDiff(page, ids.bigFirst, ids.bigSecond);
  await expect(total(page, "In both")).toHaveText("250");
  await expect(total(page, "Only in the base run")).toHaveText("0");
  await expect(total(page, "Only in the compare run")).toHaveText("0");
  await expect(group(page, "Findings in both runs").locator("span").filter({ hasText: /^250$/ })).toHaveCount(1);
  await expect(rowsOf(page, "Findings only in the base run")).toHaveCount(0);
  await expect(rowsOf(page, "Findings only in the compare run")).toHaveCount(0);
});

test("compare-runs-11 when the findings of the second run cannot be loaded the page shows no comparison and offers Try again", async ({ page }) => {
  let failing = true;
  await page.route(new RegExp(`/api/v1/findings\\?.*${ids.compared}`), async (route) => {
    if (failing) return route.fulfill(problem(500, "database is away"));
    return route.continue();
  });
  await page.goto(diffUrl(ids.base, ids.compared));
  await expect(page.getByText("Could not load the findings to compare")).toBeVisible();
  await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(page.getByText("Only in the base run")).toHaveCount(0);
  await expect(page.getByText("In both")).toHaveCount(0);
  await expect(page.getByText(A.message)).toHaveCount(0);
  await expect(page.getByText(B.message)).toHaveCount(0);

  failing = false;
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(total(page, "In both")).toHaveText("1");
  await expect(total(page, "Only in the base run")).toHaveText("1");
  await expect(page.getByText("Could not load the findings to compare")).toHaveCount(0);
});

test("compare-runs-13 a run at 80% against one without coverage shows no change of coverage", async ({ page }) => {
  const run = (await get(page.request, `/casefiles/${ids.covered}`)) as Record<string, unknown>;
  expect(JSON.stringify(run)).toMatch(/80/);
  const bare = (await get(page.request, `/casefiles/${ids.uncovered}`)) as Record<string, unknown>;
  expect(JSON.stringify(bare)).not.toMatch(/"covered_lines":\s*[1-9]/);
  await openDiff(page, ids.covered, ids.uncovered);
  await expect(total(page, "Only in the base run")).toHaveText("1");
  await expect(total(page, "Only in the compare run")).toHaveText("1");
  const main = await page.locator("main").innerText();
  expect(main).not.toMatch(/coverage|points|pts|%|\b80\b|-80/i);
});

test("compare-runs-15 the same rule broken in two files, one in each run, is two findings and none in both", async ({ page }) => {
  await openDiff(page, ids.twinOne, ids.twinTwo);
  await expect(total(page, "In both")).toHaveText("0");
  await expect(total(page, "Only in the base run")).toHaveText("1");
  await expect(total(page, "Only in the compare run")).toHaveText("1");
  await expect(rowsOf(page, "Findings only in the base run").first()).toContainText("pay/one.go:5");
  await expect(rowsOf(page, "Findings only in the compare run").first()).toContainText("pay/two.go:5");
  await expect(group(page, "Findings in both runs")).toContainText("No findings in both runs");
});

test("compare-runs-16 while the findings are arriving the page says that it is loading and never that there are no differences", async ({ page }) => {
  let release: () => void = () => {};
  const gate = new Promise<void>((resolve) => (release = resolve));
  await page.route(new RegExp(`/api/v1/findings\\?.*${ids.compared}`), async (route) => {
    await gate;
    await route.continue();
  });
  await page.goto(diffUrl(ids.base, ids.compared));
  await expect(page.getByText("Loading...").first()).toBeVisible();
  await expect(page.getByText("No findings in both runs")).toHaveCount(0);
  await expect(page.getByText("No findings only in")).toHaveCount(0);
  await expect(page.getByText("In both")).toHaveCount(0);
  await expect(page.getByText("Only in the base run")).toHaveCount(0);

  release();
  await expect(total(page, "In both")).toHaveText("1");
  await expect(total(page, "Only in the base run")).toHaveText("1");
  await expect(page.getByText("Loading...")).toHaveCount(0);
});

const head = (page: Page, side: "base" | "compare") => page.getByTestId(`compare-run-${side}`);

async function openHeads(page: Page, base: string, compared: string) {
  await page.goto(diffUrl(base, compared));
  await expect(head(page, "base")).toBeVisible();
  await expect(head(page, "compare")).toBeVisible();
}

test("compare-runs-06 a run that is no longer there is named and nothing is counted for it", async ({ page }) => {
  const gone = await page.request.get(`/api/v1/casefiles/${ids.replaced}`);
  expect(gone.status()).toBe(404);
  expect((await page.request.get(`/api/v1/casefiles/${ids.replacing}`)).status()).toBe(200);

  await page.goto(diffUrl(ids.base, ids.replaced));
  const missing = page.getByTestId("compare-run-missing");
  await expect(missing).toHaveCount(1);
  await expect(missing).toContainText(`#${ids.replaced.slice(0, 8)}`);
  await expect(missing).toContainText("compare run");
  await expect(missing).toContainText("no longer there");
  await expect(page.getByText(`#${ids.base.slice(0, 8)}`)).toHaveCount(0);
  for (const said of ["Only in the base run", "Only in the compare run", "In both", "Could not load", "Try again"]) {
    await expect(page.getByText(said)).toHaveCount(0);
  }
  await expect(page.getByText(/No findings/)).toHaveCount(0);
  await expect(page.locator("main")).not.toContainText(/\b0\b/);

  await page.goto(diffUrl(ids.replaced, ids.compared));
  await expect(page.getByTestId("compare-run-missing")).toContainText(`#${ids.replaced.slice(0, 8)}`);
  await expect(page.getByTestId("compare-run-missing")).toContainText("base run");

  await page.goto(diffUrl(ids.replaced, ids.replaced.replace(/^./, "f")));
  await expect(page.getByTestId("compare-run-missing")).toHaveCount(2);

  await openDiff(page, ids.replacing, ids.compared);
  await expect(page.getByTestId("compare-run-missing")).toHaveCount(0);
});

test("compare-runs-06 a failure that is not a 404 keeps the error with Try again, for the run itself and for its findings", async ({ page }) => {
  let failing = true;
  await page.route(new RegExp(`/api/v1/casefiles/${ids.compared}$`), async (route) => {
    if (failing) return route.fulfill(problem(500, "database is away"));
    return route.continue();
  });
  await page.goto(diffUrl(ids.base, ids.compared));
  await expect(page.getByText("Could not load the findings to compare")).toBeVisible();
  await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(page.getByTestId("compare-run-missing")).toHaveCount(0);
  await expect(page.getByText("no longer there")).toHaveCount(0);
  failing = false;
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(total(page, "In both")).toHaveText("1");
});

test("compare-runs-12 a run of another organization is the same page as one that is not there, and none of it is shown", async ({ page, playwright, baseURL }) => {
  const other = await provisionOrganization(playwright, baseURL, "cmp12");
  const foreignKey = unique("cmp12-foreign");
  const foreignProject = await createProject(other, foreignKey);
  const foreignFinding = seen("secret/ledger.go", 99, "secret finding of another organization");
  const foreign = await recordRun(other, foreignProject, { sha: hex(9912), at: hoursAgo(2), findings: [asFinding(foreignFinding)] });
  await other.dispose();

  const asSeen = async (target: string) => {
    await page.goto(diffUrl(ids.base, target));
    await expect(page.getByTestId("compare-run-missing")).toBeVisible();
    return (await page.locator("main").innerText()).replaceAll(target.slice(0, 8), "<id>");
  };
  const foreignPage = await asSeen(foreign);
  const madeUp = await asSeen("00000000-0000-4000-8000-000000000012");
  expect(foreignPage).toBe(madeUp);
  expect(foreignPage).toContain("no longer there");
  const body = await page.locator("body").innerText();
  for (const secret of [foreignKey, foreignFinding.message, foreignFinding.file, hex(9912).slice(0, 7)]) {
    expect(body).not.toContain(secret);
  }
  await expect(page.getByText("Only in the base run")).toHaveCount(0);

  await page.goto(diffUrl(foreign, ids.base));
  await expect(page.getByTestId("compare-run-missing")).toContainText("base run");
  expect(await page.locator("body").innerText()).not.toContain(foreignFinding.message);
});

test("compare-runs-07 a run where nobody looked for findings is not compared as one with none", async ({ page }) => {
  const blind = (await get(page.request, `/casefiles/${ids.blind}`)) as { total_findings: number | null };
  expect(blind.total_findings).toBeNull();
  const seenRun = (await get(page.request, `/casefiles/${ids.base}`)) as { total_findings: number | null };
  expect(seenRun.total_findings).toBe(2);

  await openHeads(page, ids.base, ids.blind);
  await expect(page.getByTestId("compare-run-unmeasured")).toHaveCount(1);
  await expect(page.getByTestId("compare-run-unmeasured")).toContainText("Nobody looked for findings in the compare run");
  for (const said of ["Only in the base run", "Only in the compare run", "In both", "No findings only in", "No findings in both"]) {
    await expect(page.getByText(said)).toHaveCount(0);
  }
  await expect(page.getByText(A.message)).toHaveCount(0);

  await openHeads(page, ids.blind, ids.base);
  await expect(page.getByTestId("compare-run-unmeasured")).toContainText("Nobody looked for findings in the base run");
  await expect(page.getByText("Only in the compare run")).toHaveCount(0);

  await openHeads(page, ids.blind, ids.blind);
  await expect(page.getByTestId("compare-run-unmeasured")).toHaveCount(2);

  await openDiff(page, ids.base, ids.compared);
  await expect(page.getByTestId("compare-run-unmeasured")).toHaveCount(0);
});

test("compare-runs-08 a run that analysed only part is warned next to that run and the complete one is not", async ({ page }) => {
  await openHeads(page, ids.base, ids.partial);
  await expect(head(page, "compare")).toContainText("Incomplete");
  await expect(head(page, "compare")).toContainText("may be not seen");
  await expect(head(page, "compare")).toContainText("semgrep");
  await expect(head(page, "base")).not.toContainText("Incomplete");
  await expect(head(page, "base")).not.toContainText("may be not seen");

  await openHeads(page, ids.partial, ids.base);
  await expect(head(page, "base")).toContainText("may be not seen");
  await expect(head(page, "compare")).not.toContainText("may be not seen");

  await openHeads(page, ids.base, ids.compared);
  await expect(page.getByText("may be not seen")).toHaveCount(0);
});

test("compare-runs-09 two runs of different parts say what each looked at, the same part is said once and no part is not known", async ({ page }) => {
  await openHeads(page, ids.wide, ids.narrow);
  await expect(head(page, "base")).toContainText("//app/...");
  await expect(head(page, "base")).not.toContainText("//app/api/...");
  await expect(head(page, "compare")).toContainText("//app/api/...");
  await expect(head(page, "compare")).toContainText("excluding //app/api/gen/...");

  await openHeads(page, ids.narrow, ids.narrowTwin);
  await expect(page.getByText("//app/api/...", { exact: true })).toHaveCount(1);
  await expect(page.getByTestId("compare-same-scope")).toContainText("Both looked at");

  await openHeads(page, ids.wide, ids.unscoped);
  await expect(head(page, "base")).toContainText("//app/...");
  await expect(head(page, "compare")).toContainText(UNKNOWN_SCOPE);
  await expect(head(page, "compare")).not.toContainText("//");

  await openHeads(page, ids.unscoped, ids.unscoped);
  await expect(page.getByText(UNKNOWN_SCOPE)).toHaveCount(1);
  await expect(page.locator("main")).not.toContainText("//...");
});

test("compare-runs-10 a run without a verdict yet says that it is not finished, next to that run", async ({ page }) => {
  await openHeads(page, ids.partial, ids.partialOpen);
  await expect(head(page, "compare")).toContainText("Not finished");
  await expect(head(page, "base")).not.toContainText("Not finished");

  await openHeads(page, ids.partialOpen, ids.partial);
  await expect(head(page, "base")).toContainText("Not finished");
  await expect(head(page, "compare")).not.toContainText("Not finished");

  await openHeads(page, ids.base, ids.compared);
  await expect(page.getByText("Not finished")).toHaveCount(0);
});

test("compare-runs-14 the head says the project, the commit and the branch of each run, and when the projects differ", async ({ page }) => {
  await openHeads(page, ids.base, ids.compared);
  await expect(head(page, "base")).toContainText(key.scene);
  await expect(head(page, "base")).toContainText(hex(1).slice(0, 7));
  await expect(head(page, "base")).toContainText("main");
  await expect(head(page, "compare")).toContainText(key.scene);
  await expect(head(page, "compare")).toContainText(hex(2).slice(0, 7));
  await expect(head(page, "compare")).toContainText("feature/other");
  await expect(page.getByTestId("compare-different-projects")).toHaveCount(0);

  await openHeads(page, ids.base, ids.otherProject);
  await expect(head(page, "base")).toContainText(key.scene);
  await expect(head(page, "compare")).toContainText(key.other);
  await expect(page.getByTestId("compare-different-projects")).toContainText(key.scene);
  await expect(page.getByTestId("compare-different-projects")).toContainText(key.other);
});
