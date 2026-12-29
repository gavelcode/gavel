import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiErrorResponse, request } from "./client";

function answer(status: number, statusText: string, body: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue({
      ok: false,
      status,
      statusText,
      json: () => Promise.resolve(body),
    }),
  );
}

async function failureOf(path: string): Promise<ApiErrorResponse> {
  try {
    await request(path);
  } catch (error) {
    return error as ApiErrorResponse;
  }
  throw new Error("the request should have failed");
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("request failures", () => {
  it("shows the detail first", async () => {
    answer(500, "Internal Server Error", {
      title: "Internal Server Error",
      detail: "internal error, reference 7f3c",
    });

    const failure = await failureOf("/x");

    expect(failure.message).toBe("internal error, reference 7f3c");
    expect(failure.status).toBe(500);
  });

  it("shows the title when the answer has no detail", async () => {
    answer(403, "Forbidden", { title: "missing scope: admin", status: 403 });

    const failure = await failureOf("/x");

    expect(failure.message).toBe("missing scope: admin");
  });

  it("shows the error when there is neither detail nor title", async () => {
    answer(400, "Bad Request", { error: "bad payload" });

    const failure = await failureOf("/x");

    expect(failure.message).toBe("bad payload");
  });

  it("falls back to the status text", async () => {
    answer(502, "Bad Gateway", {});

    const failure = await failureOf("/x");

    expect(failure.message).toBe("Bad Gateway");
  });
});

describe("a request that never gets an answer", () => {
  it("says Connection error, not what the browser says", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));

    const failure = await failureOf("/x");

    expect(failure.message).toBe("Connection error");
    expect(failure.status).toBe(0);
  });
});
