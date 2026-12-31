import { execFileSync } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, type PlaywrightWorkerArgs, type APIRequestContext, type APIResponse, type Page, type Route } from "@playwright/test";
import { ADMIN_EMAIL, E2E_PASSWORD } from "./fixtures";

export const RULES = [
  {
    subtype: "code_quality",
    strategy: { type: "count_by_severity", count_by_severity: { max_error: 0, max_warning: 3, max_note: 9 } },
  },
  { subtype: "coverage", strategy: { type: "min_percentage", min_percentage: { min: 80 } } },
];

export const PASSWORD = "Temporary1!";
export const OWN_PASSWORD = "Personal1!";

export const SEED = Date.now().toString(36);

export function unique(label: string): string {
  return `${label}-${SEED}`;
}

export type Body = Record<string, unknown>;

export async function must(response: APIResponse, want: number[] = [200, 201, 204]): Promise<unknown> {
  const body = await response.text();
  expect(want, `${response.url()} answered ${response.status()}: ${body}`).toContain(response.status());
  return body ? JSON.parse(body) : {};
}

export async function signInAsAdmin(page: Page): Promise<void> {
  await must(
    await page.request.post("/api/v1/sessions", { data: { email: ADMIN_EMAIL, password: E2E_PASSWORD } }),
  );
}

export async function post(request: APIRequestContext, path: string, data: unknown = {}, want?: number[]) {
  return (await must(await request.post(`/api/v1${path}`, { data }), want)) as Body;
}

export async function put(request: APIRequestContext, path: string, data: unknown) {
  return (await must(await request.put(`/api/v1${path}`, { data }))) as Body;
}

export async function get(request: APIRequestContext, path: string) {
  return (await must(await request.get(`/api/v1${path}`))) as Body;
}

export async function createProject(
  request: APIRequestContext,
  key: string,
  options: { name?: string; rules?: unknown[] | null } = {},
): Promise<string> {
  await post(request, "/projects", { key, name: options.name ?? key, target_pattern: `//${key}/...` }, [201]);
  const rules = options.rules === undefined ? RULES : options.rules;
  if (rules) await post(request, `/projects/${encodeURIComponent(key)}/quality-gate`, { rules });
  return (await get(request, `/projects/${encodeURIComponent(key)}`)).id as string;
}

export async function adminContext(playwright: PlaywrightWorkerArgs["playwright"], baseURL: string | undefined) {
  const admin = await playwright.request.newContext({ baseURL });
  await post(admin, "/sessions", { email: ADMIN_EMAIL, password: E2E_PASSWORD });
  return admin;
}

export async function removeGavelspace(
  playwright: PlaywrightWorkerArgs["playwright"],
  baseURL: string | undefined,
  name: string,
) {
  const admin = await adminContext(playwright, baseURL);
  await must(await admin.delete(`/api/v1/gavelspaces/${encodeURIComponent(name)}`));
  await admin.dispose();
}

export async function createGavelspace(request: APIRequestContext, name: string, projectKeys: string[]) {
  await post(request, "/gavelspaces", { name }, [201]);
  await post(request, `/gavelspaces/${encodeURIComponent(name)}/declaration`, { project_keys: projectKeys });
}

export function finding(key: string, n: number, over: Record<string, unknown> = {}) {
  return {
    tool: "golangci-lint",
    rule_id: "errcheck",
    severity: "error",
    file_path: `services/${key}/internal/Handler_${n}.go`,
    line: 10 + n,
    message: `Error return value of tx.Commit is not checked (${key} ${n})`,
    fingerprint: `fp-${key}-${n}`,
    ...over,
  };
}

export const coverageOf = (covered: number, total: number) => ({ total_lines: total, covered_lines: covered });

export interface RunOptions {
  sha: string;
  branch?: string;
  at?: string;
  absolute?: boolean;
  findings?: unknown[];
  coverage?: unknown;
  failures?: unknown[] | null;
  scope?: { pattern: string; excludes?: string[] };
  open?: boolean;
  tests?: string;
  gap?: string;
}

export const hex = (n: number) =>
  `${(n * 2654435761 >>> 0).toString(16).padStart(8, "0")}${(n * 40503 >>> 0).toString(16).padStart(8, "0")}0123456789abcdef01234567`;

export const hoursAgo = (hours: number) => new Date(Date.now() - hours * 3600e3).toISOString();

export async function recordRun(request: APIRequestContext, projectId: string, options: RunOptions): Promise<string> {
  const collected = new Date().toISOString();
  const created = await post(
    request,
    "/casefiles",
    {
      project_id: projectId,
      commit_sha: options.sha,
      branch: options.branch ?? "main",
      started_at: options.at,
      fresh_evaluation: options.absolute,
      scope: options.scope,
    },
    [201],
  );
  const id = created.case_file_id as string;
  if (options.findings) {
    await post(request, `/casefiles/${id}/evidence`, {
      subtype: "code_quality",
      source: "golangci-lint",
      collected_at: collected,
      findings: options.findings,
    });
  }
  if (options.coverage) {
    await post(request, `/casefiles/${id}/evidence`, {
      subtype: "coverage",
      source: "bazel",
      collected_at: collected,
      coverage: options.coverage,
    });
  }
  if (options.failures !== null) {
    await post(request, `/casefiles/${id}/evidence`, {
      subtype: "tool_execution",
      source: "e2e",
      collected_at: collected,
      tool_execution: { failures: options.failures ?? [] },
    });
  }
  if (!options.open) {
    await post(request, `/casefiles/${id}/finalize`, { tests: options.tests ?? "passed", coverage_gap: options.gap });
  }
  return id;
}

export async function createPleading(
  request: APIRequestContext,
  projectKey: string,
  number: number,
  title: string,
  sha: string,
  branch: string,
) {
  return post(
    request,
    `/projects/${projectKey}/pleadings`,
    {
      number,
      title,
      petitioner: "ana",
      source_branch: branch,
      target_branch: "main",
      commit_sha: sha,
      run_branch: branch,
    },
    [200, 201],
  );
}

export interface Person {
  email: string;
  name: string;
  password: string;
}

export async function createPerson(
  request: APIRequestContext,
  label: string,
  role: "viewer" | "maintainer" | "admin" = "maintainer",
): Promise<Person> {
  const email = `${unique(label)}@gavel.local`;
  const name = `Person ${label}`;
  await post(request, "/admin/users", { email, display_name: name, role, password: PASSWORD }, [201]);
  return { email, name, password: PASSWORD };
}

export async function createPersonWithOwnPassword(
  admin: APIRequestContext,
  playwright: PlaywrightWorkerArgs["playwright"],
  baseURL: string | undefined,
  label: string,
  role: "viewer" | "maintainer" | "admin" = "maintainer",
): Promise<Person> {
  const person = await createPerson(admin, label, role);
  const own = await playwright.request.newContext({ baseURL });
  try {
    await post(own, "/sessions", { email: person.email, password: person.password });
    await post(own, "/me/password", { current_password: person.password, new_password: OWN_PASSWORD }, [204]);
  } finally {
    await own.dispose();
  }
  return { ...person, password: OWN_PASSWORD };
}

export async function signIn(page: Page, person: Person): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("Email").fill(person.email);
  await page.getByLabel("Password").fill(person.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).not.toHaveURL(/\/login/);
}

export const problem = (status: number, detail: string) => ({
  status,
  contentType: "application/problem+json",
  body: JSON.stringify({
    type: "about:blank",
    title: status === 500 ? "Internal Server Error" : "Error",
    status,
    detail,
  }),
});

export type Failure = ReturnType<typeof problem> | "down";

export interface Breakage {
  fix: () => Promise<void>;
  calls: () => number;
}

export async function breakApi(page: Page, matches: RegExp, failure: Failure): Promise<Breakage> {
  let calls = 0;
  const handler = async (route: Route) => {
    const url = new URL(route.request().url());
    const path = url.pathname.replace("/api/v1", "") + url.search;
    if (!matches.test(path)) return route.continue();
    calls++;
    if (failure === "down") return route.abort("connectionrefused");
    return route.fulfill(failure);
  };
  await page.route("**/api/v1/**", handler);
  return {
    fix: () => page.unroute("**/api/v1/**", handler),
    calls: () => calls,
  };
}

export function consoleErrors(page: Page): string[] {
  const seen: string[] = [];
  page.on("pageerror", (error) => seen.push(`pageerror ${error.message}`));
  page.on("console", (message) => {
    if (message.type() === "error") seen.push(`console ${message.text()} at ${message.location().url}`);
  });
  return seen;
}

export function storedBeforeAsIncomplete(run: string, detail: string): void {
  const container = process.env.E2E_PG_CONTAINER ?? "gavel-e2e-postgres";
  for (const statement of [
    `UPDATE casefiles SET verdict_outcome = 'pass' WHERE id = '${run}'`,
    `UPDATE rulings SET passed = 1, state = 'incomplete', detail = '${detail}' WHERE casefile_id = '${run}' AND subtype = 'tool_execution'`,
  ]) {
    execFileSync("podman", ["exec", container, "psql", "-U", "gavel", "-d", "gaveltest", "-v", "ON_ERROR_STOP=1", "-c", statement], { stdio: "pipe" });
  }
}

const SERVER_BINARY = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../../bazel-bin/apps/server/cmd/gavel-server/gavel-server_/gavel-server");
const DATABASE_URL = process.env.E2E_DATABASE_URL ?? "postgres://gavel:gavel@localhost:5433/gaveltest?sslmode=disable";
const FIRST_PASSWORD = "Provisioned1!";
const OWN_PASSWORD_OF_ORGANIZATION = "Provisioned2!";

export async function provisionOrganization(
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
  await post(request, "/me/password", { current_password: FIRST_PASSWORD, new_password: OWN_PASSWORD_OF_ORGANIZATION }, [204]);
  await post(request, "/sessions", { tenant: slug, email, password: OWN_PASSWORD_OF_ORGANIZATION });
  return request;
}
