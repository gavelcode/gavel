import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { GavelspaceDetailPage } from "./gavelspace-detail";
import { CaseFilesTab } from "./gavelspace/case-files";
import { CaseFileDetailPage } from "./casefile-detail";
import { NotFoundPage } from "./not-found";

const run = (id: string) => ({
  id, project_id: "proj-1", project_key: "payments-api", commit_sha: "abc1234", branch: "main",
  started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", total_findings: 0, new_findings: 0,
  existing_findings: 0, resolved_findings: 0, coverage_percent: 80, absolute: false,
  created_at: "2025-03-01T10:00:00Z",
});

function serveRun() {
  server.use(
    http.get("/api/v1/casefiles/:id", ({ params }) =>
      HttpResponse.json({ ...run(params.id as string), evidences: [], rulings: [] }),
    ),
    http.get("/api/v1/findings", () => HttpResponse.json({ items: [], next_cursor: null })),
  );
}

function renderRun(options: { state?: unknown } = {}) {
  return renderApp(
    <Routes>
      <Route path="/casefiles/:id" element={<CaseFileDetailPage />} />
    </Routes>,
    { routerProps: { initialEntries: [{ pathname: "/casefiles/cf-1", state: options.state }] } },
  );
}

describe("where a run page goes back to", () => {
  it("to its project", async () => {
    serveRun();
    renderRun();
    expect(await screen.findByRole("link", { name: "Back to payments-api" })).toHaveAttribute("href", "/projects/payments-api");
  });

  it("to the gavelspace it was opened from", async () => {
    serveRun();
    renderRun({ state: { from: "/gavelspaces/shop/case-files" } });
    expect(await screen.findByRole("link", { name: "Back to shop" })).toHaveAttribute("href", "/gavelspaces/shop/case-files");
  });

  it("opened from the tab of case files, the arrow brings back to the tab", async () => {
    serveRun();
    server.use(http.get("/api/v1/casefiles", () => HttpResponse.json({ items: [run("cf-1")], next_cursor: null })));
    renderApp(
      <Routes>
        <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
          <Route path="case-files" element={<CaseFilesTab />} />
        </Route>
        <Route path="/casefiles/:id" element={<CaseFileDetailPage />} />
      </Routes>,
      { route: "/gavelspaces/shop/case-files" },
    );
    await userEvent.setup().click(await screen.findByRole("link", { name: "cf-1" }));
    expect(await screen.findByRole("link", { name: "Back to shop" })).toHaveAttribute("href", "/gavelspaces/shop/case-files");
  });

  it("a run that is gone goes back to the gavelspaces, which exist", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json({ title: "Not Found" }, { status: 404 })));
    renderRun();
    expect(await screen.findByRole("link", { name: "Back to gavelspaces" })).toHaveAttribute("href", "/gavelspaces");
  });
});

describe("the page that does not exist", () => {
  it("says where its link goes", () => {
    renderApp(<NotFoundPage />);
    expect(screen.getByRole("link", { name: "Back to gavelspaces" })).toHaveAttribute("href", "/gavelspaces");
  });
});
