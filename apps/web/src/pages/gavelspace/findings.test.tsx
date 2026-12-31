import { screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import userEvent from "@testing-library/user-event";
import { Routes, Route } from "react-router-dom";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler, wireFindings } from "@/test/paged-handler";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { FindingsTab } from "./findings";

function renderFindingsTab(route: string) {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route path="findings" element={<FindingsTab />} />
        <Route path="findings/:fingerprint" element={<FindingsTab />} />
      </Route>
    </Routes>,
    { route },
  );
}

describe("FindingsTab — status of a finding", () => {
  it("says `not compared` for a finding of a run that was not compared, in the list and in the details", async () => {
    server.use(
      pagedHandler(
        "/api/v1/findings",
        wireFindings(1).map((finding) => ({ ...finding, status: "not_compared", fingerprint: "fp-nc" })),
      ),
    );

    renderFindingsTab("/gavelspaces/alpha/findings/fp-nc");

    expect((await screen.findAllByText("not compared")).length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByText("not_compared")).not.toBeInTheDocument();
  });
});

describe("FindingsTab (Phase 11)", () => {
  it("shows findings scoped to the current gavelspace", async () => {
    renderFindingsTab("/gavelspaces/alpha/findings");

    expect((await screen.findAllByText("Variable 'x' is never used")).length).toBeGreaterThan(0);
    expect(screen.getAllByText("Possible null pointer dereference").length).toBeGreaterThan(0);
  });

  it("does not leak findings from other gavelspaces", async () => {
    renderFindingsTab("/gavelspaces/alpha/findings");

    await screen.findAllByText("Variable 'x' is never used");
    expect(screen.queryByText("Empty catch block")).not.toBeInTheDocument();
    expect(screen.queryByText(/Prefer Splitter/)).not.toBeInTheDocument();
  });

  it("filters by severity when clicking a severity badge", async () => {
    const user = userEvent.setup();
    renderFindingsTab("/gavelspaces/alpha/findings");

    await screen.findAllByText("Variable 'x' is never used");

    const errorBadge = screen.getByRole("button", { name: "error" });
    await user.click(errorBadge);

    const count = await screen.findByTestId("finding-count");
    expect(count).toHaveTextContent("1 findings");
    expect(screen.queryByText("Variable 'x' is never used")).not.toBeInTheDocument();
  });

  it("filters by file path when typing in the input", async () => {
    const user = userEvent.setup();
    renderFindingsTab("/gavelspaces/alpha/findings");

    await screen.findAllByText("Variable 'x' is never used");

    const input = screen.getByLabelText("Filter by file path");
    await user.type(input, "auth");

    const count = await screen.findByTestId("finding-count");
    expect(count).toHaveTextContent("1 findings");
    expect(screen.queryByText("Variable 'x' is never used")).not.toBeInTheDocument();
  });

  it("clears filters when clicking Reset", async () => {
    const user = userEvent.setup();
    renderFindingsTab("/gavelspaces/alpha/findings");

    await screen.findAllByText("Variable 'x' is never used");

    const errorBadge = screen.getByRole("button", { name: "error" });
    await user.click(errorBadge);

    await screen.findByTestId("finding-count");
    expect(screen.queryByText("Variable 'x' is never used")).not.toBeInTheDocument();

    const resetButton = screen.getByRole("button", { name: "Reset" });
    await user.click(resetButton);

    expect((await screen.findAllByText("Variable 'x' is never used")).length).toBeGreaterThan(0);
  });

  it("shows detail pane for the default-selected finding", async () => {
    renderFindingsTab("/gavelspaces/alpha/findings");

    await screen.findAllByText("Variable 'x' is never used");

    expect(screen.getByText("Details")).toBeInTheDocument();
    expect(screen.getAllByText("UnusedVariable").length).toBeGreaterThanOrEqual(1);
  });

  it("updates detail pane when clicking a different IssueRow", async () => {
    const user = userEvent.setup();
    renderFindingsTab("/gavelspaces/alpha/findings");

    await screen.findAllByText("Variable 'x' is never used");

    expect(screen.getAllByText("UnusedVariable").length).toBeGreaterThanOrEqual(1);

    const nullPtrLinks = screen.getAllByRole("link").filter(
      (el) => el.textContent?.includes("Possible null pointer dereference"),
    );
    await user.click(nullPtrLinks[0]);

    expect(screen.getAllByText("NP_NULL_ON_SOME_PATH").length).toBeGreaterThanOrEqual(1);
  });
});

describe("FindingsTab — pagination", () => {
  it("says 50+ while there is more and the plain number at the end", async () => {
    const user = userEvent.setup();
    server.use(pagedHandler("/api/v1/findings", wireFindings(120)));
    renderFindingsTab("/gavelspaces/alpha/findings");

    await waitFor(() =>
      expect(screen.getByTestId("finding-count")).toHaveTextContent("50+ findings"),
    );
    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() =>
      expect(screen.getByTestId("finding-count")).toHaveTextContent("100+ findings"),
    );
    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() =>
      expect(screen.getByTestId("finding-count")).toHaveTextContent(/^120 findings$/),
    );
    expect(screen.queryByRole("button", { name: /load more/i })).not.toBeInTheDocument();
  });
});

describe("FindingsTab — a filter that matches nothing", () => {
  it("says no finding matches this filter, not 'No findings'", async () => {
    server.use(
      http.get("/api/v1/findings", ({ request }) => {
        const filePath = new URL(request.url).searchParams.get("file_path");
        return HttpResponse.json({ items: filePath ? [] : wireFindings(2), next_cursor: null });
      }),
    );
    const user = userEvent.setup();
    renderFindingsTab("/gavelspaces/alpha/findings");
    await screen.findAllByText("message 0");

    await user.type(screen.getByLabelText("Filter by file path"), "zzz");

    expect(await screen.findByText("No finding matches this filter")).toBeInTheDocument();
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
  });

  it("still says 'No findings' when nothing is filtered and there are none", async () => {
    const measured = { id: "p1", key: "pay", name: "pay", default_branch: "main", latest_verdict: "pass", judged_by_gate: true };
    server.use(
      http.get("/api/v1/gavelspaces/:name", () => HttpResponse.json({ name: "alpha", projects: [measured], created_at: "2025-03-01T10:00:00Z" })),
      http.get("/api/v1/projects", () => HttpResponse.json({ items: [{ ...measured, total_findings: 0, created_at: "2025-03-01T10:00:00Z" }], next_cursor: null })),
      http.get("/api/v1/findings", () => HttpResponse.json({ items: [], next_cursor: null })),
    );
    renderFindingsTab("/gavelspaces/alpha/findings");
    expect(await screen.findByText("No findings")).toBeInTheDocument();
  });
});

describe("FindingsTab — what was not measured", () => {
  const now = "2025-03-01T10:00:00Z";
  const project = (key: string, verdict: string, total: number | null) => ({
    id: `id-${key}`, key, name: key, default_branch: "main", latest_verdict: verdict, judged_by_gate: true, total_findings: total, created_at: now,
  });
  const ref = ({ total_findings: _t, created_at: _c, ...rest }: ReturnType<typeof project>) => rest;

  function serve(projects: ReturnType<typeof project>[], findings: unknown[] = []) {
    server.use(
      http.get("/api/v1/gavelspaces/:name", () => HttpResponse.json({ name: "alpha", projects: projects.map(ref), created_at: now })),
      http.get("/api/v1/projects", () => HttpResponse.json({ items: projects, next_cursor: null })),
      pagedHandler("/api/v1/findings", findings),
    );
  }

  it("says that they were not measured, not that there are none, when the last run of the only project did not look", async () => {
    serve([project("auth", "pass", null)]);
    renderFindingsTab("/gavelspaces/alpha/findings");
    expect((await screen.findAllByText("Findings not measured")).length).toBeGreaterThan(0);
    expect(screen.getByTestId("findings-unseen")).toHaveTextContent("1 project not measured: auth");
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
    expect(screen.getByTestId("finding-count")).not.toHaveTextContent("0");
  });

  it("names the projects not measured next to the count when there are findings to list", async () => {
    serve([project("pay", "pass", 3), project("auth", "pass", null), project("fresh", "", 0)], wireFindings(3));
    renderFindingsTab("/gavelspaces/alpha/findings");
    const note = await screen.findByTestId("findings-unseen");
    expect(note).toHaveTextContent("1 project not measured: auth");
    expect(note).toHaveTextContent("1 project not analysed yet: fresh");
    expect(screen.getByTestId("finding-count")).toHaveTextContent("3 findings · 1 not measured");
  });

  it("keeps saying it when a filter matches nothing", async () => {
    serve([project("pay", "pass", 3), project("auth", "pass", null)], []);
    renderFindingsTab("/gavelspaces/alpha/findings?severity=note");
    expect(await screen.findByText("No finding matches this filter")).toBeInTheDocument();
    expect(screen.getByTestId("findings-unseen")).toHaveTextContent("not measured: auth");
  });

  it("does not call a gavelspace never analysed measured", async () => {
    serve([project("fresh", "", 0)]);
    renderFindingsTab("/gavelspaces/alpha/findings");
    expect(await screen.findByText("Not analysed yet")).toBeInTheDocument();
    expect(screen.getByTestId("findings-unseen")).toHaveTextContent("1 project not analysed yet: fresh");
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
    expect(screen.queryByText(/not measured/)).not.toBeInTheDocument();
  });

  it("says that there are none only where somebody looked when a project was not measured", async () => {
    serve([project("pay", "pass", 0), project("auth", "pass", null)]);
    renderFindingsTab("/gavelspaces/alpha/findings");
    expect(await screen.findByText("No findings in the projects that were measured")).toBeInTheDocument();
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
  });

  it("keeps No findings when everything was measured and none was found", async () => {
    serve([project("pay", "pass", 0)]);
    renderFindingsTab("/gavelspaces/alpha/findings");
    expect(await screen.findByText("No findings")).toBeInTheDocument();
    expect(screen.queryByTestId("findings-unseen")).not.toBeInTheDocument();
  });

  it("says that it could not load which projects were measured, with Try again", async () => {
    serve([project("pay", "pass", 3)], wireFindings(1));
    server.use(http.get("/api/v1/projects", () => HttpResponse.json({ title: "boom" }, { status: 500 })));
    renderFindingsTab("/gavelspaces/alpha/findings");
    expect(await screen.findByText("Could not load the figures of the projects.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});
