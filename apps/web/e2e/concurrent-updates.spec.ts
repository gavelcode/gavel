import type { APIRequestContext } from "@playwright/test";
import { test, expect } from "./fixtures";

const GATE = {
  rules: [{ subtype: "code_quality", strategy: { type: "zero_tolerance" } }],
};

async function createProject(request: APIRequestContext): Promise<string> {
  const key = `concurrent-${crypto.randomUUID().slice(0, 8)}`;
  const created = await request.post("/api/v1/projects", {
    data: { key, name: key, target_pattern: "//concurrent/..." },
  });
  expect(created.status()).toBe(201);
  return key;
}

test.describe("Concurrent project updates", () => {
  test("a gate change and a language change at once are both kept", async ({
    authedPage: page,
  }) => {
    for (let round = 0; round < 10; round++) {
      const key = await createProject(page.request);

      const [gate, languages] = await Promise.all([
        page.request.put(`/api/v1/projects/${key}/quality-gate`, { data: GATE }),
        page.request.put(`/api/v1/projects/${key}/languages`, {
          data: { languages: ["go", "java"] },
        }),
      ]);
      expect([gate.status(), languages.status()]).toEqual([204, 204]);

      const project = await (await page.request.get(`/api/v1/projects/${key}`)).json();
      expect(project.quality_gate_rules).toHaveLength(1);
      expect([...project.languages].sort()).toEqual(["go", "java"]);
    }
  });

  test("a burst of changes answers conflict, never an internal error", async ({
    authedPage: page,
  }) => {
    const key = await createProject(page.request);

    const responses = await Promise.all(
      Array.from({ length: 40 }, (_, index) =>
        index % 2 === 0
          ? page.request.put(`/api/v1/projects/${key}/languages`, {
              data: { languages: index % 4 === 0 ? ["go"] : ["java"] },
            })
          : page.request.put(`/api/v1/projects/${key}/quality-gate`, {
              data: {
                rules: [
                  {
                    subtype: "coverage",
                    strategy: { type: "min_percentage", min_percentage: { min: index } },
                  },
                ],
              },
            }),
      ),
    );

    const statuses = responses.map((response) => response.status());
    expect([...new Set(statuses)].sort()).toEqual([204, 409]);

    const conflict = responses.find((response) => response.status() === 409);
    expect(await conflict?.json()).toMatchObject({ status: 409 });
  });
});
