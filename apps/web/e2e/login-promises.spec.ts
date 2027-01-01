import { execFileSync, spawnSync } from "child_process";
import http from "http";
import path from "path";
import { fileURLToPath } from "url";
import type { AddressInfo } from "net";
import type { Page } from "@playwright/test";
import { test, expect, ADMIN_EMAIL, E2E_PASSWORD } from "./fixtures";
import {
  adminContext,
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
    expect(refused.status()).toBe(403);
    expect((await refused.request().allHeaders()).cookie).toBeUndefined();

    const people = (await get(page.request, "/admin/users?q=login-forged")) as { total: number };
    expect(people.total, "nobody was created").toBe(0);
    await outsider.close();
  } finally {
    forged.close();
  }
});

function blankPage(): Promise<http.Server> {
  const server = http.createServer((_request, response) => {
    response.setHeader("Content-Type", "text/html");
    response.end("<!doctype html><title>another port</title>");
  });
  return new Promise((resolve) => server.listen(0, () => resolve(server)));
}

test("login-31 a page of another port of the same host cannot give orders with the session of the administrator", async ({
  page,
  context,
  playwright,
  baseURL,
}) => {
  const target = new URL(baseURL!);
  const forged = await blankPage();
  const otherPort = `${target.protocol}//${target.hostname}:${(forged.address() as AddressInfo).port}`;
  const space = unique("space-of-31");
  const email = `${unique("login-31")}@gavel.local`;
  const person = (name: string) => ({ email: `${name}-${email}`, display_name: "forged", password: "Forged-Pass-1!", role: "admin" });
  const admin = await adminContext(playwright, baseURL);
  const peopleNamed = async (name: string) => ((await get(admin, `/admin/users?q=${encodeURIComponent(person(name).email)}`)) as { total: number }).total;
  try {
    await signInAsAdmin(page);
    expect(((await context.cookies()).find((cookie) => cookie.name === "gavel_session"))?.value, "the browser holds the session").toBeTruthy();
    await post(admin, "/gavelspaces", { name: space }, [201]);
    const spaceStatus = async () => (await admin.get(`/api/v1/gavelspaces/${space}`)).status();
    expect(await spaceStatus()).toBe(200);

    const outsider = await context.newPage();
    await outsider.goto(`${otherPort}/`);
    expect(outsider.url().startsWith(otherPort), "the page that gives the orders is of another port").toBe(true);

    const formBody = person("form");
    const formAttempt = outsider.waitForResponse((response) => response.url().startsWith(`${target.origin}/api/v1/admin/users`));
    await outsider.evaluate(
      ({ action, name, value }) => {
        const form = document.createElement("form");
        form.method = "post";
        form.enctype = "text/plain";
        form.action = action;
        const field = document.createElement("input");
        field.name = name;
        field.value = value;
        form.appendChild(field);
        document.body.appendChild(form);
        form.submit();
      },
      { action: `${target.origin}/api/v1/admin/users`, name: JSON.stringify(formBody).slice(0, -1) + ',"pad":"', value: '"}' },
    );
    const formAnswer = await formAttempt;
    expect(formAnswer.status()).toBe(403);
    expect((await formAnswer.request().allHeaders()).cookie, "the browser does carry the session of the same site").toBeTruthy();
    expect(await formAnswer.json()).toMatchObject({ status: 403, detail: expect.stringContaining("another origin") });
    expect(await peopleNamed("form"), "the form created nobody").toBe(0);

    await outsider.goto(`${otherPort}/`);
    const attempts = await outsider.evaluate(
      async ({ origin, body, space }) => {
        const send = async (method: string, path: string, init: RequestInit) => {
          try {
            const response = await fetch(`${origin}/api/v1${path}`, { method, credentials: "include", ...init });
            return `status ${response.status}`;
          } catch (error) {
            return `blocked ${(error as Error).name}`;
          }
        };
        return {
          createPlain: await send("POST", "/admin/users", { mode: "no-cors", headers: { "Content-Type": "text/plain" }, body }),
          createJson: await send("POST", "/admin/users", { mode: "cors", headers: { "Content-Type": "application/json" }, body }),
          deleteSpace: await send("DELETE", `/gavelspaces/${space}`, { mode: "cors" }),
          deletePlain: await send("DELETE", `/gavelspaces/${space}`, { mode: "no-cors" }),
          signOut: await send("DELETE", "/sessions/current", { mode: "cors" }),
          signOutPost: await send("POST", "/sessions/current", { mode: "no-cors", headers: { "Content-Type": "text/plain" }, body: "{}" }),
        };
      },
      { origin: target.origin, body: JSON.stringify(person("fetch")), space },
    );
    expect(attempts.createPlain, "an opaque answer: the request left the browser").toMatch(/^status 0$/);
    expect(await peopleNamed("fetch"), "fetch created nobody").toBe(0);
    expect(await spaceStatus(), "nothing was deleted").toBe(200);
    expect(((await get(page.request, "/me")) as { email: string }).email, "the session was not closed").toBeTruthy();

    const sentToTheServer: string[] = [];
    outsider.on("request", (request) => {
      if (request.url().startsWith(target.origin)) sentToTheServer.push(`${request.method()} ${new URL(request.url()).pathname}`);
    });
    const answers: number[] = [];
    outsider.on("response", (response) => {
      if (response.url().startsWith(target.origin)) answers.push(response.status());
    });
    await outsider.evaluate(
      async ({ origin, body }) => {
        await fetch(`${origin}/api/v1/admin/users`, { method: "POST", mode: "no-cors", credentials: "include", headers: { "Content-Type": "text/plain" }, body }).catch(() => undefined);
      },
      { origin: target.origin, body: JSON.stringify(person("fetch2")) },
    );
    await expect.poll(() => answers.length).toBeGreaterThan(0);
    expect(answers, "the server refused what left the browser").toEqual([403]);
    expect(await peopleNamed("fetch2")).toBe(0);
    await outsider.close();

    await page.goto("/");
    const ours = await page.evaluate(
      async ({ body, space }) => {
        const created = await fetch("/api/v1/admin/users", { method: "POST", headers: { "Content-Type": "application/json" }, body });
        const deleted = await fetch(`/api/v1/gavelspaces/${space}`, { method: "DELETE" });
        return { created: created.status, deleted: deleted.status };
      },
      { body: JSON.stringify(person("own")), space },
    );
    expect(ours, "the same orders from the web of Gavel work").toEqual({ created: 201, deleted: 204 });
    expect(await peopleNamed("own")).toBe(1);
    expect(await spaceStatus()).toBe(404);
    const signedOut = await page.evaluate(async () => (await fetch("/api/v1/sessions/current", { method: "DELETE" })).status);
    expect(signedOut, "and so does signing out").toBe(204);
    expect((await page.request.get("/api/v1/me")).status()).toBe(401);
  } finally {
    forged.close();
    await admin.dispose();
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

const SERVER_BINARY = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../../bazel-bin/apps/server/cmd/gavel-server/gavel-server_/gavel-server");
const DATABASE_URL = process.env.E2E_DATABASE_URL ?? "postgres://gavel:gavel@localhost:5433/gaveltest?sslmode=disable";
const TEMPORARY = "Provisioned1!";
const CHOSEN = "Provisioned2!";
const WRONG = "Something-else-1!";

function provision(slug: string, email: string): string {
  const done = spawnSync(
    SERVER_BINARY,
    ["tenant", "provision", "--slug", slug, "--display-name", slug, "--admin-email", email, "--admin-password", TEMPORARY],
    { env: { GAVEL_DATABASE_URL: DATABASE_URL, HOME: process.env.HOME ?? "", PATH: process.env.PATH ?? "" }, encoding: "utf8" },
  );
  expect(done.status, done.stderr).toBe(0);
  return `${done.stdout}${done.stderr}`;
}

function sessionBodies(page: Page): Array<Record<string, unknown>> {
  const bodies: Array<Record<string, unknown>> = [];
  page.on("request", (request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/sessions") bodies.push(request.postDataJSON());
  });
  return bodies;
}

async function attempt(page: Page, organization: string, email: string, password: string): Promise<void> {
  await page.getByLabel("Organization").fill(organization);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("login-32 a person of a second organization enters in the web with the organization of the sign-in page and sees nothing of the first", async ({
  page,
  context,
  playwright,
  baseURL,
}) => {
  const slug = unique("lg32");
  const email = `owner@${slug}.example`;
  const printed = provision(slug, email);
  expect(printed, "the command says what the person writes in the sign-in page").toMatch(new RegExp(`organization[^\\n]*${slug}|${slug}[^\\n]*organization`, "i"));
  const bodies = sessionBodies(page);

  await page.goto("/login");
  const organization = page.getByLabel("Organization");
  await expect(organization, "the field is before the email").toBeVisible();
  const order = await page.locator("form input").evaluateAll((inputs) => inputs.map((input) => input.id));
  expect(order).toEqual(["organization", "email", "password"]);
  await expect(organization).toHaveAttribute("autocomplete", "organization");
  await expect(organization).not.toHaveAttribute("required", "");
  await expect(page.getByText(/leave (it )?empty/i)).toBeVisible();
  await expect(page.getByText(/tenant|slug/i)).toHaveCount(0);
  await expect(page.getByLabel("Email"), "the focus goes to the email as before").toBeFocused();

  await attempt(page, `  ${slug.toUpperCase()}  `, email, TEMPORARY);
  await expect(page.getByText("You must change your password before you can continue.")).toBeVisible();
  expect(bodies.at(-1), "spaces are cut, capitals do not matter").toMatchObject({ tenant: slug, email });

  await page.getByLabel("Current password").fill(TEMPORARY);
  await page.getByLabel("New password", { exact: true }).fill(CHOSEN);
  await page.getByLabel("Confirm new password").fill(CHOSEN);
  await page.getByRole("button", { name: "Change password" }).click();
  await expect(page.getByText("Password changed. Sign in with the new one.")).toBeVisible();
  await expect(page.getByLabel("Organization"), "the session ended and the organization is still there").toHaveValue(slug);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(CHOSEN);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).not.toHaveURL(/\/login/);

  await page.goto("/profile");
  await expect(page.getByText(email)).toBeVisible();
  await page.goto("/admin/users");
  await expect(page.getByText(email)).toBeVisible();
  await expect(page.getByText(ADMIN_EMAIL)).toHaveCount(0);
  await page.goto("/");
  await expect(page.getByText(PROJECT_NAME)).toHaveCount(0);
  await expect(page.getByText(SPACE)).toHaveCount(0);

  const kept = await page.evaluate(() => Object.entries(localStorage).filter(([, value]) => value.includes("lg32")));
  expect(kept, "the browser keeps the organization and nothing of the person").toHaveLength(1);
  expect(kept[0][1]).toBe(slug);
  const everything = await page.evaluate(() => JSON.stringify(Object.entries(localStorage)) + document.cookie);
  expect(everything).not.toContain(email);
  expect(everything).not.toContain(CHOSEN);

  await page.getByRole("button", { name: "Log out" }).click();
  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByLabel("Organization"), "the last organization that signed in is kept").toHaveValue(slug);

  await page.goto("/login?organization=from-a-link");
  await expect(page.getByLabel("Organization"), "a link fills it in, over what was kept").toHaveValue("from-a-link");

  await page.goto("/login");
  await page.getByLabel("Organization").fill("");
  await page.getByLabel("Email").fill(ADMIN_EMAIL);
  await page.getByLabel("Password").fill(E2E_PASSWORD);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  expect(bodies.at(-1), "an empty field sends no organization").not.toHaveProperty("tenant");
  await page.goto("/admin/users");
  await expect(page.getByText(ADMIN_EMAIL).first()).toBeVisible();
  await expect(page.getByText(email)).toHaveCount(0);
  expect(await page.evaluate(() => Object.values(localStorage).includes("")), "an empty organization is not kept").toBe(false);
  await page.request.delete("/api/v1/sessions/current");
  await page.goto("/login");
  await expect(page.getByLabel("Organization")).toHaveValue("");
});

test("login-32 a wrong organization is refused with the words of a wrong password", async ({ page }) => {
  const slug = unique("lg32b");
  const email = `owner@${slug}.example`;
  provision(slug, email);
  const bodies = sessionBodies(page);
  const alert = page.locator("form .text-destructive");

  await page.goto("/login");
  await attempt(page, "", ADMIN_EMAIL, WRONG);
  await expect(alert).toBeVisible();
  const wrongPassword = (await alert.textContent()) ?? "";
  expect(wrongPassword).toMatch(/invalid credentials/i);

  for (const [organization, who, password] of [
    [unique("nobody-has-this"), ADMIN_EMAIL, E2E_PASSWORD],
    ["Not A Slug!", ADMIN_EMAIL, E2E_PASSWORD],
    [slug, ADMIN_EMAIL, E2E_PASSWORD],
    ["", email, TEMPORARY],
  ] as const) {
    await page.goto("/login");
    await attempt(page, organization, who, password);
    await expect(alert, `organization "${organization}" for ${who}`).toHaveText(wrongPassword);
    await expect(page).toHaveURL(/\/login/);
  }
  expect(bodies.length).toBe(5);

  await page.goto("/login");
  expect(await page.evaluate(() => Object.entries(localStorage).filter(([, value]) => value.includes("lg32")))).toHaveLength(0);
  await expect(page.getByLabel("Organization"), "a refused sign-in is not kept").toHaveValue("");
});
