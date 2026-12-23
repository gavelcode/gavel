import { describe, expect, it } from "vitest";
import { server } from "@/test/msw-server";
import { pagedHandler } from "@/test/paged-handler";
import { listResource, listAll, MAX_PAGE_SIZE } from "./pagination";

const numbers = (n: number) => Array.from({ length: n }, (_, i) => ({ n: i }));

function fetchNumbers() {
  return (cursor?: string) =>
    listResource<{ n: number }, number>(
      { subpath: "/things" },
      (dto) => dto.n,
      { limit: MAX_PAGE_SIZE, cursor },
    );
}

describe("listAll", () => {
  it("follows the cursor through every page", async () => {
    const requests: URL[] = [];
    server.use(pagedHandler("/api/v1/things", numbers(450), { requests }));
    const all = await listAll(fetchNumbers());
    expect(all).toHaveLength(450);
    expect(all[449]).toBe(449);
    expect(requests).toHaveLength(3);
  });

  it("returns the only page without a second request", async () => {
    const requests: URL[] = [];
    server.use(pagedHandler("/api/v1/things", numbers(10), { requests }));
    expect(await listAll(fetchNumbers())).toHaveLength(10);
    expect(requests).toHaveLength(1);
  });

  it("returns an empty list when there is nothing", async () => {
    server.use(pagedHandler("/api/v1/things", []));
    expect(await listAll(fetchNumbers())).toEqual([]);
  });

  it("stops when the server repeats a cursor", async () => {
    let calls = 0;
    const all = await listAll(async () => {
      calls += 1;
      return { items: [calls], nextCursor: "same" };
    });
    expect(calls).toBe(2);
    expect(all).toEqual([1, 2]);
  });

  it("rejects when a later page fails", async () => {
    server.use(pagedHandler("/api/v1/things", numbers(450), { failFromOffset: 200 }));
    await expect(listAll(fetchNumbers())).rejects.toThrow();
  });
});

describe("listAll with until", () => {
  it("stops after the page that holds an item the caller asks to stop at", async () => {
    const requests: URL[] = [];
    server.use(pagedHandler("/api/v1/things", numbers(900), { requests }));
    const all = await listAll(fetchNumbers(), { until: (n) => n === 250 });
    expect(requests).toHaveLength(2);
    expect(all).toHaveLength(400);
  });
});
