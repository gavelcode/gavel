import { test, expect } from "./fixtures";
import { adminContext, createGavelspace, createProject, hex, hoursAgo, recordRun, coverageOf, signInAsAdmin, unique } from "./support";

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

test("server-29 the address of a page of the web opens that page when it is written directly", async ({ page, playwright, baseURL }) => {
  const key = unique("srv-page");
  const space = unique("srv-space");
  const admin = await adminContext(playwright, baseURL);
  const projectId = await createProject(admin, key);
  await recordRun(admin, projectId, { sha: hex(8801), at: hoursAgo(2), findings: [], coverage: coverageOf(90, 100) });
  await createGavelspace(admin, space, [key]);
  await admin.dispose();

  const direct = [`/projects/${key}`, `/gavelspaces/${space}`, `/gavelspaces/${space}/projects`];
  for (const address of direct) {
    const answer = await page.goto(address);
    expect(answer?.status(), address).toBe(200);
    await expect(page.getByText(address.includes("/projects") && !address.includes("/gavelspaces") ? key : space).first(), address).toBeVisible();
    await expect(page.getByText("404")).toHaveCount(0);
  }
});

test("server-28 every answer carries X-Content-Type-Options nosniff: the page, a script and an address that does not exist", async ({ page, request }) => {
  const root = await request.get("/");
  expect(root.status()).toBe(200);
  expect(root.headers()["x-content-type-options"]).toBe("nosniff");

  const html = await root.text();
  const script = html.match(/<script[^>]*\ssrc="([^"]+)"/)?.[1];
  expect(script, "the page loads a script").toBeTruthy();
  const file = await request.get(script!);
  expect(file.status()).toBe(200);
  expect(file.headers()["content-type"]).toContain("javascript");
  expect(file.headers()["x-content-type-options"]).toBe("nosniff");

  const missing = await request.get(`/assets/${unique("missing")}.js`);
  expect(missing.status()).toBe(404);
  expect(missing.headers()["x-content-type-options"]).toBe("nosniff");

  const apiMissing = await request.get(`/api/v1/${unique("missing")}`);
  expect(apiMissing.status()).toBe(404);
  expect(apiMissing.headers()["x-content-type-options"]).toBe("nosniff");

  const navigated = await page.goto("/");
  expect(navigated?.headers()["x-content-type-options"]).toBe("nosniff");
});
