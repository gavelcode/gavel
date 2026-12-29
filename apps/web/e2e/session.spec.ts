import { test, expect } from "./fixtures";
import {
  adminContext,
  removeGavelspace,
  breakApi,
  createGavelspace,
  createPersonWithOwnPassword,
  createProject,
  OWN_PASSWORD,
  post,
  problem,
  signIn,
  signInAsAdmin,
  unique,
} from "./support";

const SPACE = unique("session-space");
const KEY = unique("session-api");

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  await createProject(admin, KEY);
  await createGavelspace(admin, SPACE, [KEY]);
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  await removeGavelspace(playwright, baseURL, SPACE);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

test("a session that ends while somebody is inside says so, and signing in goes back to the page", async ({
  page,
  context,
  playwright,
  baseURL,
}) => {
  const person = await createPersonWithOwnPassword(page.request, playwright, baseURL, "inside");
  await context.clearCookies();
  await signIn(page, person);
  await page.goto(`/gavelspaces/${SPACE}`);
  await expect(page.getByRole("link", { name: "PR Checks" })).toBeVisible();

  await context.clearCookies();
  await page.getByRole("link", { name: "PR Checks" }).click();

  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByText("Your session has ended. Sign in again.")).toBeVisible();

  await page.getByLabel("Email").fill(person.email);
  await page.getByLabel("Password").fill(person.password);
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page).toHaveURL(new RegExp(`/gavelspaces/${SPACE}/pr-checks$`));
});

test("a /me that answers 500 is not a sign-out", async ({ page }) => {
  const breakage = await breakApi(page, /^\/me$/, problem(500, "something went wrong on our side"));
  await page.goto(`/gavelspaces/${SPACE}`);

  const alert = page.getByRole("alert").filter({ hasText: "The server cannot be reached." });
  await expect(alert).toContainText("Nothing is wrong with your session.");
  await expect(page.getByRole("button", { name: "Sign in" })).toHaveCount(0);
  await expect(page).not.toHaveURL(/\/login/);

  await breakage.fix();
  await alert.getByRole("button", { name: "Try again" }).click();

  await expect(page).toHaveURL(new RegExp(`/gavelspaces/${SPACE}$`));
  await expect(page.getByRole("link", { name: "PR Checks" })).toBeVisible();
});

test("a log out that fails says so and keeps the person inside", async ({ page, context, playwright, baseURL }) => {
  const person = await createPersonWithOwnPassword(page.request, playwright, baseURL, "stays");
  await context.clearCookies();
  await signIn(page, person);
  await page.goto("/tokens");
  await breakApi(page, /^\/sessions\/current$/, problem(500, "database is down"));

  await page.getByLabel("Log out").click();

  await expect(page.getByRole("alert").filter({ hasText: "Could not log out: database is down" })).toBeVisible();
  await expect(page).toHaveURL(/\/tokens$/);
});

test("after a log out the next person sees nothing of the previous one", async ({
  page,
  context,
  playwright,
  baseURL,
}) => {
  const first = await createPersonWithOwnPassword(page.request, playwright, baseURL, "first");
  const second = await createPersonWithOwnPassword(page.request, playwright, baseURL, "second");
  const firstTokens = await playwright.request.newContext({ baseURL });
  await post(firstTokens, "/sessions", { email: first.email, password: first.password });
  await post(firstTokens, "/me/tokens", { name: "first-private-token", scopes: ["ingest"] }, [201]);
  await firstTokens.dispose();
  await context.clearCookies();

  await signIn(page, first);
  await page.getByRole("link", { name: "API Tokens" }).click();
  await expect(page.getByText("first-private-token")).toBeVisible();
  await page.getByLabel("Log out").click();
  await expect(page).toHaveURL(/\/login/);

  let release: () => void = () => undefined;
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/v1/me/tokens*", async (route) => {
    await held;
    await route.continue();
  });
  await page.getByLabel("Email").fill(second.email);
  await page.getByLabel("Password").fill(second.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await page.getByRole("link", { name: "API Tokens" }).click();

  await expect(page.getByRole("button", { name: "Create token" }).first()).toBeVisible();
  await expect(page.getByText("first-private-token")).toHaveCount(0);
  release();
  await expect(page.getByText("first-private-token")).toHaveCount(0);
});

test("a password changed says so at the sign-in", async ({ page, context, playwright, baseURL }) => {
  const person = await createPersonWithOwnPassword(page.request, playwright, baseURL, "changes");
  await context.clearCookies();
  await signIn(page, person);
  await page.goto("/profile");

  await page.getByLabel("Current password").fill(OWN_PASSWORD);
  await page.getByLabel("New password", { exact: true }).fill("Personal2!");
  await page.getByLabel("Confirm new password").fill("Personal2!");
  await page.getByRole("button", { name: "Change password" }).click();

  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByText("Password changed. Sign in with the new one.")).toBeVisible();
});
