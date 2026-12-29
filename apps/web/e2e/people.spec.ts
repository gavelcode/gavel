import { test, expect } from "./fixtures";
import {
  createPerson,
  createPersonWithOwnPassword,
  post,
  problem,
  breakApi,
  signIn,
  signInAsAdmin,
  SEED,
} from "./support";

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

test.describe("tokens", () => {
  test("each token says what state it is in, and only a working one can be revoked", async ({
    page,
    context,
    playwright,
    baseURL,
  }) => {
    const person = await createPersonWithOwnPassword(page.request, playwright, baseURL, "tokens-state");
    const own = await playwright.request.newContext({ baseURL });
    await post(own, "/sessions", { email: person.email, password: person.password });
    await post(own, "/me/tokens", { name: "working-one", scopes: ["read"] }, [201]);
    const revoked = await post(own, "/me/tokens", { name: "revoked-one", scopes: ["read"] }, [201]);
    await post(own, "/me/tokens", { name: "expired-one", scopes: ["read"] }, [201]);
    expect((await own.delete(`/api/v1/me/tokens/${String(revoked.id)}`)).status()).toBe(204);
    await own.dispose();

    await context.clearCookies();
    await signIn(page, person);
    await page.route("**/api/v1/me/tokens*", async (route) => {
      const response = await route.fetch();
      const body = (await response.json()) as { items: { name: string; is_expired: boolean }[] };
      for (const item of body.items) if (item.name === "expired-one") item.is_expired = true;
      await route.fulfill({ response, json: body });
    });
    await page.goto("/tokens");

    const row = (name: string) => page.getByRole("row").filter({ hasText: name });
    await expect(row("working-one")).toContainText("Working");
    await expect(row("revoked-one")).toContainText("Revoked");
    await expect(row("expired-one")).toContainText("Expired");
    await expect(row("revoked-one").getByRole("button")).toHaveCount(0);
    await expect(row("expired-one").getByRole("button")).toHaveCount(0);

    const breakage = await breakApi(page, /^\/me\/tokens\/[^/]+$/, problem(500, "the database is unavailable"));
    await row("working-one").getByRole("button", { name: "Revoke working-one" }).click();
    await page.getByRole("button", { name: "Confirm" }).click();

    await expect(page.getByRole("alert").filter({ hasText: "Could not revoke working-one: the database is unavailable" })).toBeVisible();
    await expect(row("working-one")).toContainText("Working");

    await breakage.fix();
    await row("working-one").getByRole("button", { name: "Revoke working-one" }).click();
    await page.getByRole("button", { name: "Confirm" }).click();
    await expect(row("working-one")).toContainText("Revoked");
  });

  test("a maintainer is offered ingest and read, not project_sync or admin", async ({
    page,
    context,
    playwright,
    baseURL,
  }) => {
    const person = await createPersonWithOwnPassword(page.request, playwright, baseURL, "tokens-scopes", "maintainer");
    await context.clearCookies();
    await signIn(page, person);
    await page.goto("/tokens");

    await page.getByRole("button", { name: "Create token" }).first().click();

    await expect(page.getByLabel("ingest", { exact: true })).toBeVisible();
    await expect(page.getByLabel("read", { exact: true })).toBeVisible();
    await expect(page.getByLabel("project_sync", { exact: true })).toHaveCount(0);
    await expect(page.getByLabel("admin", { exact: true })).toHaveCount(0);
  });
});

test.describe("people", () => {
  test("a temporary password is shown next to its person, kept after another action, and the person is deactivated", async ({
    page,
    browser,
    playwright,
    baseURL,
  }) => {
    const first = await createPerson(page.request, "crew-first");
    const second = await createPersonWithOwnPassword(page.request, playwright, baseURL, "crew-second");
    const own = await playwright.request.newContext({ baseURL });
    await post(own, "/sessions", { email: second.email, password: second.password });
    await post(own, "/me/tokens", { name: "crew-token", scopes: ["read"] }, [201]);
    await own.dispose();

    await page.goto("/admin/users");
    await page.getByLabel("Search people").fill(`-${SEED}`);
    await page.getByRole("button", { name: "Search", exact: true }).click();
    const row = (email: string) => page.getByRole("row").filter({ hasText: email });
    await expect(row(first.email)).toBeVisible();
    await expect(row(second.email)).toBeVisible();

    await page.getByRole("button", { name: `Deactivate ${first.name}` }).click();
    await page.getByRole("button", { name: "Confirm" }).click();
    await expect(row(first.email)).toContainText("Inactive");

    await page.getByRole("button", { name: `Temporary password for ${first.name}` }).click();
    await page.getByRole("button", { name: "Confirm" }).click();

    const reveal = row(first.email).locator("xpath=following-sibling::tr[1]");
    await expect(reveal).toContainText(`Temporary password for ${first.name}. Give it to them now`);
    await expect(reveal).toContainText(`${first.name} is deactivated: they cannot sign in until you activate them.`);
    const temporary = (await reveal.locator("code").innerText()).trim();
    expect(temporary).not.toBe("");

    await page.getByRole("button", { name: `Revoke tokens of ${second.name}` }).click();
    await page.getByRole("button", { name: "Confirm" }).click();
    await expect(row(second.email).locator("xpath=following-sibling::tr[1]")).toContainText("Revoked 1 token.");

    await expect(reveal).toContainText(`Temporary password for ${first.name}. Give it to them now`);
    await expect(reveal.locator("code")).toHaveText(temporary);

    const stranger = await (await browser.newContext()).newPage();
    await stranger.goto("/login");
    await stranger.getByLabel("Email").fill(first.email);
    await stranger.getByLabel("Password").fill(temporary);
    await stranger.getByRole("button", { name: "Sign in" }).click();
    await expect(stranger).toHaveURL(/\/login/);
    await expect(stranger.locator("[class*='destructive']")).toBeVisible();
    await stranger.context().close();
  });
});
