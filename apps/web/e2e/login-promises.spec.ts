import { execFileSync } from "child_process";
import http from "http";
import type { AddressInfo } from "net";
import { test, expect } from "./fixtures";
import {
  adminContext,
  createGavelspace,
  createPersonWithOwnPassword,
  createProject,
  get,
  removeGavelspace,
  signIn,
  signInAsAdmin,
  unique,
} from "./support";

const PG_CONTAINER = process.env.E2E_PG_CONTAINER ?? "gavel-e2e-postgres";
const KEY = unique("ledger-of-enter");
const PROJECT_NAME = `Ledger ${unique("confidential")}`;
const SPACE = unique("space-of-enter");
const STORED_FOR_EIGHT_DAYS = "interval '8 days'";

function sql(statement: string): void {
  execFileSync("podman", ["exec", PG_CONTAINER, "psql", "-U", "gavel", "-d", "gaveltest", "-v", "ON_ERROR_STOP=1", "-c", statement], {
    stdio: "pipe",
  });
}

function letTimePass(email: string): void {
  const person = `(SELECT id FROM iam_users WHERE email = '${email}')`;
  sql(
    `UPDATE iam_sessions SET created_at = created_at - ${STORED_FOR_EIGHT_DAYS}, expires_at = expires_at - ${STORED_FOR_EIGHT_DAYS}, password_set_at = password_set_at - ${STORED_FOR_EIGHT_DAYS} WHERE user_id = ${person}`,
  );
  sql(`UPDATE authentication_password_credentials SET changed_at = changed_at - ${STORED_FOR_EIGHT_DAYS} WHERE user_id = ${person}`);
  sql(`UPDATE iam_users SET active_since = active_since - ${STORED_FOR_EIGHT_DAYS} WHERE email = '${email}'`);
  sql(`UPDATE iam_tenants SET active_since = active_since - ${STORED_FOR_EIGHT_DAYS}`);
}

function anotherSite(target: string): Promise<http.Server> {
  const pages: Record<string, string> = {
    "/post": `<form id=f method=post enctype="text/plain" action="${target}/api/v1/admin/users"><input name='{"email":"${unique("login-forged")}@gavel.local","display_name":"forged","password":"Forged-Pass-1!","role":"admin","pad":"' value='"}'></form>`,
    "/get": `<form id=f method=get action="${target}/api/v1/me"></form>`,
  };
  const server = http.createServer((request, response) => {
    response.setHeader("Content-Type", "text/html");
    response.end(`${pages[request.url ?? ""] ?? ""}<script>document.getElementById("f").submit()</script>`);
  });
  return new Promise((resolve) => server.listen(0, () => resolve(server)));
}

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  await createProject(admin, KEY, { name: PROJECT_NAME });
  await createGavelspace(admin, SPACE, [KEY]);
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  await removeGavelspace(playwright, baseURL, SPACE);
});

test("login-17 a script of the page cannot read the cookie of the session", async ({ page, context, playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const person = await createPersonWithOwnPassword(admin, playwright, baseURL, "script", "viewer");

  const answer = await page.request.post("/api/v1/sessions", { data: { email: person.email, password: person.password } });
  const setCookies = answer.headersArray().filter((header) => header.name.toLowerCase() === "set-cookie");
  expect(setCookies).toHaveLength(1);
  expect(setCookies[0].value).toMatch(/^gavel_session=.+;\s*.*HttpOnly(;|$)/i);

  await context.clearCookies();
  await signIn(page, person);
  const stored = (await context.cookies()).find((cookie) => cookie.name === "gavel_session");
  expect(stored?.httpOnly, "the browser holds the session").toBe(true);
  const seenByScript = await page.evaluate(() => {
    document.cookie = "probe=1";
    return document.cookie;
  });
  expect(seenByScript, "a script sees the cookie that it wrote and not the session").toBe("probe=1");
  await admin.dispose();
});

test("login-18 a form of another site does not carry the session", async ({ page, context, baseURL }) => {
  const target = new URL(baseURL!);
  const otherHost = target.hostname === "localhost" ? "127.0.0.1" : "localhost";
  const forged = await anotherSite(target.origin);
  const otherSite = `http://${otherHost}:${(forged.address() as AddressInfo).port}`;
  try {
    await signInAsAdmin(page);
    const stored = (await context.cookies()).find((cookie) => cookie.name === "gavel_session");
    expect(stored?.sameSite).toBe("Lax");
    const mine = (await get(page.request, "/me")) as { email: string };

    const outsider = await context.newPage();
    const navigation = outsider.waitForResponse((response) => response.url().startsWith(`${target.origin}/api/v1/me`));
    await outsider.goto(`${otherSite}/get`);
    const allowed = await navigation;
    expect(allowed.status(), "a visit that the other site starts with a link carries the session").toBe(200);
    expect(await allowed.json()).toMatchObject({ email: mine.email });

    const attempt = outsider.waitForResponse((response) => response.url().startsWith(`${target.origin}/api/v1/admin/users`));
    await outsider.goto(`${otherSite}/post`);
    const refused = await attempt;
    expect(refused.status()).toBe(401);
    expect((await refused.request().allHeaders()).cookie).toBeUndefined();

    const people = (await get(page.request, "/admin/users?q=login-forged")) as { total: number };
    expect(people.total, "nobody was created").toBe(0);
    await outsider.close();
  } finally {
    forged.close();
  }
});

test("login-30 after signing out, going back shows the sign-in page and nothing that was loaded", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await adminContext(playwright, baseURL);
  const person = await createPersonWithOwnPassword(admin, playwright, baseURL, "back", "viewer");
  await signIn(page, person);
  await page.goto(`/gavelspaces/${SPACE}`);
  await expect(page.getByText(PROJECT_NAME)).toBeVisible();
  await page.getByText(PROJECT_NAME).click();
  await expect(page).toHaveURL(new RegExp(`/projects/${KEY}`));

  await page.getByLabel("Log out").click();
  await expect(page).toHaveURL(/\/login/);
  await page.goBack();

  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
  await expect(page.getByText(PROJECT_NAME)).toHaveCount(0);
  expect(await page.content()).not.toContain(PROJECT_NAME);
  await admin.dispose();
});

test("login-30 when the session ends by time, the next click shows the sign-in page and nothing that was loaded", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await adminContext(playwright, baseURL);
  const person = await createPersonWithOwnPassword(admin, playwright, baseURL, "late", "viewer");
  await signIn(page, person);
  await page.goto(`/gavelspaces/${SPACE}`);
  await expect(page.getByText(PROJECT_NAME)).toBeVisible();
  await expect(page.getByRole("link", { name: "PR Checks" })).toBeVisible();

  letTimePass(person.email);
  await page.getByRole("link", { name: "PR Checks" }).click();

  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByText("Your session has ended. Sign in again.")).toBeVisible();
  await expect(page.getByText(PROJECT_NAME)).toHaveCount(0);
  expect(await page.content()).not.toContain(PROJECT_NAME);
  await page.goto(`/gavelspaces/${SPACE}`);
  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByText(PROJECT_NAME)).toHaveCount(0);
  await admin.dispose();
});
