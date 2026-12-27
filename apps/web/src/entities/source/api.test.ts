import { http, HttpResponse } from "msw";
import { server } from "@/test/msw-server";
import { fetchSource, SourceNotFoundError } from "./api";

describe("fetchSource", () => {
  it("asks for the file by the case file of the finding and returns content and coverage", async () => {
    let asked: URL | undefined;
    server.use(
      http.get("/api/v1/casefiles/:id/source", ({ request }) => {
        asked = new URL(request.url);
        return HttpResponse.json({
          content: "line1\nline2\nline3\n",
          coverage: { covered_lines: [1, 3], uncovered_lines: [2] },
        });
      }),
    );

    const result = await fetchSource("cf-1", "src/main.go");

    expect(asked?.pathname).toBe("/api/v1/casefiles/cf-1/source");
    expect(asked?.searchParams.get("path")).toBe("src/main.go");
    expect(result.content).toBe("line1\nline2\nline3\n");
    expect(result.coverage?.get(1)).toBe("covered");
    expect(result.coverage?.get(2)).toBe("uncovered");
    expect(result.coverage?.get(3)).toBe("covered");
  });

  it("returns undefined coverage when the run measured none for the file", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id/source", () =>
        HttpResponse.json({ content: "hello\n", coverage: null }),
      ),
    );

    const result = await fetchSource("cf-1", "main.go");

    expect(result.content).toBe("hello\n");
    expect(result.coverage).toBeUndefined();
  });

  it("throws SourceNotFoundError on 404", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id/source", () => new HttpResponse(null, { status: 404 })),
    );

    await expect(fetchSource("cf-1", "x.go")).rejects.toThrow(SourceNotFoundError);
  });

  it("throws generic error on non-OK status", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id/source", () => new HttpResponse(null, { status: 500 })),
    );

    await expect(fetchSource("cf-1", "file.go")).rejects.toThrow("fetch source failed: 500");
  });
});
