import type { Page } from "@playwright/test";
import { test, expect } from "./fixtures";
import {
  adminContext,
  removeGavelspace,
  coverageOf,
  createGavelspace,
  createPerson,
  createProject,
  finding,
  hex,
  hoursAgo,
  post,
  recordRun,
  signInAsAdmin,
  unique,
} from "./support";

test.use({ viewport: { width: 1024, height: 800 } });

const SPACE = unique("narrow-space");
const KEY = unique("plataforma-de-datos-y-analitica-avanzada-para-equipos");
const NAME = "Plataforma de datos y analítica avanzada para equipos distribuidos — 数据平台 café";
const LONG_PATH =
  "plataforma/datos/analitica/avanzada/equipos/distribuidos/europa/occidental/interno/adaptadores/persistencia/repositorio_de_clientes_postgresql.go";
const LONG_BRANCH =
  "feature/JIRA-12345-a-very-long-branch-name-that-somebody-wrote-because-the-ticket-title-was-long";

const LONG_TOKEN = "A-token-written-by-somebody-who-likes-long-words-and-never-puts-a-space-anywhere-at-all";

let runId = "";

test.beforeAll(async ({ playwright, baseURL }) => {
  const admin = await adminContext(playwright, baseURL);
  const projectId = await createProject(admin, KEY, { name: NAME });
  await createGavelspace(admin, SPACE, [KEY]);
  runId = await recordRun(admin, projectId, {
    sha: hex(9101),
    branch: LONG_BRANCH,
    at: hoursAgo(2),
    findings: [
      finding(KEY, 1, {
        file_path: LONG_PATH,
        message: "La función calcularFacturaciónConsolidadaPorClienteYPeriodo tiene complejidad 57 (> 30) 数据",
        rule_id: "gocognit/cognitive-complexity-of-the-function-is-too-high",
      }),
    ],
    coverage: coverageOf(9, 10),
  });
  await post(admin, "/admin/users", {
    email: `${"a-very-long-local-part-for-a-person".repeat(2)}-${unique("n")}@a-company-with-a-long-name.example.com`,
    display_name: "Ñandú ".repeat(12),
    role: "viewer",
    password: "Temporary1!",
  }, [201]);
  await createPerson(admin, "narrow");
  await post(admin, "/me/tokens", { name: LONG_TOKEN, scopes: ["read"] }, [201]);
  await admin.dispose();
});

test.afterAll(async ({ playwright, baseURL }) => {
  await removeGavelspace(playwright, baseURL, SPACE);
});

test.beforeEach(async ({ page }) => {
  await signInAsAdmin(page);
});

async function measure(page: Page) {
  return page.evaluate(() => {
    const tables = [...document.querySelectorAll("main table")];
    const outside = tables.filter((table) => {
      const region = table.closest('[role="region"]') ?? table;
      const card = region.parentElement!.getBoundingClientRect();
      const box = region.getBoundingClientRect();
      return box.left < card.left - 1 || box.right > card.right + 1;
    }).length;
    const unscrollable = tables.filter((table) => !table.closest('[role="region"]')).length;
    return {
      tables: tables.length,
      outside,
      unscrollable,
      page: document.documentElement.scrollWidth - window.innerWidth,
      main: (() => {
        const main = document.querySelector("main")!;
        return main.scrollWidth - main.clientWidth;
      })(),
    };
  });
}

const PAGES: { name: string; path: () => string; wait: RegExp | string }[] = [
  { name: "the people", path: () => "/admin/users", wait: "Ñandú" },
  { name: "the tokens", path: () => "/tokens", wait: LONG_TOKEN },
  { name: "the case files of a gavelspace", path: () => `/gavelspaces/${SPACE}/case-files`, wait: LONG_BRANCH },
  { name: "the projects of a gavelspace", path: () => `/gavelspaces/${SPACE}/projects`, wait: "Plataforma de datos y analítica" },
  { name: "a run", path: () => `/casefiles/${runId}`, wait: "calcularFacturaciónConsolidada" },
];

for (const target of PAGES) {
  test(`${target.name}: no table goes out of its card and the page does not scroll sideways`, async ({ page }) => {
    await page.goto(target.path());
    await expect(page.getByText(target.wait, { exact: false }).first()).toBeVisible();
    await expect(page.locator("main tbody tr").first()).toBeVisible();

    const result = await measure(page);

    expect(result.tables).toBeGreaterThan(0);
    expect(result.unscrollable).toBe(0);
    expect(result.outside).toBe(0);
    expect(result.page).toBeLessThanOrEqual(0);
    expect(result.main).toBeLessThanOrEqual(0);
  });
}
