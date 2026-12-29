import { test, expect } from "./fixtures";
import {
  adminContext,
  removeGavelspace,
  coverageOf,
  createGavelspace,
  createProject,
  finding,
  hex,
  hoursAgo,
  recordRun,
  signInAsAdmin,
  unique,
} from "./support";

const SPACE = unique("findings-space");
const LEFT = unique("twin-left");
const RIGHT = unique("twin-right");
const SHARED_PATH = "lib/Shared/Twins/Parser.go";
const TWIN = "twin-fingerprint";

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const left = await createProject(admin, LEFT);
  const right = await createProject(admin, RIGHT);
  await createGavelspace(admin, SPACE, [LEFT, RIGHT]);
  const twin = (key: string) =>
    finding(key, 1, { file_path: SHARED_PATH, fingerprint: TWIN, message: `Twin finding of ${key}`, line: 7 });
  await recordRun(admin, left, {
    sha: hex(9001),
    at: hoursAgo(2),
    findings: [twin(LEFT), finding(LEFT, 2, { file_path: "other/place/Thing.go", message: `Elsewhere in ${LEFT}` })],
    coverage: coverageOf(90, 100),
  });
  await recordRun(admin, right, {
    sha: hex(9002),
    at: hoursAgo(1),
    findings: [twin(RIGHT)],
    coverage: coverageOf(90, 100),
  });
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  await removeGavelspace(playwright, baseURL, SPACE);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

test("two projects with the same finding open each its own", async ({ page }) => {
  await page.goto(`/gavelspaces/${SPACE}/findings`);

  for (const key of [RIGHT, LEFT]) {
    await page.getByRole("link", { name: `Twin finding of ${key}` }).click();

    await expect(page).toHaveURL(new RegExp(`/findings/${TWIN}\\?project=${key}$`));
    await expect(page.getByRole("heading", { name: `Twin finding of ${key}` })).toBeVisible();
    await expect(page.getByText("Finding not found")).toHaveCount(0);

    await page.goBack();
    await expect(page.getByRole("link", { name: `Twin finding of ${LEFT}` })).toBeVisible();
    await expect(page.getByRole("link", { name: `Twin finding of ${RIGHT}` })).toBeVisible();
  }
});

test.describe("the filter by file path", () => {
  test("finds any part of the path whatever the case and stays in the address", async ({ page }) => {
    await page.goto(`/gavelspaces/${SPACE}/findings`);
    const filter = page.getByLabel("Filter by file path");
    await expect(page.getByRole("link", { name: `Elsewhere in ${LEFT}` })).toBeVisible();

    await filter.fill("SHARED/twins/pars");

    await expect(page).toHaveURL(/[?&]file=SHARED%2Ftwins%2Fpars/);
    await expect(page.getByRole("link", { name: `Twin finding of ${LEFT}` })).toBeVisible();
    await expect(page.getByRole("link", { name: `Twin finding of ${RIGHT}` })).toBeVisible();
    await expect(page.getByRole("link", { name: `Elsewhere in ${LEFT}` })).toHaveCount(0);
    await expect(page.getByTestId("finding-count")).toHaveText("2 findings");
  });

  test("survives opening a finding and going back", async ({ page }) => {
    await page.goto(`/gavelspaces/${SPACE}/findings?file=place%2FTHING`);
    await expect(page.getByLabel("Filter by file path")).toHaveValue("place/THING");
    await expect(page.getByRole("link", { name: `Twin finding of ${LEFT}` })).toHaveCount(0);

    await page.getByRole("link", { name: `Elsewhere in ${LEFT}` }).click();
    await expect(page).toHaveURL(/\/findings\/fp-/);
    await page.goBack();

    await expect(page).toHaveURL(/[?&]file=place%2FTHING/);
    await expect(page.getByLabel("Filter by file path")).toHaveValue("place/THING");
    await expect(page.getByRole("link", { name: `Elsewhere in ${LEFT}` })).toBeVisible();
    await expect(page.getByRole("link", { name: `Twin finding of ${LEFT}` })).toHaveCount(0);
  });

  test("says No finding matches this filter, and Reset brings the list back", async ({ page }) => {
    await page.goto(`/gavelspaces/${SPACE}/findings`);

    await page.getByLabel("Filter by file path").fill("nothing-like-this");

    await expect(page.getByText("No finding matches this filter")).toBeVisible();
    await expect(page.getByText("No findings", { exact: true })).toHaveCount(0);

    await page.getByRole("button", { name: "Reset" }).click();
    await expect(page.getByRole("link", { name: `Elsewhere in ${LEFT}` })).toBeVisible();
    await expect(page.getByText("No finding matches this filter")).toHaveCount(0);
  });
});
