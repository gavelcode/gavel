import { screen, within } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { FindingDetailPage } from "./finding-detail";

function renderFindingDetail(route: string) {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route path="findings/:findingId" element={<FindingDetailPage />} />
      </Route>
    </Routes>,
    { route },
  );
}

describe("FindingDetailPage (Phase 25)", () => {
  beforeEach(() => {
    server.use(
      http.get("/api/v1/casefiles/:id/source", ({ params, request }) => {
        const url = new URL(request.url);
        if (
          params.id === "cf-aaa-111" &&
          url.searchParams.get("path") === "services/payment/handler.go"
        ) {
          return HttpResponse.json({
            content:
              "package payment\n\nfunc Handle() {\n  // ...\n}\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\nvar x = 1 // line 42 marker\n",
            coverage: null,
          });
        }
        return new HttpResponse("not found", { status: 404 });
      }),
    );
  });

  it("says `not compared` for a finding of a run that was not compared", async () => {
    server.use(
      http.get("/api/v1/findings", () =>
        HttpResponse.json({
          items: [
            { tool: "pmd", rule_id: "Rule", severity: "warning", file_path: "a.go", line: 1, message: "m", fingerprint: "fp-nc", status: "not_compared", source: "lint", commit_sha: "abc1234", project_key: "alpha-proj" },
          ],
          next_cursor: null,
        }),
      ),
    );

    renderFindingDetail("/gavelspaces/alpha/findings/fp-nc");

    expect((await screen.findAllByText("not compared")).length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("not_compared")).not.toBeInTheDocument();
  });

  it("renders the viewer for the matching finding when deep-linked cold", async () => {
    renderFindingDetail("/gavelspaces/alpha/findings/fp1");

    await screen.findByTestId("code-viewer");
    const viewer = screen.getByTestId("code-viewer");
    const activeRow = viewer.querySelector("[data-active='true']") as HTMLElement;
    expect(activeRow).not.toBeNull();
    expect(activeRow).toHaveAttribute("data-line-number", "42");
    expect(within(viewer).getAllByTestId("finding-marker").length).toBeGreaterThan(0);
  });

  it("shows a friendly source-missing state when the source endpoint returns 404", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id/source", () =>
        new HttpResponse("not found", { status: 404 }),
      ),
    );

    renderFindingDetail("/gavelspaces/alpha/findings/fp1");

    expect(
      await screen.findByText(/source not available for this run/i),
    ).toBeInTheDocument();
    expect(screen.queryByTestId("code-viewer")).not.toBeInTheDocument();
  });

  it("says the source is not available when the finding names no case file, without asking for it", async () => {
    const asked = vi.fn();
    server.use(
      http.get("/api/v1/findings", () =>
        HttpResponse.json({
          items: [
            { tool: "pmd", rule_id: "Rule", severity: "warning", file_path: "a.go", line: 1, message: "m", fingerprint: "fp-no-run", status: "new", source: "lint", commit_sha: "abc1234", project_key: "alpha-proj" },
          ],
          next_cursor: null,
        }),
      ),
      http.get("/api/v1/casefiles/:id/source", () => {
        asked();
        return new HttpResponse("not found", { status: 404 });
      }),
    );

    renderFindingDetail("/gavelspaces/alpha/findings/fp-no-run");

    expect(await screen.findByText(/source not available for this run/i)).toBeInTheDocument();
    expect(asked).not.toHaveBeenCalled();
  });

  it("shows a finding-not-found state when the fingerprint matches no finding in the gavelspace", async () => {
    renderFindingDetail("/gavelspaces/alpha/findings/does-not-exist");

    expect(await screen.findByText(/finding not found/i)).toBeInTheDocument();
    expect(screen.queryByTestId("code-viewer")).not.toBeInTheDocument();
  });

  it("renders a back-to-findings link that points to the findings tab", async () => {
    renderFindingDetail("/gavelspaces/alpha/findings/fp1");

    const link = await screen.findByRole("link", { name: /back to findings/i });
    expect(link).toHaveAttribute("href", "/gavelspaces/alpha/findings");
  });

  it("reads the source from the case file of the finding and scrolls to the active line", async () => {
    const scrollIntoViewMock = vi.fn();
    HTMLElement.prototype.scrollIntoView = scrollIntoViewMock;

    server.use(
      http.get("/api/v1/findings", ({ request }) => {
        const url = new URL(request.url);
        const gavelspace = url.searchParams.get("gavelspace");
        if (gavelspace === "alpha") {
          return HttpResponse.json({
            items: [
              {
                tool: "pmd",
                rule_id: "UnusedVariable",
                severity: "warning",
                file_path: "services/payment/handler.go",
                line: 42,
                message: "Variable 'x' is never used",
                fingerprint: "fp1",
                status: "new",
                source: "lint",
                commit_sha: "abc1234",
                project_key: "alpha-proj",
                casefile_id: "cf-aaa-111",
              },
            ],
            total: 1,
          });
        }
        return HttpResponse.json({ items: [], total: 0 });
      }),
      http.get("/api/v1/casefiles/:id/source", ({ params }) => {
        if (params.id === "cf-aaa-111") {
          return HttpResponse.json({
            content:
              "package payment\n\nfunc Handle() {\n  // ...\n}\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\n// ...\n\nvar x = 1 // line 42 marker\n",
            coverage: {
              covered_lines: [1, 2, 3],
              uncovered_lines: [42],
            },
          });
        }
        return new HttpResponse("not found", { status: 404 });
      }),
    );

    renderFindingDetail("/gavelspaces/alpha/findings/fp1");

    await screen.findByTestId("code-viewer");
    const viewer = screen.getByTestId("code-viewer");
    const activeRow = viewer.querySelector("[data-active='true']") as HTMLElement;
    expect(activeRow).not.toBeNull();
    expect(scrollIntoViewMock).toHaveBeenCalled();
  });

  it("asks the server for the fingerprint of the URL instead of paging the gavelspace", async () => {
    const asked: URLSearchParams[] = [];
    server.use(
      http.get("/api/v1/findings", ({ request }) => {
        asked.push(new URL(request.url).searchParams);
        return HttpResponse.json({
          items: [
            {
              tool: "pmd",
              rule_id: "UnusedVariable",
              severity: "warning",
              file_path: "services/payment/handler.go",
              line: 42,
              message: "Variable 'x' is never used",
              fingerprint: "fp-deep",
              status: "new",
              source: "lint",
              commit_sha: "abc1234",
              project_key: "alpha-proj",
            },
          ],
          total: 1,
        });
      }),
    );

    renderFindingDetail("/gavelspaces/alpha/findings/fp-deep");

    expect(await screen.findByText("Variable 'x' is never used")).toBeInTheDocument();
    expect(asked.some((params) => params.get("fingerprint") === "fp-deep" && params.get("gavelspace") === "alpha")).toBe(true);
  });

  it("says the finding could not be loaded when the request fails, not that it was not found", async () => {
    server.use(
      http.get("/api/v1/findings", () => new HttpResponse("boom", { status: 500 })),
    );

    renderFindingDetail("/gavelspaces/alpha/findings/fp1");

    expect(await screen.findByText(/could not load the finding/i)).toBeInTheDocument();
    expect(screen.queryByText(/finding not found/i)).not.toBeInTheDocument();
  });
});
