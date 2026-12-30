import { execFileSync } from "child_process";
import path from "path";
import { fileURLToPath } from "url";
import type { APIRequestContext, Page, PlaywrightWorkerArgs } from "@playwright/test";
import { test, expect } from "./fixtures";
import {
  adminContext,
  breakApi,
  createGavelspace,
  createPersonWithOwnPassword,
  createProject,
  get,
  post,
  removeGavelspace,
  signIn,
  signInAsAdmin,
  unique,
} from "./support";

const SERVER_BINARY = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../../bazel-bin/apps/server/cmd/gavel-server/gavel-server_/gavel-server");
const DATABASE_URL = process.env.E2E_DATABASE_URL ?? "postgres://gavel:gavel@localhost:5433/gaveltest?sslmode=disable";
const FIRST_PASSWORD = "Provisioned1!";
const OWN_PASSWORD = "Provisioned2!";

interface Organization {
  slug: string;
  email: string;
  request: APIRequestContext;
}

async function provisionOrganization(
  playwright: PlaywrightWorkerArgs["playwright"],
  baseURL: string | undefined,
  label: string,
): Promise<Organization> {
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
  return { slug, email, request };
}

async function signInToOrganization(page: Page, organization: Organization): Promise<void> {
  await post(page.request, "/sessions", { tenant: organization.slug, email: organization.email, password: OWN_PASSWORD });
}

const links = (page: Page) => page.locator('main a[href^="/gavelspaces/"]');

async function openFromList(page: Page, name: string): Promise<void> {
  await page.goto("/gavelspaces");
  await expect(links(page).first()).toBeVisible();
  const card = page.locator("main a").filter({ has: page.getByText(name, { exact: true }) });
  for (let attempt = 0; attempt < 5 && (await card.count()) === 0; attempt++) {
    await page.getByRole("button", { name: "Load more" }).click();
  }
  await card.first().click();
}

const SPECIAL_NAMES = [
  { name: `100% Rust ${unique("pct")}`, project: unique("gs23-percent") },
  { name: `a%41${unique("enc")}`, project: unique("gs23-encoded") },
  { name: `team/${unique("app")}`, project: unique("gs23-slash") },
];
const PLAIN = { name: unique("gs24-cancel"), project: unique("gs24-cancel-project") };
const CONFIRMED = { name: unique("gs24-confirm"), project: unique("gs24-confirm-project") };
const ROLES = { name: unique("gs25"), project: unique("gs25-project") };
const LISTED = { name: unique("gs27"), project: unique("gs27-project") };

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  for (const { name, project } of [...SPECIAL_NAMES, PLAIN, CONFIRMED, ROLES, LISTED]) {
    await createProject(admin, project);
    await createGavelspace(admin, name, [project]);
  }
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  for (const { name } of [...SPECIAL_NAMES, PLAIN, ROLES, LISTED]) await removeGavelspace(playwright, baseURL, name);
});

test("gavelspaces-23 a gavelspace whose name has a percent sign, a space or a slash opens from its link", async ({ page }) => {
  await signInAsAdmin(page);

  for (const { name, project } of SPECIAL_NAMES) {
    await openFromList(page, name);

    await expect(page.getByRole("link", { name: "Overview" })).toBeVisible();
    await expect(page.getByText(project, { exact: true }).first()).toBeVisible();
    await expect(page.getByText("Gavelspace not found.")).toHaveCount(0);
    for (const other of SPECIAL_NAMES.filter((candidate) => candidate.name !== name)) {
      await expect(page.getByText(other.project, { exact: true })).toHaveCount(0);
    }

    await page.reload();

    await expect(page.getByText(project, { exact: true }).first()).toBeVisible();
    await expect(page.getByText("Gavelspace not found.")).toHaveCount(0);
  }
});

test("gavelspaces-24 the web deletes a gavelspace only after the person confirms a text that says what is kept", async ({
  page,
  playwright,
  baseURL,
}) => {
  await signInAsAdmin(page);

  await page.goto(`/gavelspaces/${encodeURIComponent(PLAIN.name)}`);
  await page.getByRole("button", { name: "Delete gavelspace" }).click();

  await expect(page.getByText(`Delete the gavelspace ${PLAIN.name}?`)).toBeVisible();
  await expect(page.getByText("The projects and their runs are kept.")).toBeVisible();
  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByText("The projects and their runs are kept.")).toHaveCount(0);
  const admin = await adminContext(playwright, baseURL);
  const stillThere = (await get(admin, `/gavelspaces/${encodeURIComponent(PLAIN.name)}`)) as { projects: { key: string }[] };
  expect(stillThere.projects.map((project) => project.key)).toEqual([PLAIN.project]);

  await page.goto(`/gavelspaces/${encodeURIComponent(CONFIRMED.name)}`);
  await page.getByRole("button", { name: "Delete gavelspace" }).click();
  await expect(page.getByText("The projects and their runs are kept.")).toBeVisible();
  expect((await admin.get(`/api/v1/gavelspaces/${encodeURIComponent(CONFIRMED.name)}`)).status(), "asking is not deleting").toBe(200);
  await page.getByRole("button", { name: "Delete gavelspace" }).click();

  await expect.poll(async () => (await admin.get(`/api/v1/gavelspaces/${encodeURIComponent(CONFIRMED.name)}`)).status()).toBe(404);
  expect((await admin.get(`/api/v1/projects/${CONFIRMED.project}`)).status()).toBe(200);
  await admin.dispose();
});

test("gavelspaces-25 a person who does not administer projects does not see the buttons to delete or take out", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await adminContext(playwright, baseURL);
  const viewer = await createPersonWithOwnPassword(admin, playwright, baseURL, "gs25-viewer", "viewer");
  const maintainer = await createPersonWithOwnPassword(admin, playwright, baseURL, "gs25-maintainer", "maintainer");
  await admin.dispose();
  const space = `/gavelspaces/${encodeURIComponent(ROLES.name)}`;

  await signInAsAdmin(page);
  await page.goto(space);
  await expect(page.getByRole("button", { name: "Delete gavelspace" })).toBeVisible();
  await page.goto(`${space}/projects`);
  await expect(page.getByRole("button", { name: "Remove from gavelspace" })).toBeVisible();

  for (const person of [viewer, maintainer]) {
    await page.context().clearCookies();
    await signIn(page, person);
    await page.goto(space);
    await expect(page.getByText(ROLES.project, { exact: true }).first()).toBeVisible();
    await expect(page.getByRole("button", { name: "Delete gavelspace" })).toHaveCount(0);
    await page.goto(`${space}/projects`);
    await expect(page.getByRole("row").filter({ hasText: ROLES.project })).toBeVisible();
    await expect(page.getByRole("button", { name: "Remove from gavelspace" })).toHaveCount(0);
  }
});

test("gavelspaces-26 when there is no gavelspace the page says which command and which token scope create one", async ({
  page,
  playwright,
  baseURL,
}) => {
  const empty = await provisionOrganization(playwright, baseURL, "gs26");

  await signInAsAdmin(page);
  await page.goto("/gavelspaces");
  await expect(links(page).first()).toBeVisible();
  await expect(page.getByText("gavel judge --server")).toHaveCount(0);

  await signInToOrganization(page, empty);
  await page.goto("/gavelspaces");

  await expect(page.getByText("gavel judge --server")).toBeVisible();
  await expect(page.getByText("project_sync")).toBeVisible();
  await expect(links(page)).toHaveCount(0);
  await empty.request.dispose();
});

test("gavelspaces-27 when the list of gavelspaces cannot be loaded the page does not say that there is none", async ({ page }) => {
  await signInAsAdmin(page);
  const breakage = await breakApi(page, /^\/gavelspaces(\?|$)/, "down");

  await page.goto("/gavelspaces");

  const alert = page.getByRole("alert").filter({ hasText: "Could not load the gavelspaces." });
  await expect(alert).toBeVisible();
  await expect(alert).toContainText("Connection error");
  await expect(page.getByText("gavel judge --server")).toHaveCount(0);
  await expect(links(page)).toHaveCount(0);

  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();

  await expect(page.locator("main a").filter({ hasText: LISTED.name })).toBeVisible();
  await expect(alert).toHaveCount(0);
});

test("gavelspaces-28 a list of gavelspaces longer than one page can be read to the end", async ({ page, playwright, baseURL }) => {
  const many = await provisionOrganization(playwright, baseURL, "gs28");
  const names = Array.from({ length: 60 }, (_, index) => `many-${String(index).padStart(2, "0")}`);
  for (const name of names) await post(many.request, "/gavelspaces", { name }, [201]);

  await signInToOrganization(page, many);
  await page.goto("/gavelspaces");
  await expect(links(page).first()).toBeVisible();
  const firstPage = await links(page).count();
  expect(firstPage, "one page does not hold the 60").toBeLessThan(60);
  const more = page.getByRole("button", { name: "Load more" });
  let loaded = firstPage;
  while ((await more.count()) > 0) {
    await more.click();
    await expect.poll(() => links(page).count()).toBeGreaterThan(loaded);
    loaded = await links(page).count();
  }

  const shown = await links(page).evaluateAll((anchors) => anchors.map((anchor) => anchor.getAttribute("href")));
  expect(shown).toHaveLength(60);
  expect(new Set(shown).size).toBe(60);
  expect([...shown].sort()).toEqual(names.map((name) => `/gavelspaces/${name}`).sort());
  await many.request.dispose();
});
